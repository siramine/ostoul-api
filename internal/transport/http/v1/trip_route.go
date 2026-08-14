package v1

import (
	"context"
	"net/http"
	"time"

	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/internal/routing"
	"github.com/ostoul/ostoul-api/internal/trips"
)

// tripMatchTimeout caps ephemeral OSRM /match on GET /trips/{id}/route?matched=1.
const tripMatchTimeout = 8 * time.Second

func (h *Handler) getTripRoute(w http.ResponseWriter, r *http.Request) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	t, err := h.deps.Trips.Get(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.TripPlay == nil {
		httpx.WriteJSON(w, http.StatusOK, trips.Route{TripID: t.ID, Points: []trips.RoutePoint{}})
		return
	}
	route, err := h.deps.TripPlay.Route(r.Context(), tid, t)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if wantMatchedTripRoute(r) {
		h.enrichTripRouteMatch(r.Context(), &route)
	}
	httpx.WriteJSON(w, http.StatusOK, route)
}

func wantMatchedTripRoute(r *http.Request) bool {
	v := r.URL.Query().Get("matched")
	return v == "1" || v == "true"
}

// enrichTripRouteMatch fills matchedGeometry via OSRM /match when enabled.
// Failures leave the raw breadcrumb route unchanged (never error the HTTP response).
func (h *Handler) enrichTripRouteMatch(ctx context.Context, route *trips.Route) {
	if route == nil || !routing.Enabled(h.deps.Routing) || len(route.Points) < 2 {
		return
	}
	pts := make([]routing.LatLng, 0, len(route.Points))
	ts := make([]time.Time, 0, len(route.Points))
	for _, p := range route.Points {
		if p.Lat == 0 && p.Lng == 0 {
			continue
		}
		pts = append(pts, routing.LatLng{Lat: p.Lat, Lng: p.Lng})
		ts = append(ts, p.T)
	}
	if len(pts) < 2 {
		return
	}

	mctx, cancel := context.WithTimeout(ctx, tripMatchTimeout)
	defer cancel()
	res, err := h.deps.Routing.Match(mctx, "", pts, routing.MatchOpts{
		Overview:   "simplified",
		Geometries: "geojson",
		Timestamps: ts,
		Gaps:       "split",
		Tidy:       true,
	})
	if err != nil || res == nil || len(res.Geometry) < 2 {
		return
	}

	route.MatchedGeometry = make([][]float64, 0, len(res.Geometry))
	for _, g := range res.Geometry {
		route.MatchedGeometry = append(route.MatchedGeometry, []float64{g.Lng, g.Lat})
	}
	route.MatchedDistanceM = res.DistanceM
	route.Source = "osrm_match"
}
