package v1

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/ostoul/ostoul-api/internal/dispatch"
	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/internal/platform/ttlcache"
	"github.com/ostoul/ostoul-api/internal/routing"
)

// jobRouteResponse is GET /jobs/{id}/route (OSRM free-flow geometry).
type jobRouteResponse struct {
	DistanceM float64       `json:"distanceM"`
	DurationS float64       `json:"durationS"`
	Geometry  [][]float64   `json:"geometry"` // [[lng,lat],…]
	Legs      []jobRouteLeg `json:"legs,omitempty"`
	Source    string        `json:"source,omitempty"` // osrm when geometry present
}

type jobRouteLeg struct {
	DistanceM float64 `json:"distanceM"`
	DurationS float64 `json:"durationS"`
}

func (h *Handler) ensureJobRouteCache() {
	if h.jobRouteCache != nil {
		return
	}
	ttl := h.deps.JobRouteCacheTTL
	if ttl <= 0 {
		ttl = 120 * time.Second
	}
	h.jobRouteCache = ttlcache.New[jobRouteResponse](ttl)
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

	empty := jobRouteResponse{Geometry: [][]float64{}}
	if !routing.Enabled(h.deps.Routing) {
		httpx.WriteJSON(w, http.StatusOK, empty)
		return
	}

	pts, fp, ok := jobRouteWaypoints(r.Context(), h, tid, j)
	if !ok || len(pts) < 2 {
		httpx.WriteJSON(w, http.StatusOK, empty)
		return
	}

	h.ensureJobRouteCache()
	cacheKey := tid + "|" + jobID + "|" + fp
	if cached, hit := h.jobRouteCache.Get(cacheKey); hit {
		httpx.WriteJSON(w, http.StatusOK, cached)
		return
	}

	res, err := h.deps.Routing.Route(r.Context(), "", pts, routing.RouteOpts{
		Overview:   "simplified",
		Geometries: "geojson",
	})
	if err != nil || res == nil || len(res.Geometry) < 2 {
		httpx.WriteJSON(w, http.StatusOK, empty)
		return
	}

	out := jobRouteResponse{
		DistanceM: res.DistanceM,
		DurationS: res.DurationS,
		Geometry:  make([][]float64, 0, len(res.Geometry)),
		Source:    "osrm",
	}
	for _, p := range res.Geometry {
		out.Geometry = append(out.Geometry, []float64{p.Lng, p.Lat})
	}
	if len(res.Legs) > 0 {
		out.Legs = make([]jobRouteLeg, len(res.Legs))
		for i, leg := range res.Legs {
			out.Legs[i] = jobRouteLeg{DistanceM: leg.DistanceM, DurationS: leg.DurationS}
		}
	}
	h.jobRouteCache.Set(cacheKey, out)
	httpx.WriteJSON(w, http.StatusOK, out)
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
			// Round for cache stability (~11 m).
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