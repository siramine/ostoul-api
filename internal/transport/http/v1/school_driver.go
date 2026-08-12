package v1

import (
	"net/http"
	"strings"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/internal/school"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

// schoolActorDriverID resolves the caller's driver id from JWT claim, then dispatch users.driver_id.
func (h *Handler) schoolActorDriverID(r *http.Request) string {
	if p, ok := auth.FromContext(r.Context()); ok {
		if id := strings.TrimSpace(p.DriverID); id != "" {
			return id
		}
	}
	return h.actorDriverID(r)
}

func (h *Handler) getSchoolDriverMe(w http.ResponseWriter, r *http.Request) {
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
	item, err := svc.DriverMe(r.Context(), tid, h.schoolActorDriverID(r))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) listSchoolDriverRunsToday(w http.ResponseWriter, r *http.Request) {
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
	date := strings.TrimSpace(r.URL.Query().Get("date"))
	items, err := svc.ListDriverRunsToday(r.Context(), tid, h.schoolActorDriverID(r), date)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) getSchoolDriverRun(w http.ResponseWriter, r *http.Request) {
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
	run, err := svc.GetRun(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := assertSchoolDriverRunAccess(run, h.schoolActorDriverID(r)); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, run)
}

func (h *Handler) getSchoolDriverRunBoard(w http.ResponseWriter, r *http.Request) {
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
	run, err := svc.GetRun(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := assertSchoolDriverRunAccess(run, h.schoolActorDriverID(r)); err != nil {
		httpx.WriteError(w, err)
		return
	}
	board, err := svc.GetRunBoard(r.Context(), tid, run.ID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, board)
}

func (h *Handler) startSchoolDriverRun(w http.ResponseWriter, r *http.Request) {
	h.mutateSchoolDriverRun(w, r, "start")
}

func (h *Handler) completeSchoolDriverRun(w http.ResponseWriter, r *http.Request) {
	h.mutateSchoolDriverRun(w, r, "complete")
}

func (h *Handler) mutateSchoolDriverRun(w http.ResponseWriter, r *http.Request, action string) {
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
	driverID := h.schoolActorDriverID(r)
	var item school.Run
	switch action {
	case "start":
		item, err = svc.StartRun(r.Context(), tid, r.PathValue("id"), driverID)
	case "complete":
		item, err = svc.CompleteRun(r.Context(), tid, r.PathValue("id"), driverID)
	default:
		httpx.WriteError(w, apperr.Validation("unknown action"))
		return
	}
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "school.driver.run."+action, item.ID)
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) arriveSchoolDriverStop(w http.ResponseWriter, r *http.Request) {
	h.touchSchoolDriverStop(w, r, true)
}

func (h *Handler) departSchoolDriverStop(w http.ResponseWriter, r *http.Request) {
	h.touchSchoolDriverStop(w, r, false)
}

func (h *Handler) touchSchoolDriverStop(w http.ResponseWriter, r *http.Request, arrive bool) {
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
	driverID := h.schoolActorDriverID(r)
	var item school.RunStop
	if arrive {
		item, err = svc.ArriveStop(r.Context(), tid, r.PathValue("id"), r.PathValue("stopId"), driverID)
	} else {
		item, err = svc.DepartStop(r.Context(), tid, r.PathValue("id"), r.PathValue("stopId"), driverID)
	}
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	action := "depart"
	if arrive {
		action = "arrive"
	}
	h.recordAudit(r, tid, "school.driver.stop."+action, r.PathValue("id")+":"+r.PathValue("stopId"))
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) recordSchoolDriverAttendance(w http.ResponseWriter, r *http.Request) {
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
	var in school.AttendanceInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	item, err := svc.RecordAttendance(r.Context(), tid, r.PathValue("id"), h.schoolActorDriverID(r), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "school.driver.attendance", item.ID)
	httpx.WriteJSON(w, http.StatusCreated, item)
}

func (h *Handler) recordSchoolDriverAttendanceBatch(w http.ResponseWriter, r *http.Request) {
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
	var in school.AttendanceBatchInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	items, err := svc.RecordAttendanceBatch(r.Context(), tid, r.PathValue("id"), h.schoolActorDriverID(r), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "school.driver.attendance.batch", r.PathValue("id"))
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) raiseSchoolDriverSOS(w http.ResponseWriter, r *http.Request) {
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
	var in school.SOSInput
	_ = httpx.DecodeJSON(r, &in) // body optional
	item, err := svc.RaiseSOS(r.Context(), tid, r.PathValue("id"), h.schoolActorDriverID(r), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "school.driver.sos", item.ID)
	httpx.WriteJSON(w, http.StatusOK, item)
}

func assertSchoolDriverRunAccess(run school.Run, driverID string) error {
	if strings.TrimSpace(driverID) == "" {
		return apperr.Forbidden("driver profile required")
	}
	if run.DriverID != "" && run.DriverID != driverID {
		return apperr.Forbidden("run not assigned to this driver")
	}
	return nil
}
