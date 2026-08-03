package v1

import (
	"context"
	"net/http"
	"strings"

	"github.com/ostoul/ostoul-api/internal/billing"
	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/internal/reliability"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

type reliabilityTimelineService interface {
	VehicleTimeline(context.Context, string, string) (reliability.VehicleTimeline, error)
}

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
	timeline, ok := h.deps.Reliability.(reliabilityTimelineService)
	if !ok {
		httpx.WriteError(w, apperr.Unavailable("reliability timeline unavailable"))
		return
	}
	out, err := timeline.VehicleTimeline(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}
