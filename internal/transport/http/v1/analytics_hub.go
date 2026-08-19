package v1

import (
	"net/http"
	"time"

	"github.com/ostoul/ostoul-api/internal/billing"
	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/internal/reports"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

func (h *Handler) analyticsHubCatalog(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementAnalytics) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	catalog := reports.BuildCatalog(func(flag string) bool {
		return h.hasEntitlement(r.Context(), tid, flag)
	})
	httpx.WriteJSON(w, http.StatusOK, catalog)
}

func (h *Handler) analyticsHubSummary(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementAnalytics) {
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
	from, to := parseFromTo(r)
	now := time.Now().UTC()
	if from.IsZero() && to.IsZero() {
		from, to = calendarMonthRangeUTC(now)
	} else if from.IsZero() {
		from = time.Date(to.Year(), to.Month(), 1, 0, 0, 0, 0, time.UTC)
	} else if to.IsZero() {
		to = now
	}
	opts := reports.HubSummaryOpts{
		IncludeFuelAnomalies: h.hasEntitlement(r.Context(), tid, billing.EntitlementFuelAnalytics),
		IncludeMaintenance: h.hasEntitlement(r.Context(), tid, billing.EntitlementAnalytics) ||
			h.hasEntitlement(r.Context(), tid, billing.EntitlementMaintenanceDepth),
	}
	out, err := h.deps.Reports.HubSummary(r.Context(), tid, from, to, opts)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.hasEntitlement(r.Context(), tid, billing.EntitlementReliability) && h.deps.Reliability != nil {
		rel, err := h.deps.Reliability.Summary(r.Context(), tid)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		section := &reports.HubReliabilitySummary{
			TotalVehicles:  rel.TotalVehicles,
			StaleOrOffline: rel.StaleOrOffline,
		}
		if h.hasEntitlement(r.Context(), tid, billing.EntitlementSupport) {
			section.OpenSupportTickets = rel.OpenSupportTickets
		}
		out.Reliability = section
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// calendarMonthRangeUTC returns [month start, next month start) in UTC.
func calendarMonthRangeUTC(now time.Time) (time.Time, time.Time) {
	now = now.UTC()
	from := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	to := from.AddDate(0, 1, 0)
	return from, to
}
