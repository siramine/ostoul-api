package v1

import (
	"math"
	"net/http"

	"github.com/ostoul/ostoul-api/internal/dispatch"
	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/internal/routing"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

// jobOptimizeResponse is POST /jobs/{id}/optimize (suggest; optional apply).
type jobOptimizeResponse struct {
	SuggestedStopIds []string             `json:"suggestedStopIds"`
	Savings          jobOptimizeSavings   `json:"savings"`
	Current          jobOptimizeTourStats `json:"current,omitempty"`
	Suggested        jobOptimizeTourStats `json:"suggested,omitempty"`
	Applied          bool                 `json:"applied,omitempty"`
	Job              *dispatch.Job        `json:"job,omitempty"`
}

type jobOptimizeSavings struct {
	DurationS float64 `json:"durationS"`
	DistanceM float64 `json:"distanceM"`
}

type jobOptimizeTourStats struct {
	DurationS float64 `json:"durationS"`
	DistanceM float64 `json:"distanceM"`
}

type jobOptimizeBody struct {
	Apply bool `json:"apply"`
}

func (h *Handler) optimizeJobStops(w http.ResponseWriter, r *http.Request) {
	h.optimizeJobStopsInner(w, r, false)
}

func (h *Handler) optimizeJobStopsApply(w http.ResponseWriter, r *http.Request) {
	h.optimizeJobStopsInner(w, r, true)
}

func (h *Handler) optimizeJobStopsInner(w http.ResponseWriter, r *http.Request, forceApply bool) {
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

	var body jobOptimizeBody
	_ = httpx.DecodeJSON(r, &body)
	apply := forceApply || body.Apply
	if apply {
		// Same write gate as PUT …/stops/order (dispatch); optional Idempotency-Key.
		if !h.claimHTTPIdempotency(w, r, "http:job-optimize-apply") {
			return
		}
	}

	if !routing.Enabled(h.deps.Routing) {
		httpx.WriteError(w, apperr.Unavailable("routing unavailable: OSTOUL_OSRM_URL not configured"))
		return
	}

	optStops, fixedPrefix := optimizableJobStops(j)
	if len(optStops) < 2 {
		httpx.WriteError(w, apperr.Validation("need at least 2 pending stops with coordinates to optimize"))
		return
	}
	if len(optStops) > routing.MaxOptimizeStops {
		httpx.WriteJSON(w, http.StatusBadRequest, apperr.Envelope{Error: apperr.Validation(
			"too many stops to optimize (max 12)",
			apperr.FieldIssue{Field: "stops", Issue: "max 12 pending stops with coordinates"},
		)})
		return
	}

	pts := make([]routing.LatLng, 0, len(optStops)+1)
	fixedStart := false
	if j.VehicleID != "" && h.deps.Positions != nil {
		pos, err := h.deps.Positions.LatestForVehicle(r.Context(), tid, j.VehicleID)
		if err == nil && !(pos.Lat == 0 && pos.Lng == 0) {
			pts = append(pts, routing.LatLng{Lat: pos.Lat, Lng: pos.Lng})
			fixedStart = true
		}
	}
	for _, st := range optStops {
		pts = append(pts, routing.LatLng{Lat: st.Lat, Lng: st.Lng})
	}
	if len(pts) < 2 {
		httpx.WriteError(w, apperr.Validation("need at least 2 points for optimize"))
		return
	}

	table, err := h.deps.Routing.Table(r.Context(), "", pts)
	if err != nil {
		httpx.WriteError(w, apperr.Unavailable("routing unavailable"))
		return
	}

	currentOrder := make([]int, len(pts))
	for i := range currentOrder {
		currentOrder[i] = i
	}
	curDur := routing.PathCost(table.Durations, currentOrder)
	curDist := routing.PathCost(table.Distances, currentOrder)

	opt := routing.OptimizeOpenPath(table.Durations, table.Distances, fixedStart)
	sugDur := opt.DurationS
	sugDist := opt.DistanceM
	if math.IsInf(sugDur, 1) || math.IsNaN(sugDur) {
		httpx.WriteError(w, apperr.Unavailable("routing unavailable: no path between stops"))
		return
	}

	stopOffset := 0
	if fixedStart {
		stopOffset = 1
	}
	suggestedIDs := make([]string, 0, len(optStops))
	for _, idx := range opt.Order {
		if fixedStart && idx == 0 {
			continue
		}
		si := idx - stopOffset
		if si < 0 || si >= len(optStops) {
			continue
		}
		suggestedIDs = append(suggestedIDs, optStops[si].ID)
	}
	if len(suggestedIDs) != len(optStops) {
		suggestedIDs = make([]string, len(optStops))
		for i, st := range optStops {
			suggestedIDs[i] = st.ID
		}
		sugDur, sugDist = curDur, curDist
	}

	saveDur := curDur - sugDur
	saveDist := curDist - sugDist
	if saveDur < 0 {
		saveDur = 0
	}
	if saveDist < 0 {
		saveDist = 0
	}

	out := jobOptimizeResponse{
		SuggestedStopIds: suggestedIDs,
		Savings:          jobOptimizeSavings{DurationS: saveDur, DistanceM: saveDist},
		Current:          jobOptimizeTourStats{DurationS: curDur, DistanceM: curDist},
		Suggested:        jobOptimizeTourStats{DurationS: sugDur, DistanceM: sugDist},
	}

	if apply {
		fullOrder := make([]string, 0, len(fixedPrefix)+len(suggestedIDs))
		fullOrder = append(fullOrder, fixedPrefix...)
		fullOrder = append(fullOrder, suggestedIDs...)
		seen := make(map[string]struct{}, len(fullOrder))
		for _, id := range fullOrder {
			seen[id] = struct{}{}
		}
		for _, st := range j.Stops {
			if _, ok := seen[st.ID]; !ok {
				fullOrder = append(fullOrder, st.ID)
			}
		}
		if err := h.deps.Dispatch.ReorderStops(r.Context(), tid, jobID, fullOrder); err != nil {
			httpx.WriteError(w, err)
			return
		}
		h.invalidateJobRouteCache(tid, jobID)
		updated, err := h.deps.Dispatch.GetJob(r.Context(), tid, jobID)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		out.Applied = true
		out.Job = &updated
		h.recordAudit(r, tid, "job.stops.optimize_apply", jobID)
	}

	httpx.WriteJSON(w, http.StatusOK, out)
}

// optimizableJobStops returns pending/en_route/arrived stops with coords (reorderable),
// and fixedPrefix stop IDs (completed/skipped/failed) in current seq order.
func optimizableJobStops(j dispatch.Job) (opt []dispatch.Stop, fixedPrefix []string) {
	for _, st := range j.Stops {
		switch st.Status {
		case dispatch.StopCompleted, dispatch.StopSkipped, dispatch.StopFailed:
			fixedPrefix = append(fixedPrefix, st.ID)
			continue
		}
		if st.Lat == 0 && st.Lng == 0 {
			continue
		}
		opt = append(opt, st)
	}
	return opt, fixedPrefix
}

// roadEtaSecForAssign returns free-flow OSRM seconds from vehicle → first pending stop, or -1 if unavailable.
func (h *Handler) roadEtaSecForAssign(r *http.Request, tid, vehicleID, jobID string) float64 {
	if !routing.Enabled(h.deps.Routing) || vehicleID == "" || jobID == "" || h.deps.Positions == nil {
		return -1
	}
	j, err := h.deps.Dispatch.GetJob(r.Context(), tid, jobID)
	if err != nil {
		return -1
	}
	var stop *dispatch.Stop
	for i := range j.Stops {
		st := &j.Stops[i]
		if st.Status == dispatch.StopCompleted || st.Status == dispatch.StopSkipped || st.Status == dispatch.StopFailed {
			continue
		}
		if st.Lat == 0 && st.Lng == 0 {
			continue
		}
		stop = st
		break
	}
	if stop == nil {
		return -1
	}
	pos, err := h.deps.Positions.LatestForVehicle(r.Context(), tid, vehicleID)
	if err != nil || (pos.Lat == 0 && pos.Lng == 0) {
		return -1
	}
	res, err := h.deps.Routing.Route(r.Context(), "", []routing.LatLng{
		{Lat: pos.Lat, Lng: pos.Lng},
		{Lat: stop.Lat, Lng: stop.Lng},
	}, routing.RouteOpts{Overview: "false", Geometries: "geojson"})
	if err != nil || res == nil {
		return -1
	}
	return res.DurationS
}
