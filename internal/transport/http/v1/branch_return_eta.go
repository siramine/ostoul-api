package v1

import (
	"net/http"
	"strings"
	"time"

	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/internal/routing"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

// returnEtaResponse is vehicle → depot ETA (free-flow; D8 honesty).
type returnEtaResponse struct {
	VehicleID  string    `json:"vehicleId"`
	BranchID   string    `json:"branchId"`
	BranchName string    `json:"branchName"`
	DistanceM  float64   `json:"distanceM"`
	DurationS  float64   `json:"durationS"`
	EtaAt      time.Time `json:"etaAt"`
	EtaSource  string    `json:"etaSource"` // osrm | haversine
	FreeFlow   bool      `json:"freeFlow"`  // always true — no traffic-aware copy
}

func (h *Handler) getBranchReturnEta(w http.ResponseWriter, r *http.Request) {
	if !h.requireBranches(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	vehicleID := strings.TrimSpace(r.URL.Query().Get("vehicleId"))
	if vehicleID == "" {
		httpx.WriteError(w, apperr.Validation("vehicleId required", apperr.FieldIssue{Field: "vehicleId", Issue: "required"}))
		return
	}
	h.writeReturnToDepot(w, r, tid, r.PathValue("id"), vehicleID)
}

// getVehicleReturnToDepot is GET /vehicles/{id}/return-to-depot (?branchId= overrides home branch).
func (h *Handler) getVehicleReturnToDepot(w http.ResponseWriter, r *http.Request) {
	if !h.requireBranches(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.Vehicles == nil {
		httpx.WriteError(w, apperr.Unavailable("vehicles unavailable"))
		return
	}
	vehicleID := r.PathValue("id")
	v, err := h.deps.Vehicles.Get(r.Context(), tid, vehicleID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	branchID := strings.TrimSpace(r.URL.Query().Get("branchId"))
	if branchID == "" {
		branchID = strings.TrimSpace(v.BranchID)
	}
	if branchID == "" {
		httpx.WriteError(w, apperr.Validation("vehicle has no home branch", apperr.FieldIssue{Field: "branchId", Issue: "required"}))
		return
	}
	h.writeReturnToDepot(w, r, tid, branchID, vehicleID)
}

func (h *Handler) writeReturnToDepot(w http.ResponseWriter, r *http.Request, tid, branchID, vehicleID string) {
	svc := h.branchesSvc(w)
	if svc == nil {
		return
	}
	br, err := svc.Get(r.Context(), tid, branchID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if br.Lat == nil || br.Lng == nil {
		httpx.WriteError(w, apperr.Validation("branch has no depot coordinates", apperr.FieldIssue{Field: "lat", Issue: "required"}))
		return
	}
	if h.deps.Vehicles == nil {
		httpx.WriteError(w, apperr.Unavailable("vehicles unavailable"))
		return
	}
	if _, err := h.deps.Vehicles.Get(r.Context(), tid, vehicleID); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.Positions == nil {
		httpx.WriteError(w, apperr.Unavailable("positions unavailable"))
		return
	}
	pos, err := h.deps.Positions.LatestForVehicle(r.Context(), tid, vehicleID)
	if err != nil || (pos.Lat == 0 && pos.Lng == 0) {
		httpx.WriteError(w, apperr.Validation("vehicle has no live position", apperr.FieldIssue{Field: "vehicleId", Issue: "no_position"}))
		return
	}
	now := time.Now().UTC()
	distM, etaAt, source := routing.EstimateApproach(
		r.Context(), h.deps.Routing,
		pos.Lat, pos.Lng, *br.Lat, *br.Lng, pos.SpeedKmh, now,
	)
	httpx.WriteJSON(w, http.StatusOK, returnEtaResponse{
		VehicleID:  vehicleID,
		BranchID:   br.ID,
		BranchName: br.Name,
		DistanceM:  distM,
		DurationS:  etaAt.Sub(now).Seconds(),
		EtaAt:      etaAt,
		EtaSource:  source,
		FreeFlow:   true,
	})
}
