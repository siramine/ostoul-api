package v1

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ostoul/ostoul-api/internal/billing"
	"github.com/ostoul/ostoul-api/internal/driversafety"
	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

func (h *Handler) driverSafetySvc(w http.ResponseWriter) driversafety.Service {
	if h.deps.DriverSafety == nil {
		httpx.WriteError(w, apperr.Unavailable("driver safety unavailable"))
		return nil
	}
	return h.deps.DriverSafety
}

func (h *Handler) requireDriverSafety(w http.ResponseWriter, r *http.Request) bool {
	return h.requireEntitlement(w, r, billing.EntitlementDriverSafety)
}

func (h *Handler) getDriverSafety(w http.ResponseWriter, r *http.Request) {
	if !h.requireDriverSafety(w, r) {
		return
	}
	svc := h.driverSafetySvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := svc.GetSafety(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) getDriverSafetyHistory(w http.ResponseWriter, r *http.Request) {
	if !h.requireDriverSafety(w, r) {
		return
	}
	svc := h.driverSafetySvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	from, to, err := parseSafetyHistoryRange(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	items, err := svc.History(r.Context(), tid, r.PathValue("id"), from, to)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if items == nil {
		items = []driversafety.HistoryItem{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) getSafetyFleetSummary(w http.ResponseWriter, r *http.Request) {
	if !h.requireDriverSafety(w, r) {
		return
	}
	svc := h.driverSafetySvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := svc.FleetSummary(r.Context(), tid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func parseSafetyHistoryRange(r *http.Request) (from, to time.Time, err error) {
	q := r.URL.Query()
	fromS := strings.TrimSpace(q.Get("from"))
	toS := strings.TrimSpace(q.Get("to"))
	now := time.Now().UTC()
	to = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	from = to.AddDate(0, 0, -29)
	if daysS := strings.TrimSpace(q.Get("days")); daysS != "" && fromS == "" && toS == "" {
		days, e := strconv.Atoi(daysS)
		if e != nil || days < 1 || days > 366 {
			return time.Time{}, time.Time{}, apperr.Validation("days must be 1..366", apperr.FieldIssue{Field: "days", Issue: "invalid"})
		}
		from = to.AddDate(0, 0, -(days - 1))
		return from, to, nil
	}
	if fromS != "" {
		from, err = time.ParseInLocation("2006-01-02", fromS, time.UTC)
		if err != nil {
			return time.Time{}, time.Time{}, apperr.Validation("from must be YYYY-MM-DD", apperr.FieldIssue{Field: "from", Issue: "invalid"})
		}
	}
	if toS != "" {
		to, err = time.ParseInLocation("2006-01-02", toS, time.UTC)
		if err != nil {
			return time.Time{}, time.Time{}, apperr.Validation("to must be YYYY-MM-DD", apperr.FieldIssue{Field: "to", Issue: "invalid"})
		}
	}
	if to.Before(from) {
		return time.Time{}, time.Time{}, apperr.Validation("to must be on or after from", apperr.FieldIssue{Field: "to", Issue: "ordering"})
	}
	return from, to, nil
}

func (h *Handler) listCoaching(w http.ResponseWriter, r *http.Request) {
	if !h.requireDriverSafety(w, r) {
		return
	}
	svc := h.driverSafetySvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	if status != "" && !driversafety.ValidCoachingStatus(status) {
		httpx.WriteError(w, apperr.Validation("invalid status", apperr.FieldIssue{Field: "status", Issue: "invalid"}))
		return
	}
	sla := strings.TrimSpace(r.URL.Query().Get("sla"))
	if !driversafety.ValidSLAFilter(sla) {
		httpx.WriteError(w, apperr.Validation("invalid sla", apperr.FieldIssue{Field: "sla", Issue: "invalid"}))
		return
	}
	res, err := svc.ListCoaching(r.Context(), tid, driversafety.CoachingFilter{
		DriverID: strings.TrimSpace(r.URL.Query().Get("driverId")),
		Status:   status,
		SLA:      sla,
		Params:   httpx.PageParams(r),
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) createCoaching(w http.ResponseWriter, r *http.Request) {
	if !h.requireDriverSafety(w, r) {
		return
	}
	svc := h.driverSafetySvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var in driversafety.CreateCoachingInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	item, err := svc.CreateCoaching(r.Context(), tid, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "driver.coaching.create", item.ID)
	httpx.WriteJSON(w, http.StatusCreated, item)
}

func (h *Handler) patchCoaching(w http.ResponseWriter, r *http.Request) {
	if !h.requireDriverSafety(w, r) {
		return
	}
	svc := h.driverSafetySvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var in driversafety.PatchCoachingInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	item, err := svc.PatchCoaching(r.Context(), tid, r.PathValue("id"), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "driver.coaching.patch", item.ID)
	httpx.WriteJSON(w, http.StatusOK, item)
}
