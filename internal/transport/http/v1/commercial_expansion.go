package v1

import (
	"net/http"
	"strings"
	"time"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/billing"
	"github.com/ostoul/ostoul-api/internal/fuelanalytics"
	"github.com/ostoul/ostoul-api/internal/onboarding"
	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/internal/reports"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

func (h *Handler) getOnboarding(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementOnboarding) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.Onboarding == nil {
		httpx.WriteError(w, apperr.Unavailable("onboarding unavailable"))
		return
	}
	st, err := h.deps.Onboarding.Get(r.Context(), tid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, st)
}

func (h *Handler) getOnboardingSummary(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementOnboarding) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.Onboarding == nil {
		httpx.WriteError(w, apperr.Unavailable("onboarding unavailable"))
		return
	}
	st, err := h.deps.Onboarding.Get(r.Context(), tid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, onboarding.SummaryFromState(st))
}

func (h *Handler) completeOnboardingStep(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementOnboarding) {
		return
	}
	if h.deps.Onboarding == nil {
		httpx.WriteError(w, apperr.Unavailable("onboarding unavailable"))
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	stepID := r.PathValue("id")
	st, err := h.deps.Onboarding.Complete(r.Context(), tid, stepID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "onboarding.complete", stepID)
	httpx.WriteJSON(w, http.StatusOK, st)
}

func (h *Handler) dismissOnboardingStep(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementOnboarding) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	stepID := r.PathValue("id")
	st, err := h.deps.Onboarding.Dismiss(r.Context(), tid, stepID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "onboarding.dismiss", stepID)
	httpx.WriteJSON(w, http.StatusOK, st)
}

func (h *Handler) createReportSchedule(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementScheduledReports) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.Reports == nil {
		httpx.WriteError(w, apperr.Unavailable("reports unavailable"))
		return
	}
	var in reports.CreateScheduleInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	actor := ""
	if p, ok := auth.FromContext(r.Context()); ok {
		actor = p.UserID
	}
	sch, err := h.deps.Reports.CreateSchedule(r.Context(), tid, actor, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "report_schedule.create", sch.ID)
	httpx.WriteJSON(w, http.StatusCreated, sch)
}

func (h *Handler) previewReportSchedule(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementScheduledReports) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.Reports == nil {
		httpx.WriteError(w, apperr.Unavailable("reports unavailable"))
		return
	}
	var in struct {
		Locale   string `json:"locale"`
		Cadence  string `json:"cadence"`
		Template string `json:"template"`
		From     string `json:"from"`
		To       string `json:"to"`
	}
	if r.ContentLength > 0 {
		if err := httpx.DecodeJSON(r, &in); err != nil {
			httpx.WriteError(w, err)
			return
		}
	}
	locale := strings.ToLower(strings.TrimSpace(in.Locale))
	if locale == "" {
		locale = "en"
	}
	if locale != "en" && locale != "fr" && locale != "ar" {
		httpx.WriteError(w, apperr.Validation("invalid locale", apperr.FieldIssue{Field: "locale", Issue: "must be en, fr, or ar"}))
		return
	}
	cadence := strings.ToLower(strings.TrimSpace(in.Cadence))
	if cadence != reports.CadenceDaily && cadence != reports.CadenceMonthly {
		cadence = reports.CadenceWeekly
	}
	var periodFrom, periodTo time.Time
	if v := strings.TrimSpace(in.From); v != "" {
		periodFrom, err = time.Parse(time.RFC3339, v)
		if err != nil {
			httpx.WriteError(w, apperr.Validation("invalid from", apperr.FieldIssue{Field: "from", Issue: "RFC3339 required"}))
			return
		}
	}
	if v := strings.TrimSpace(in.To); v != "" {
		periodTo, err = time.Parse(time.RFC3339, v)
		if err != nil {
			httpx.WriteError(w, apperr.Validation("invalid to", apperr.FieldIssue{Field: "to", Issue: "RFC3339 required"}))
			return
		}
	}
	if !periodFrom.IsZero() && periodTo.IsZero() || periodFrom.IsZero() && !periodTo.IsZero() {
		httpx.WriteError(w, apperr.Validation("period incomplete", apperr.FieldIssue{Field: "from", Issue: "from and to required together"}))
		return
	}
	subject, htmlBody, err := h.deps.Reports.Preview(r.Context(), tid, reports.PreviewRequest{
		Locale: locale, Cadence: cadence, Template: in.Template, From: periodFrom, To: periodTo,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"subject": subject, "html": htmlBody})
}

