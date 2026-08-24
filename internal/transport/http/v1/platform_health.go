package v1

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/internal/platformcontrol"
	"github.com/ostoul/ostoul-api/internal/routing"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

func (h *Handler) registerPlatformHealthRoutes() {
	h.mux.Handle("GET /api/v1/platform/health/summary", h.requirePlatform(true, platformcontrol.PermRead, h.platformHealthSummary))
	h.mux.Handle("GET /api/v1/platform/health/tenants/degraded", h.requirePlatform(true, platformcontrol.PermRead, h.platformHealthDegraded))
	h.mux.Handle("GET /api/v1/platform/health/ingestion", h.requirePlatform(true, platformcontrol.PermOps, h.platformHealthIngestion))
	h.mux.Handle("GET /api/v1/platform/health/ingestion/history", h.requirePlatform(true, platformcontrol.PermOps, h.platformHealthIngestionHistory))
}

func (h *Handler) platformHealthSummary(w http.ResponseWriter, r *http.Request) {
	if h.deps.PlatformHealth == nil {
		httpx.WriteError(w, apperr.Internal("platform health unavailable", nil))
		return
	}
	now := time.Now().UTC()
	agg, err := h.deps.PlatformHealth.FleetAggregates(r.Context())
	if err != nil {
		httpx.WriteError(w, apperr.Internal("fleet aggregates", err))
		return
	}
	ing, err := h.deps.PlatformHealth.Ingestion(r.Context())
	if err != nil {
		httpx.WriteError(w, apperr.Internal("ingestion stats", err))
		return
	}
	cands, err := h.deps.PlatformHealth.ListHealthCandidates(r.Context())
	if err != nil {
		httpx.WriteError(w, apperr.Internal("health candidates", err))
		return
	}
	degraded, critical := platformcontrol.CountHealthStatuses(cands, now)

	httpx.WriteJSON(w, http.StatusOK, platformcontrol.PlatformHealthSummary{
		AsOf: now,
		Tenants: platformcontrol.PlatformTenantHealthCounts{
			Total:     agg.TenantTotal,
			Active:    agg.TenantActive,
			Trialing:  agg.TenantTrialing,
			Suspended: agg.TenantSuspended,
			Degraded:  degraded,
			Critical:  critical,
		},
		Devices: platformcontrol.PlatformDeviceHealthCounts{
			Total:   agg.DeviceTotal,
			Online:  agg.DeviceOnline,
			Stale:   agg.DeviceStale,
			Offline: agg.DeviceOffline,
		},
		Ingestion: ing,
		Services:  h.platformServicesStatus(r.Context()),
	})
}

func (h *Handler) platformHealthDegraded(w http.ResponseWriter, r *http.Request) {
	if h.deps.PlatformHealth == nil {
		httpx.WriteError(w, apperr.Internal("platform health unavailable", nil))
		return
	}
	cands, err := h.deps.PlatformHealth.ListHealthCandidates(r.Context())
	if err != nil {
		httpx.WriteError(w, apperr.Internal("health candidates", err))
		return
	}
	items := platformcontrol.BuildDegradedTenants(cands, time.Now().UTC())
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"items": items,
		"count": len(items),
	})
}

func (h *Handler) platformHealthIngestion(w http.ResponseWriter, r *http.Request) {
	if h.deps.PlatformHealth == nil {
		httpx.WriteError(w, apperr.Internal("platform health unavailable", nil))
		return
	}
	ing, err := h.deps.PlatformHealth.Ingestion(r.Context())
	if err != nil {
		httpx.WriteError(w, apperr.Internal("ingestion stats", err))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, ing)
}

func (h *Handler) platformHealthIngestionHistory(w http.ResponseWriter, r *http.Request) {
	if h.deps.PlatformHealth == nil {
		httpx.WriteError(w, apperr.Internal("platform health unavailable", nil))
		return
	}
	hours := 24
	if raw := r.URL.Query().Get("hours"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 168 {
			httpx.WriteError(w, apperr.Validation("hours must be an integer between 1 and 168"))
			return
		}
		hours = n
	}
	hist, err := h.deps.PlatformHealth.IngestionHistory(r.Context(), hours)
	if err != nil {
		httpx.WriteError(w, apperr.Internal("ingestion history", err))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, hist)
}

func (h *Handler) platformServicesStatus(ctx context.Context) platformcontrol.PlatformServiceStatus {
	out := platformcontrol.PlatformServiceStatus{
		API:      "ready",
		Database: "ready",
	}
	if h.deps.ReadyCheck != nil {
		if err := h.deps.ReadyCheck(ctx); err != nil {
			out.Database = "not_ready"
		}
	}
	if routing.Enabled(h.deps.Routing) {
		pingCtx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
		defer cancel()
		out.Routing = platformcontrol.PlatformRoutingStatus{
			Configured: true,
			Healthy:    h.deps.Routing.Healthy(pingCtx),
		}
	} else {
		out.Routing = platformcontrol.PlatformRoutingStatus{Configured: false}
	}
	return out
}
