package v1

import (
	"context"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ostoul/ostoul-api/internal/billing"
	"github.com/ostoul/ostoul-api/internal/catalog"
	"github.com/ostoul/ostoul-api/internal/integrations"
	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

func (h *Handler) integrationHubSummary(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementAPIKeys) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	out := integrations.HubSummary{
		HasApiKeys:           true,
		HasFuelImportHistory: h.hasEntitlement(r.Context(), tid, billing.EntitlementFuelAnalytics),
		HasOnboardingImports: h.hasEntitlement(r.Context(), tid, billing.EntitlementOnboarding),
		HasDispatchImports:   h.hasEntitlement(r.Context(), tid, billing.EntitlementDispatchOps),
	}
	if h.deps.Catalog != nil {
		if keys, err := h.deps.Catalog.ListApiKeys(r.Context(), tid); err == nil {
			out.ApiKeyCount = len(keys)
		}
		if hooks, err := h.deps.Catalog.ListWebhooks(r.Context(), tid); err == nil {
			out.WebhookCount = len(hooks)
		}
	}
	if h.deps.Webhooks != nil {
		since := time.Now().UTC().Add(-7 * 24 * time.Hour)
		if n, err := h.deps.Webhooks.CountRecentFailed(r.Context(), tid, since); err == nil {
			out.FailedDeliveryCount = n
		}
		failed, err := h.deps.Webhooks.ListRecentFailed(r.Context(), tid, 10)
		if err == nil && len(failed) > 0 {
			names := webhookNameMap(r.Context(), h, tid)
			out.RecentFailed = make([]integrations.FailedDelivery, 0, len(failed))
			for _, d := range failed {
				out.RecentFailed = append(out.RecentFailed, integrations.FailedDelivery{
					ID:          d.ID,
					WebhookID:   d.WebhookID,
					WebhookName: names[d.WebhookID],
					Event:       d.Event,
					HTTPStatus:  d.HTTPStatus,
					Attempts:    d.Attempts,
					LastError:   d.LastError,
					AttemptedAt: d.AttemptedAt,
				})
			}
		}
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func webhookNameMap(ctx context.Context, h *Handler, tid string) map[string]string {
	out := map[string]string{}
	if h.deps.Catalog == nil {
		return out
	}
	hooks, err := h.deps.Catalog.ListWebhooks(ctx, tid)
	if err != nil {
		return out
	}
	for _, w := range hooks {
		out[w.ID] = w.Name
	}
	return out
}

func (h *Handler) integrationApiKeyTemplates(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementAPIKeys) {
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"templates": integrations.BuildApiKeyTemplates(),
	})
}

func (h *Handler) integrationPartnerGuide(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementAPIKeys) {
		return
	}
	httpx.WriteJSON(w, http.StatusOK, integrations.BuildPartnerGuide())
}

func (h *Handler) integrationImportJobs(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementAPIKeys) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	limit := 50
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			limit = n
		}
	}
	var jobs []integrations.ImportJob
	if h.hasEntitlement(r.Context(), tid, billing.EntitlementFuelAnalytics) && h.deps.FuelAnalytics != nil {
		imports, err := h.deps.FuelAnalytics.ListImports(r.Context(), tid, limit)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		for _, imp := range imports {
			status := imp.Status
			if imp.DryRun {
				status = "dry_run"
			}
			jobs = append(jobs, integrations.ImportJob{
				ID:          imp.ID,
				Kind:        integrations.ImportKindFuelCard,
				Status:      status,
				Label:       imp.FileKey,
				Actor:       imp.CreatedBy,
				RowCount:    imp.Stats.Rows,
				ErrorCount:  len(imp.Errors),
				Entitlement: billing.EntitlementFuelAnalytics,
				DetailPath:  "/fuel/imports/" + imp.ID,
				CreatedAt:   imp.CreatedAt.UTC().Format(time.RFC3339),
			})
		}
	}
	if h.deps.Catalog != nil {
		if h.hasEntitlement(r.Context(), tid, billing.EntitlementOnboarding) ||
			h.hasEntitlement(r.Context(), tid, billing.EntitlementDispatchOps) {
			auditRows, err := h.deps.Catalog.ListImportAudit(r.Context(), tid, limit)
			if err != nil {
				httpx.WriteError(w, err)
				return
			}
			for _, a := range auditRows {
				job := auditToImportJob(a, h, r, tid)
				if job == nil {
					continue
				}
				jobs = append(jobs, *job)
			}
		}
	}
	sort.Slice(jobs, func(i, j int) bool {
		return jobs[i].CreatedAt > jobs[j].CreatedAt
	})
	if len(jobs) > limit {
		jobs = jobs[:limit]
	}
	if jobs == nil {
		jobs = []integrations.ImportJob{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": jobs})
}

func auditToImportJob(a catalog.AuditEntry, h *Handler, r *http.Request, tid string) *integrations.ImportJob {
	switch {
	case a.Action == "job.import":
		if !h.hasEntitlement(r.Context(), tid, billing.EntitlementDispatchOps) {
			return nil
		}
		return &integrations.ImportJob{
			ID:          a.ID,
			Kind:        integrations.ImportKindDispatch,
			Status:      "completed",
			Label:       "Dispatch jobs CSV",
			Actor:       a.Actor,
			Entitlement: billing.EntitlementDispatchOps,
			DetailPath:  "/dispatch/jobs/import",
			CreatedAt:   a.Time,
		}
	case strings.HasPrefix(a.Action, "onboarding.import."):
		if !h.hasEntitlement(r.Context(), tid, billing.EntitlementOnboarding) {
			return nil
		}
		entity := strings.TrimPrefix(a.Action, "onboarding.import.")
		return &integrations.ImportJob{
			ID:          a.ID,
			Kind:        integrations.ImportKindOnboarding,
			Entity:      entity,
			Status:      "completed",
			Label:       entity + " CSV",
			Actor:       a.Actor,
			Entitlement: billing.EntitlementOnboarding,
			DetailPath:  "/onboarding/import/" + entity,
			CreatedAt:   a.Time,
		}
	default:
		return nil
	}
}

func (h *Handler) retryWebhookDelivery(w http.ResponseWriter, r *http.Request) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.Catalog == nil {
		httpx.WriteError(w, apperr.NotFound("webhook"))
		return
	}
	webhookID := r.PathValue("id")
	if _, err := h.deps.Catalog.GetWebhook(r.Context(), tid, webhookID); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.Webhooks == nil {
		httpx.WriteError(w, apperr.Unavailable("webhooks unavailable"))
		return
	}
	deliveryID := r.PathValue("deliveryId")
	out, err := h.deps.Webhooks.RetryDelivery(r.Context(), tid, webhookID, deliveryID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "webhook.delivery.retry", deliveryID)
	httpx.WriteJSON(w, http.StatusOK, out)
}
