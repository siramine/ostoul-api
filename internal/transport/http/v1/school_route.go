package v1

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/internal/platform/ttlcache"
	"github.com/ostoul/ostoul-api/internal/routing"
	"github.com/ostoul/ostoul-api/internal/school"
)

// schoolRouteResponse is GET /school/routes/{id}/route (OSRM free-flow corridor).
type schoolRouteResponse struct {
	DistanceM float64          `json:"distanceM"`
	DurationS float64          `json:"durationS"`
	Geometry  [][]float64      `json:"geometry"` // [[lng,lat],…]
	Legs      []schoolRouteLeg `json:"legs,omitempty"`
	Source    string           `json:"source,omitempty"` // osrm when geometry present
}

type schoolRouteLeg struct {
	DistanceM float64 `json:"distanceM"`
	DurationS float64 `json:"durationS"`
}

func (h *Handler) ensureSchoolRouteCache() {
	if h.schoolRouteCache != nil {
		return
	}
	ttl := h.deps.JobRouteCacheTTL
	if ttl <= 0 {
		ttl = 120 * time.Second
	}
	h.schoolRouteCache = ttlcache.New[schoolRouteResponse](ttl)
}

func (h *Handler) invalidateSchoolRouteCache(tenantID, routeID string) {
	h.ensureSchoolRouteCache()
	h.schoolRouteCache.DeletePrefix(tenantID + "|" + routeID + "|")
}

func (h *Handler) getSchoolRouteGeometry(w http.ResponseWriter, r *http.Request) {
	if !h.requireSchool(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.schoolSvc(w)
	if svc == nil {
		return
	}
	routeID := r.PathValue("id")
	if _, err := svc.GetRoute(r.Context(), tid, routeID); err != nil {
		httpx.WriteError(w, err)
		return
	}

	empty := schoolRouteResponse{Geometry: [][]float64{}}
	if !routing.Enabled(h.deps.Routing) {
		httpx.WriteJSON(w, http.StatusOK, empty)
		return
	}

	stops, err := svc.ListStops(r.Context(), tid, routeID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	pts, fp, ok := schoolRouteWaypoints(stops)
	if !ok {
		httpx.WriteJSON(w, http.StatusOK, empty)
		return
	}

	h.ensureSchoolRouteCache()
	cacheKey := tid + "|" + routeID + "|" + fp
	if cached, hit := h.schoolRouteCache.Get(cacheKey); hit {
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

	out := schoolRouteResponse{
		DistanceM: res.DistanceM,
		DurationS: res.DurationS,
		Geometry:  make([][]float64, 0, len(res.Geometry)),
		Source:    "osrm",
	}
	for _, p := range res.Geometry {
		out.Geometry = append(out.Geometry, []float64{p.Lng, p.Lat})
	}
	if len(res.Legs) > 0 {
		out.Legs = make([]schoolRouteLeg, len(res.Legs))
		for i, leg := range res.Legs {
			out.Legs[i] = schoolRouteLeg{DistanceM: leg.DistanceM, DurationS: leg.DurationS}
		}
	}
	h.schoolRouteCache.Set(cacheKey, out)
	httpx.WriteJSON(w, http.StatusOK, out)
}

func schoolRouteWaypoints(stops []school.Stop) ([]routing.LatLng, string, bool) {
	pts := make([]routing.LatLng, 0, len(stops))
	var fpParts []string
	for _, st := range stops {
		if st.Lat == nil || st.Lng == nil {
			continue
		}
		pts = append(pts, routing.LatLng{Lat: *st.Lat, Lng: *st.Lng})
		fpParts = append(fpParts, fmt.Sprintf("%s:%.5f:%.5f", st.ID, *st.Lat, *st.Lng))
	}
	if len(pts) < 2 {
		return nil, "", false
	}
	return pts, strings.Join(fpParts, "|"), true
}
