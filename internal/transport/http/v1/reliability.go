package v1

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/ostoul/ostoul-api/internal/billing"
	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/internal/reliability"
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
