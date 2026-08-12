package v1

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/internal/school"
)

func (h *Handler) materializeSchoolRuns(w http.ResponseWriter, r *http.Request) {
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
	var in school.MaterializeRunsInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	items, err := svc.MaterializeRuns(r.Context(), tid, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "school.runs.materialize", in.Date)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) listSchoolRuns(w http.ResponseWriter, r *http.Request) {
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
	f := school.RunListFilter{
		Date:      strings.TrimSpace(r.URL.Query().Get("date")),
		Status:    strings.TrimSpace(r.URL.Query().Get("status")),
		RouteID:   strings.TrimSpace(r.URL.Query().Get("routeId")),
		DriverID:  strings.TrimSpace(r.URL.Query().Get("driverId")),
		VehicleID: strings.TrimSpace(r.URL.Query().Get("vehicleId")),
	}
	items, err := svc.ListRuns(r.Context(), tid, f)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) getSchoolRun(w http.ResponseWriter, r *http.Request) {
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
	item, err := svc.GetRun(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) getSchoolRunBoard(w http.ResponseWriter, r *http.Request) {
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
	item, err := svc.GetRunBoard(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) patchSchoolRun(w http.ResponseWriter, r *http.Request) {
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
	var raw map[string]json.RawMessage
	if err := httpx.DecodeJSON(r, &raw); err != nil {
		httpx.WriteError(w, err)
		return
	}
	var in school.PatchRunInput
	if v, ok := raw["status"]; ok {
		var s string
		if err := json.Unmarshal(v, &s); err != nil {
			httpx.WriteError(w, err)
			return
		}
		in.Status = &s
	}
	if v, ok := raw["notes"]; ok {
		var s string
		if err := json.Unmarshal(v, &s); err != nil {
			httpx.WriteError(w, err)
			return
		}
		in.Notes = &s
	}
	item, err := svc.PatchRun(r.Context(), tid, r.PathValue("id"), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "school.run.patch", item.ID)
	httpx.WriteJSON(w, http.StatusOK, item)
}