func (h *Handler) listReportSchedules(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementScheduledReports) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	items, err := h.deps.Reports.ListSchedules(r.Context(), tid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) deleteReportSchedule(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementScheduledReports) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	id := r.PathValue("id")
	if err := h.deps.Reports.DeleteSchedule(r.Context(), tid, id); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "report_schedule.delete", id)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) runReportSchedule(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementScheduledReports) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	run, err := h.deps.Reports.RunNow(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "report_schedule.run", run.ID)
	httpx.WriteJSON(w, http.StatusOK, run)
}

func (h *Handler) listReportRuns(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementScheduledReports) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	items, err := h.deps.Reports.ListRuns(r.Context(), tid, 50)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) getReportRunHTML(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementScheduledReports) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	subject, htmlBody, err := h.deps.Reports.GetRunHTML(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"subject": subject, "html": htmlBody})
}

func (h *Handler) fuelAnalyticsSummary(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementFuelAnalytics) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.FuelAnalytics == nil {
		httpx.WriteError(w, apperr.Unavailable("fuel analytics unavailable"))
		return
	}
	from, to := parseFromTo(r)
	st, err := h.deps.FuelAnalytics.Summary(r.Context(), tid, from, to)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, st)
}

func (h *Handler) fuelAnalyticsByVehicle(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementFuelAnalytics) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	from, to := parseFromTo(r)
	items, err := h.deps.FuelAnalytics.ByVehicle(r.Context(), tid, from, to)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) fuelProbeSeries(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementFuelAnalytics) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.FuelAnalytics == nil {
		httpx.WriteError(w, apperr.Unavailable("fuel analytics unavailable"))
		return
	}
	from, to := parseFromTo(r)
	// Default last 24h for probe series when client omits range (parseFromTo may use 30d).
	if r.URL.Query().Get("from") == "" && r.URL.Query().Get("to") == "" {
		to = time.Now().UTC()
		from = to.Add(-24 * time.Hour)
	}
	out, err := h.deps.FuelAnalytics.ProbeSeries(r.Context(), tid, fuelanalytics.ProbeSeriesOpts{
		VehicleID: r.URL.Query().Get("vehicleId"),
		From:      from,
		To:        to,
		Bucket:    r.URL.Query().Get("bucket"),
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) patchLocale(w http.ResponseWriter, r *http.Request) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	p, ok := auth.FromContext(r.Context())
	if !ok || p.UserID == "" {
		httpx.WriteError(w, apperr.Unauthorized(""))
		return
	}
	var body struct {
		Locale string `json:"locale"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	locale := strings.ToLower(strings.TrimSpace(body.Locale))
	if locale != "en" && locale != "fr" && locale != "ar" {
		httpx.WriteError(w, apperr.Validation("invalid locale", apperr.FieldIssue{Field: "locale", Issue: "must be en, fr, or ar"}))
		return
	}
	if h.deps.LocaleStore == nil {
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"locale": locale})
		return
	}
	if err := h.deps.LocaleStore.SetUserLocale(r.Context(), p.UserID, locale); err != nil {
		httpx.WriteError(w, err)
		return
	}
	_ = tid
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"locale": locale})
}

func parseFromTo(r *http.Request) (time.Time, time.Time) {
	q := r.URL.Query()
	var from, to time.Time
	if v := q.Get("from"); v != "" {
		from, _ = time.Parse(time.RFC3339, v)
	}
	if v := q.Get("to"); v != "" {
		to, _ = time.Parse(time.RFC3339, v)
	}
	return from, to
}
