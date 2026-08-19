package v1

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/billing"
	"github.com/ostoul/ostoul-api/internal/installations"
	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/internal/reliability"
	"github.com/ostoul/ostoul-api/internal/support"
	"github.com/ostoul/ostoul-api/internal/warranty"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/paging"
)

func (h *Handler) reliabilitySummary(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementReliability) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.Reliability == nil {
		httpx.WriteJSON(w, http.StatusOK, reliability.Summary{})
		return
	}
	st, err := h.deps.Reliability.Summary(r.Context(), tid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.hasEntitlement(r.Context(), tid, billing.EntitlementSupport) && h.deps.Support != nil {
		tickets, err := h.deps.Support.ListTickets(r.Context(), tid, support.ListFilter{
			OpenOnly: true,
			Limit:    500,
		})
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		for _, t := range tickets {
			if t.VehicleID != "" {
				st.OpenSupportTickets++
			}
		}
	}
	httpx.WriteJSON(w, http.StatusOK, st)
}

func (h *Handler) reliabilityVehicles(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementReliability) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.Reliability == nil {
		httpx.WriteJSON(w, http.StatusOK, map[string]any{
			"items": []any{}, "total": 0, "page": 1, "pageSize": 50,
		})
		return
	}
	f := reliability.ListFilter{
		Presence: strings.TrimSpace(r.URL.Query().Get("presence")),
		Query:    strings.TrimSpace(r.URL.Query().Get("q")),
		Params:   httpx.PageParams(r),
	}
	switch f.Presence {
	case "", "online", "stale", "offline":
	default:
		httpx.WriteError(w, apperr.Validation("invalid presence filter", apperr.FieldIssue{
			Field: "presence",
			Issue: "must be online, stale, or offline",
		}))
		return
	}
	res, err := h.deps.Reliability.ListVehicles(r.Context(), tid, f)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) reliabilityVehicleDetail(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementReliability) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.Reliability == nil {
		httpx.WriteError(w, apperr.Unavailable("reliability unavailable"))
		return
	}
	res, err := h.deps.Reliability.ListVehicles(r.Context(), tid, reliability.ListFilter{
		VehicleID: r.PathValue("id"),
		Params:    paging.Params{Page: 1, PageSize: 1},
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if len(res.Items) == 0 {
		httpx.WriteError(w, apperr.NotFound("vehicle"))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res.Items[0])
}

func (h *Handler) reliabilityVehicleTimeline(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementReliability) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.Reliability == nil {
		httpx.WriteError(w, apperr.Unavailable("reliability unavailable"))
		return
	}
	limit := 50
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			httpx.WriteError(w, apperr.Validation("invalid limit", apperr.FieldIssue{
				Field: "limit",
				Issue: "must be a positive integer",
			}))
			return
		}
		limit = n
	}
	out, err := h.deps.Reliability.VehicleTimeline(r.Context(), tid, r.PathValue("id"), reliability.TimelineFilter{
		Limit: limit,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) reliabilityVehicleOpsContext(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementReliability) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.Reliability == nil {
		httpx.WriteError(w, apperr.Unavailable("reliability unavailable"))
		return
	}
	vehicleID := r.PathValue("id")
	res, err := h.deps.Reliability.ListVehicles(r.Context(), tid, reliability.ListFilter{
		VehicleID: vehicleID,
		Params:    paging.Params{Page: 1, PageSize: 1},
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if len(res.Items) == 0 {
		httpx.WriteError(w, apperr.NotFound("vehicle"))
		return
	}
	vehicle := res.Items[0]

	out := reliability.VehicleOpsContext{
		Vehicle:               vehicle,
		OpenTickets:           []reliability.TicketSummary{},
		ActiveInstallSessions: []reliability.InstallSessionSummary{},
	}

	if h.hasEntitlement(r.Context(), tid, billing.EntitlementSupport) && h.deps.Support != nil {
		tickets, err := h.deps.Support.ListTickets(r.Context(), tid, support.ListFilter{
			VehicleID: vehicleID,
			OpenOnly:  true,
			Limit:     20,
		})
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		for _, t := range tickets {
			out.OpenTickets = append(out.OpenTickets, reliability.TicketSummary{
				ID: t.ID, Subject: t.Subject, Severity: t.Severity, Status: t.Status,
				SLADueAt: t.SLADueAt, CreatedAt: t.CreatedAt,
			})
		}
	}

	if h.hasEntitlement(r.Context(), tid, billing.EntitlementInstallWorkflow) && h.deps.Installations != nil {
		seen := map[string]struct{}{}
		addInstall := func(items []installations.Session) {
			for _, s := range items {
				if _, ok := seen[s.ID]; ok {
					continue
				}
				seen[s.ID] = struct{}{}
				out.ActiveInstallSessions = append(out.ActiveInstallSessions, reliability.InstallSessionSummary{
					ID: s.ID, Status: s.Status, DeviceID: s.DeviceID, CreatedAt: s.CreatedAt,
				})
			}
		}
		byVehicle, err := h.deps.Installations.List(r.Context(), tid, installations.ListFilter{
			VehicleID:  vehicleID,
			ActiveOnly: true,
			Limit:      20,
		})
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		addInstall(byVehicle)
		if vehicle.DeviceID != "" {
			byDevice, err := h.deps.Installations.List(r.Context(), tid, installations.ListFilter{
				DeviceID:   vehicle.DeviceID,
				ActiveOnly: true,
				Limit:      20,
			})
			if err != nil {
				httpx.WriteError(w, err)
				return
			}
			addInstall(byDevice)
		}
	}

	if h.hasEntitlement(r.Context(), tid, billing.EntitlementWarranty) && h.deps.Warranty != nil && vehicle.DeviceID != "" {
		warranties, err := h.deps.Warranty.ListWarranties(r.Context(), tid, warranty.ListFilter{
			DeviceID: vehicle.DeviceID,
			Status:   warranty.StatusActive,
			Limit:    1,
		})
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		if len(warranties) > 0 {
			w := warranties[0]
			out.Warranty = &reliability.WarrantyHint{
				ID: w.ID, Status: w.Status, Provider: w.Provider, EndsAt: w.EndsAt,
			}
		}
		rmas, err := h.deps.Warranty.ListRMA(r.Context(), tid, warranty.ListFilter{
			DeviceID: vehicle.DeviceID,
			Limit:    20,
		})
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		for _, c := range rmas {
			if c.Status == warranty.RMAClosed || c.Status == warranty.RMARejected {
				continue
			}
			out.OpenRMACases = append(out.OpenRMACases, reliability.RMAHint{
				ID: c.ID, Status: c.Status, Reason: c.Reason, CreatedAt: c.CreatedAt,
			})
		}
		if out.OpenRMACases == nil {
			out.OpenRMACases = []reliability.RMAHint{}
		}
	}

	out.Actions = reliability.SuggestedActions(vehicle, out.OpenTickets, out.ActiveInstallSessions)
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) reliabilityCreateSupportTicket(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementReliability) {
		return
	}
	if !h.requireEntitlement(w, r, billing.EntitlementSupport) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.Reliability == nil {
		httpx.WriteError(w, apperr.Unavailable("reliability unavailable"))
		return
	}
	svc := h.supportSvc(w)
	if svc == nil {
		return
	}
	vehicleID := r.PathValue("id")
	res, err := h.deps.Reliability.ListVehicles(r.Context(), tid, reliability.ListFilter{
		VehicleID: vehicleID,
		Params:    paging.Params{Page: 1, PageSize: 1},
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if len(res.Items) == 0 {
		httpx.WriteError(w, apperr.NotFound("vehicle"))
		return
	}
	vehicle := res.Items[0]

	var body reliability.CreateSupportTicketInput
	if r.ContentLength != 0 {
		if err := httpx.DecodeJSON(r, &body); err != nil {
			httpx.WriteError(w, err)
			return
		}
	}
	primary := reliability.PrimaryRecommendation(vehicle, body.Recommendation)
	in := support.CreateTicketInput{
		Subject:     reliability.SupportTicketSubject(vehicle, primary),
		Description: reliability.SupportTicketDescription(vehicle, primary, body.Note),
		Severity:    reliability.SupportTicketSeverity(vehicle, primary),
		VehicleID:   vehicleID,
		DeviceID:    vehicle.DeviceID,
	}
	actor := ""
	if p, ok := auth.FromContext(r.Context()); ok {
		actor = p.UserID
	}
	item, err := svc.CreateTicket(r.Context(), tid, actor, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "reliability.support_ticket.create", item.ID)
	httpx.WriteJSON(w, http.StatusCreated, item)
}
