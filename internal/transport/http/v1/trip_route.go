package v1

import (
	"context"
	"net/http"

	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/internal/trips"
)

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
		h.enrichTripRouteMatch(r.Context(), &route, t)
	}
	httpx.WriteJSON(w, http.StatusOK, route)
}

func wantMatchedTripRoute(r *http.Request) bool {
	v := r.URL.Query().Get("matched")
	return v == "1" || v == "true"
}

// enrichTripRouteMatch fills matchedGeometry from stored R3b match when present;
// otherwise ephemeral OSRM /match (R3a). Failures leave raw breadcrumbs unchanged.
func (h *Handler) enrichTripRouteMatch(ctx context.Context, route *trips.Route, t trips.Trip) {
	if route == nil {
		return
	}
	if trips.ApplyStoredMatch(route, t) {
		return
	}
	res, err := trips.MatchTrace(ctx, h.deps.Routing, route.Points)
	if err != nil || res == nil {
		return
	}
	trips.ApplyMatchResult(route, res)
}
