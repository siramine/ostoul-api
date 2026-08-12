package v1

import (
	"errors"
	"net/http"
	"strings"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/billing"
	"github.com/ostoul/ostoul-api/internal/inventory"
	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

func (h *Handler) requireHardwareStock(w http.ResponseWriter, r *http.Request) bool {
	return h.requireEntitlement(w, r, billing.EntitlementHardwareStock)
}

func (h *Handler) inventorySvc(w http.ResponseWriter) inventory.Service {
	if h.deps.Inventory == nil {
		httpx.WriteError(w, apperr.Unavailable("hardware stock unavailable"))
		return nil
	}
	return h.deps.Inventory
}

func (h *Handler) listHardwareStockItems(w http.ResponseWriter, r *http.Request) {
	if !h.requireHardwareStock(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.inventorySvc(w)
	if svc == nil {
		return
	}
	items, err := svc.ListItems(r.Context(), tid, inventory.ItemListFilter{
		Status: strings.TrimSpace(r.URL.Query().Get("status")),
		SiteID: strings.TrimSpace(r.URL.Query().Get("siteId")),
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createHardwareStockItem(w http.ResponseWriter, r *http.Request) {
	if !h.requireHardwareStock(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.inventorySvc(w)
	if svc == nil {
		return
	}
	var in inventory.CreateItemInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	// Receiving stock without deviceId may provision a telematics device — enforce quota first.
	if strings.TrimSpace(in.DeviceID) == "" && strings.TrimSpace(in.IMEI) != "" && h.deps.Devices != nil {
		_, err := h.deps.Devices.GetByIMEI(r.Context(), tid, strings.TrimSpace(in.IMEI))
		if err != nil {
			var ae *apperr.Error
			if !errors.As(err, &ae) || ae.Code != apperr.CodeNotFound {
				httpx.WriteError(w, err)
				return
			}
			if !h.ensureQuota(w, r, tid, billing.QuotaDevices) {
				return
			}
		}
	}
	it, err := svc.CreateItem(r.Context(), tid, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "hardware_stock.item.create", it.ID)
	httpx.WriteJSON(w, http.StatusCreated, it)
}

func (h *Handler) getHardwareStockItem(w http.ResponseWriter, r *http.Request) {
	if !h.requireHardwareStock(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.inventorySvc(w)
	if svc == nil {
		return
	}
	it, err := svc.GetItem(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, it)
}

func (h *Handler) patchHardwareStockItem(w http.ResponseWriter, r *http.Request) {
	if !h.requireHardwareStock(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.inventorySvc(w)
	if svc == nil {
		return
	}
	var in inventory.PatchItemInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	it, err := svc.PatchItem(r.Context(), tid, r.PathValue("id"), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "hardware_stock.item.patch", it.ID)
	httpx.WriteJSON(w, http.StatusOK, it)
}

func (h *Handler) reserveHardwareStockItem(w http.ResponseWriter, r *http.Request) {
	h.transitionHardwareStockItem(w, r, "reserve")
}
func (h *Handler) assignHardwareStockItem(w http.ResponseWriter, r *http.Request) {
	h.transitionHardwareStockItem(w, r, "assign")
}
func (h *Handler) returnHardwareStockItem(w http.ResponseWriter, r *http.Request) {
	h.transitionHardwareStockItem(w, r, "return")
}
func (h *Handler) retireHardwareStockItem(w http.ResponseWriter, r *http.Request) {
	h.transitionHardwareStockItem(w, r, "retire")
}

func (h *Handler) transitionHardwareStockItem(w http.ResponseWriter, r *http.Request, action string) {
	if !h.requireHardwareStock(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.inventorySvc(w)
	if svc == nil {
		return
	}
	id := r.PathValue("id")
	actor := ""
	if p, ok := auth.FromContext(r.Context()); ok {
		actor = p.UserID
	}
	var it inventory.Item
	switch action {
	case "reserve":
		var in inventory.ReserveInput
		_ = httpx.DecodeJSON(r, &in)
		it, err = svc.ReserveItem(r.Context(), tid, id, in)
	case "assign":
		var in inventory.AssignItemInput
		if err := httpx.DecodeJSON(r, &in); err != nil {
			httpx.WriteError(w, err)
			return
		}
		it, err = svc.AssignItem(r.Context(), tid, id, actor, in)
	case "return":
		it, err = svc.ReturnItem(r.Context(), tid, id)
	case "retire":
		it, err = svc.RetireItem(r.Context(), tid, id)
	default:
		httpx.WriteError(w, apperr.Validation("unknown action"))
		return
	}
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "hardware_stock.item."+action, it.ID)
	httpx.WriteJSON(w, http.StatusOK, it)
}

func (h *Handler) listHardwareStockSIMs(w http.ResponseWriter, r *http.Request) {
	if !h.requireHardwareStock(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.inventorySvc(w)
	if svc == nil {
		return
	}
	items, err := svc.ListSIMs(r.Context(), tid, inventory.SIMListFilter{
		Status: strings.TrimSpace(r.URL.Query().Get("status")),
		SiteID: strings.TrimSpace(r.URL.Query().Get("siteId")),
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createHardwareStockSIM(w http.ResponseWriter, r *http.Request) {
	if !h.requireHardwareStock(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.inventorySvc(w)
	if svc == nil {
		return
	}
	var in inventory.CreateSIMInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	sim, err := svc.CreateSIM(r.Context(), tid, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "hardware_stock.sim.create", sim.ID)
	httpx.WriteJSON(w, http.StatusCreated, sim)
}

func (h *Handler) getHardwareStockSIM(w http.ResponseWriter, r *http.Request) {
	if !h.requireHardwareStock(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.inventorySvc(w)
	if svc == nil {
		return
	}
	sim, err := svc.GetSIM(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, sim)
}

func (h *Handler) patchHardwareStockSIM(w http.ResponseWriter, r *http.Request) {
	if !h.requireHardwareStock(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.inventorySvc(w)
	if svc == nil {
		return
	}
	var in inventory.PatchSIMInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	sim, err := svc.PatchSIM(r.Context(), tid, r.PathValue("id"), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "hardware_stock.sim.patch", sim.ID)
	httpx.WriteJSON(w, http.StatusOK, sim)
}

func (h *Handler) reserveHardwareStockSIM(w http.ResponseWriter, r *http.Request) {
	h.transitionHardwareStockSIM(w, r, "reserve")
}
func (h *Handler) assignHardwareStockSIM(w http.ResponseWriter, r *http.Request) {
	h.transitionHardwareStockSIM(w, r, "assign")
}
func (h *Handler) returnHardwareStockSIM(w http.ResponseWriter, r *http.Request) {
	h.transitionHardwareStockSIM(w, r, "return")
}
func (h *Handler) retireHardwareStockSIM(w http.ResponseWriter, r *http.Request) {
	h.transitionHardwareStockSIM(w, r, "retire")
}

func (h *Handler) transitionHardwareStockSIM(w http.ResponseWriter, r *http.Request, action string) {
	if !h.requireHardwareStock(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.inventorySvc(w)
	if svc == nil {
		return
	}
	id := r.PathValue("id")
	var sim inventory.SIM
	switch action {
	case "reserve":
		var in inventory.ReserveInput
		_ = httpx.DecodeJSON(r, &in)
		sim, err = svc.ReserveSIM(r.Context(), tid, id, in)
	case "assign":
		var in inventory.AssignSIMInput
		if err := httpx.DecodeJSON(r, &in); err != nil {
			httpx.WriteError(w, err)
			return
		}
		sim, err = svc.AssignSIM(r.Context(), tid, id, in)
	case "return":
		sim, err = svc.ReturnSIM(r.Context(), tid, id)
	case "retire":
		sim, err = svc.RetireSIM(r.Context(), tid, id)
	default:
		httpx.WriteError(w, apperr.Validation("unknown action"))
		return
	}
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "hardware_stock.sim."+action, sim.ID)
	httpx.WriteJSON(w, http.StatusOK, sim)
}

func (h *Handler) hardwareStockSummary(w http.ResponseWriter, r *http.Request) {
	if !h.requireHardwareStock(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.inventorySvc(w)
	if svc == nil {
		return
	}
	items, err := svc.StockSummary(r.Context(), tid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}
