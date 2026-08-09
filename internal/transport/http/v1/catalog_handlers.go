package v1

import (
	"net/http"

	"github.com/ostoul/ostoul-api/internal/billing"
	"github.com/ostoul/ostoul-api/internal/catalog"
	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/internal/webhooks"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

func (h *Handler) writeCatalogList(w http.ResponseWriter, r *http.Request, run func(tenantID string) (any, error)) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.Catalog == nil {
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": []any{}})
		return
	}
	items, err := run(tid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if items == nil {
		items = []any{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) listDrivers(w http.ResponseWriter, r *http.Request) {
	h.writeCatalogList(w, r, func(tid string) (any, error) {
		ids, q, apply := h.branchListScope(r)
		if apply {
			if q != "" {
				return h.deps.Catalog.ListDriversFiltered(r.Context(), tid, nil, q)
			}
			return h.deps.Catalog.ListDriversFiltered(r.Context(), tid, ids, "")
		}
		if q != "" {
			return h.deps.Catalog.ListDriversFiltered(r.Context(), tid, nil, q)
		}
		return h.deps.Catalog.ListDrivers(r.Context(), tid)
	})
}
func (h *Handler) listAssets(w http.ResponseWriter, r *http.Request) {
	h.writeCatalogList(w, r, func(tid string) (any, error) {
		return h.deps.Catalog.ListAssets(r.Context(), tid)
	})
}
func (h *Handler) listVehicleClasses(w http.ResponseWriter, r *http.Request) {
	h.writeCatalogList(w, r, func(tid string) (any, error) {
		return h.deps.Catalog.ListVehicleClasses(r.Context(), tid)
	})
}
func (h *Handler) listVehicleGroups(w http.ResponseWriter, r *http.Request) {
	h.writeCatalogList(w, r, func(tid string) (any, error) {
		return h.deps.Catalog.ListVehicleGroups(r.Context(), tid)
	})
}
func (h *Handler) listCoPairs(w http.ResponseWriter, r *http.Request) {
	h.writeCatalogList(w, r, func(tid string) (any, error) {
		return h.deps.Catalog.ListCoPairs(r.Context(), tid)
	})
}
func (h *Handler) listWorkOrders(w http.ResponseWriter, r *http.Request) {
	h.writeCatalogList(w, r, func(tid string) (any, error) {
		return h.deps.Catalog.ListWorkOrders(r.Context(), tid)
	})
}
func (h *Handler) listSites(w http.ResponseWriter, r *http.Request) {
	h.writeCatalogList(w, r, func(tid string) (any, error) {
		ids, q, apply := h.branchListScope(r)
		if apply {
			if q != "" {
				return h.deps.Catalog.ListSitesFiltered(r.Context(), tid, nil, q)
			}
			return h.deps.Catalog.ListSitesFiltered(r.Context(), tid, ids, "")
		}
		if q != "" {
			return h.deps.Catalog.ListSitesFiltered(r.Context(), tid, nil, q)
		}
		return h.deps.Catalog.ListSites(r.Context(), tid)
	})
}
func (h *Handler) listComplianceDocs(w http.ResponseWriter, r *http.Request) {
	h.writeCatalogList(w, r, func(tid string) (any, error) {
		return h.deps.Catalog.ListComplianceDocs(r.Context(), tid)
	})
}
func (h *Handler) listIftaCrossings(w http.ResponseWriter, r *http.Request) {
	h.writeCatalogList(w, r, func(tid string) (any, error) {
		return h.deps.Catalog.ListIftaCrossings(r.Context(), tid)
	})
}
func (h *Handler) listWebhooks(w http.ResponseWriter, r *http.Request) {
	h.writeCatalogList(w, r, func(tid string) (any, error) {
		return h.deps.Catalog.ListWebhooks(r.Context(), tid)
	})
}

func (h *Handler) listWebhookDeliveries(w http.ResponseWriter, r *http.Request) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.Catalog == nil {
		httpx.WriteError(w, apperr.NotFound("webhook"))
		return
	}
	if _, err := h.deps.Catalog.GetWebhook(r.Context(), tid, r.PathValue("id")); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.Webhooks == nil {
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": []any{}})
		return
	}
	items, err := h.deps.Webhooks.ListByWebhook(r.Context(), tid, r.PathValue("id"), 100)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if items == nil {
		items = []webhooks.Delivery{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}
func (h *Handler) listDeviceModels(w http.ResponseWriter, r *http.Request) {
	h.writeCatalogList(w, r, func(tid string) (any, error) {
		return h.deps.Catalog.ListDeviceModels(r.Context(), tid)
	})
}
func (h *Handler) listFirmware(w http.ResponseWriter, r *http.Request) {
	h.writeCatalogList(w, r, func(tid string) (any, error) {
		return h.deps.Catalog.ListFirmware(r.Context(), tid)
	})
}
func (h *Handler) listOtaCampaigns(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementOTA) {
		return
	}
	h.writeCatalogList(w, r, func(tid string) (any, error) {
		return h.deps.Catalog.ListOtaCampaigns(r.Context(), tid)
	})
}

func (h *Handler) listOtaCampaignDevices(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementOTA) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.Catalog == nil {
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": []any{}})
		return
	}
	items, err := h.deps.Catalog.ListOtaCampaignDevices(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if items == nil {
		items = []catalog.OtaDeviceStatus{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}
func (h *Handler) listOrgUsers(w http.ResponseWriter, r *http.Request) {
	h.writeCatalogList(w, r, func(tid string) (any, error) {
		return h.deps.Catalog.ListOrgUsers(r.Context(), tid)
	})
}
func (h *Handler) listApiKeys(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementAPIKeys) {
		return
	}
	h.writeCatalogList(w, r, func(tid string) (any, error) {
		return h.deps.Catalog.ListApiKeys(r.Context(), tid)
	})
}
func (h *Handler) listAudit(w http.ResponseWriter, r *http.Request) {
	h.writeCatalogList(w, r, func(tid string) (any, error) {
		return h.deps.Catalog.ListAudit(r.Context(), tid)
	})
}
func (h *Handler) listFeatureFlags(w http.ResponseWriter, r *http.Request) {
	h.writeCatalogList(w, r, func(tid string) (any, error) {
		return h.deps.Catalog.ListFeatureFlags(r.Context(), tid)
	})
}
func (h *Handler) listGdprRequests(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementGDPR) {
		return
	}
	h.writeCatalogList(w, r, func(tid string) (any, error) {
		return h.deps.Catalog.ListGdprRequests(r.Context(), tid)
	})
}
func (h *Handler) listSsoConnections(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementSSO) {
		return
	}
	h.writeCatalogList(w, r, func(tid string) (any, error) {
		return h.deps.Catalog.ListSsoConnections(r.Context(), tid)
	})
}
