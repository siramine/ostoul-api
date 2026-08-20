package v1

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/ostoul/ostoul-api/internal/billing"
	"github.com/ostoul/ostoul-api/internal/branches"
	"github.com/ostoul/ostoul-api/internal/dispatch"
	"github.com/ostoul/ostoul-api/internal/dispatchintel"
	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/internal/platform/ttlcache"
	"github.com/ostoul/ostoul-api/internal/routing"
)

// jobRouteResponse is GET /jobs/{id}/route (OSRM free-flow geometry + COMP-10 intel).
type jobRouteResponse struct {
	DistanceM      float64                           `json:"distanceM"`
	DurationS      float64                           `json:"durationS"`
	Geometry       [][]float64                       `json:"geometry"` // [[lng,lat],…]
	Legs           []jobRouteLeg                     `json:"legs,omitempty"`
	Source         string                            `json:"source,omitempty"`    // osrm when geometry present
	EtaSource      string                            `json:"etaSource,omitempty"` // osrm | haversine | omit
	FreeFlow       bool                              `json:"freeFlow"`            // always true until traffic provider
	Options        dispatchintel.RouteOptions        `json:"options"`
	Restrictions   []dispatchintel.RestrictionCheck  `json:"restrictions"`
	Depots         []dispatchintel.DepotHint         `json:"depots"`
	Profitability  dispatchintel.ProfitabilityHint   `json:"profitability"`
}

type jobRouteLeg struct {
	DistanceM float64 `json:"distanceM"`
	DurationS float64 `json:"durationS"`
}

type jobRouteGeometryCache struct {
	DistanceM float64
	DurationS float64
	Geometry  [][]float64
	Legs      []jobRouteLeg
	Source    string
}

func (h *Handler) ensureJobRouteCache() {
	if h.jobRouteCache != nil {
		return
	}
	ttl := h.deps.JobRouteCacheTTL
	if ttl <= 0 {
		ttl = 120 * time.Second
	}
	h.jobRouteCache = ttlcache.New[jobRouteGeometryCache](ttl)
}

func (h *Handler) invalidateJobRouteCache(tenantID, jobID string) {
	h.ensureJobRouteCache()
	h.jobRouteCache.DeletePrefix(tenantID + "|" + jobID + "|")
	if inv, ok := h.deps.TrackingLinks.(interface {
		InvalidateRouteCache(tenantID, jobID string)
	}); ok {
		inv.InvalidateRouteCache(tenantID, jobID)
	}
}

func (h *Handler) getJobRoute(w http.ResponseWriter, r *http.Request) {
	if !h.requireDispatch(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	jobID := r.PathValue("id")
	j, err := h.deps.Dispatch.GetJob(r.Context(), tid, jobID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.assertJobAccess(r, j); err != nil {
		httpx.WriteError(w, err)
		return
	}

	etaMode := dispatchintel.NormalizeEtaMode(r.URL.Query().Get("etaMode"))
	empty := jobRouteResponse{
		Geometry: [][]float64{},
		Depots:   []dispatchintel.DepotHint{},
	}
	if !routing.Enabled(h.deps.Routing) {
		httpx.WriteJSON(w, http.StatusOK, h.enrichJobRouteIntel(r.Context(), tid, j, empty, etaMode))
		return
	}

	pts, fp, ok := jobRouteWaypoints(r.Context(), h, tid, j)
	if !ok || len(pts) < 2 {
		httpx.WriteJSON(w, http.StatusOK, h.enrichJobRouteIntel(r.Context(), tid, j, empty, etaMode))
		return
	}

	h.ensureJobRouteCache()
	cacheKey := tid + "|" + jobID + "|" + fp
	var geom jobRouteGeometryCache
	if cached, hit := h.jobRouteCache.Get(cacheKey); hit {
		geom = cached
	} else {
		res, err := h.deps.Routing.Route(r.Context(), "", pts, routing.RouteOpts{
			Overview:   "simplified",
			Geometries: "geojson",
		})
		if err != nil || res == nil || len(res.Geometry) < 2 {
			httpx.WriteJSON(w, http.StatusOK, h.enrichJobRouteIntel(r.Context(), tid, j, empty, etaMode))
			return
		}
		geom = jobRouteGeometryCache{
			DistanceM: res.DistanceM,
			DurationS: res.DurationS,
			Geometry:  make([][]float64, 0, len(res.Geometry)),
			Source:    "osrm",
		}
		for _, p := range res.Geometry {
			geom.Geometry = append(geom.Geometry, []float64{p.Lng, p.Lat})
		}
		if len(res.Legs) > 0 {
			geom.Legs = make([]jobRouteLeg, len(res.Legs))
			for i, leg := range res.Legs {
				geom.Legs[i] = jobRouteLeg{DistanceM: leg.DistanceM, DurationS: leg.DurationS}
			}
		}
		h.jobRouteCache.Set(cacheKey, geom)
	}

	out := jobRouteResponse{
		DistanceM: geom.DistanceM,
		DurationS: geom.DurationS,
		Geometry:  geom.Geometry,
		Legs:      geom.Legs,
		Source:    geom.Source,
		Depots:    []dispatchintel.DepotHint{},
	}
	httpx.WriteJSON(w, http.StatusOK, h.enrichJobRouteIntel(r.Context(), tid, j, out, etaMode))
}

// enrichJobRouteIntel attaches COMP-10 honesty fields (never invents traffic).
func (h *Handler) enrichJobRouteIntel(
	ctx context.Context,
	tenantID string,
	j dispatch.Job,
	base jobRouteResponse,
	etaMode string,
) jobRouteResponse {
	out := base
	if out.Geometry == nil {
		out.Geometry = [][]float64{}
	}
	if out.Depots == nil {
		out.Depots = []dispatchintel.DepotHint{}
	}
	out.FreeFlow = true
	out.Options = dispatchintel.DefaultRouteOptions(etaMode)
	if out.Source == "osrm" {
		out.EtaSource = routing.EtaSourceOSRM
	}

	routingOn := routing.Enabled(h.deps.Routing)
	profile := routingProfileName(h.deps.Routing)

	var capacity float64
	if j.VehicleID != "" && h.deps.Dispatch != nil {
		capacity, _ = h.deps.Dispatch.VehiclePayloadCapacity(ctx, tenantID, j.VehicleID)
	}
	out.Restrictions = dispatchintel.EvaluateRestrictions(j.RequiredPayloadKg, capacity, profile, routingOn)

	var costPerKm float64
	if h.deps.Dispatch != nil {
		if st, err := h.deps.Dispatch.GetSettings(ctx, tenantID); err == nil {
			costPerKm = st.RouteCostPerKm
		}
	}
	out.Profitability = dispatchintel.BuildProfitability(out.DistanceM, costPerKm, j.QuotedRevenue, "MAD")

	out.Depots = h.jobRouteDepotHints(ctx, tenantID, j)
	return out
}

func routingProfileName(c routing.Client) string {
	if c == nil {
		return ""
	}
	type namer interface {
		DefaultProfile() string
	}
	if n, ok := c.(namer); ok {
		return n.DefaultProfile()
	}
	return "driving"
}

func (h *Handler) jobRouteDepotHints(ctx context.Context, tenantID string, j dispatch.Job) []dispatchintel.DepotHint {
	if h.deps.Branches == nil {
		return []dispatchintel.DepotHint{}
	}
	// Multi-depot list needs branches entitlement; still allow home-branch hint without it via vehicle branch.
	entitled := h.hasEntitlement(ctx, tenantID, billing.EntitlementBranches)

	originLat, originLng, ok := jobIntelOrigin(ctx, h, tenantID, j)
	if !ok {
		return []dispatchintel.DepotHint{}
	}

	list, err := h.deps.Branches.List(ctx, tenantID, branches.ListFilter{Limit: 50})
	if err != nil || len(list) == 0 {
		return []dispatchintel.DepotHint{}
	}

	homeBranchID := j.BranchID
	if homeBranchID == "" && j.VehicleID != "" && h.deps.Vehicles != nil {
		if v, verr := h.deps.Vehicles.Get(ctx, tenantID, j.VehicleID); verr == nil {
			homeBranchID = v.BranchID
		}
	}

	type cand struct {
		id, name, role string
		lat, lng       float64
		hav            float64
	}
	cands := make([]cand, 0, len(list))
	for _, b := range list {
		if b.Lat == nil || b.Lng == nil {
			continue
		}
		role := "nearby"
		if b.ID == homeBranchID {
			role = "home"
		} else if !entitled {
			continue // without branches entitlement, only home depot
		}
		cands = append(cands, cand{
			id: b.ID, name: b.Name, role: role,
			lat: *b.Lat, lng: *b.Lng,
			hav: dispatchintel.HaversineM(originLat, originLng, *b.Lat, *b.Lng),
		})
	}
	sort.Slice(cands, func(i, j int) bool {
		if cands[i].role == "home" && cands[j].role != "home" {
			return true
		}
		if cands[j].role == "home" && cands[i].role != "home" {
			return false
		}
		return cands[i].hav < cands[j].hav
	})
	if len(cands) > dispatchintel.MaxDepotHints {
		cands = cands[:dispatchintel.MaxDepotHints]
	}

	now := time.Now().UTC()
	out := make([]dispatchintel.DepotHint, 0, len(cands))
	for _, c := range cands {
		distM, etaAt, src := routing.EstimateApproach(ctx, h.deps.Routing, originLat, originLng, c.lat, c.lng, 25, now)
		dur := etaAt.Sub(now).Seconds()
		if dur < 0 {
			dur = 0
		}
		out = append(out, dispatchintel.DepotHint{
			BranchID:  c.id,
			Name:      c.name,
			Role:      c.role,
			DistanceM: distM,
			DurationS: dur,
			EtaSource: src,
			FreeFlow:  true,
			Lat:       c.lat,
			Lng:       c.lng,
		})
	}
	return out
}

// jobIntelOrigin prefers live vehicle position, else first remaining stop with coords.
func jobIntelOrigin(ctx context.Context, h *Handler, tenantID string, j dispatch.Job) (lat, lng float64, ok bool) {
	if j.VehicleID != "" && h.deps.Positions != nil {
		pos, err := h.deps.Positions.LatestForVehicle(ctx, tenantID, j.VehicleID)
		if err == nil && !(pos.Lat == 0 && pos.Lng == 0) {
			return pos.Lat, pos.Lng, true
		}
	}
	for _, st := range j.Stops {
		if st.Status == dispatch.StopCompleted || st.Status == dispatch.StopSkipped || st.Status == dispatch.StopFailed {
			continue
		}
		if st.Lat == 0 && st.Lng == 0 {
			continue
		}
		return st.Lat, st.Lng, true
	}
	return 0, 0, false
}

// jobRouteWaypoints builds origin → remaining stops. ok=false when fewer than 2 coords.
func jobRouteWaypoints(ctx context.Context, h *Handler, tenantID string, j dispatch.Job) ([]routing.LatLng, string, bool) {
	remaining := make([]routing.LatLng, 0, len(j.Stops))
	var fpParts []string
	for _, st := range j.Stops {
		if st.Status == dispatch.StopCompleted || st.Status == dispatch.StopSkipped || st.Status == dispatch.StopFailed {
			continue
		}
		if st.Lat == 0 && st.Lng == 0 {
			continue
		}
		remaining = append(remaining, routing.LatLng{Lat: st.Lat, Lng: st.Lng})
		fpParts = append(fpParts, fmt.Sprintf("%s:%.5f,%.5f", st.ID, st.Lat, st.Lng))
	}
	if len(remaining) == 0 {
		return nil, "", false
	}

	var origin *routing.LatLng
	if j.VehicleID != "" && h.deps.Positions != nil {
		pos, err := h.deps.Positions.LatestForVehicle(ctx, tenantID, j.VehicleID)
		if err == nil && !(pos.Lat == 0 && pos.Lng == 0) {
			olat := float64(int(pos.Lat*1e4)) / 1e4
			olng := float64(int(pos.Lng*1e4)) / 1e4
			origin = &routing.LatLng{Lat: pos.Lat, Lng: pos.Lng}
			fpParts = append([]string{fmt.Sprintf("v:%.4f,%.4f", olat, olng)}, fpParts...)
		}
	}

	pts := make([]routing.LatLng, 0, len(remaining)+1)
	if origin != nil {
		pts = append(pts, *origin)
		pts = append(pts, remaining...)
	} else {
		pts = remaining
	}
	if len(pts) < 2 {
		return nil, "", false
	}
	return pts, strings.Join(fpParts, ";"), true
}
