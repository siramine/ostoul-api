package v1

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/ostoul/ostoul-api/internal/billing"
	"github.com/ostoul/ostoul-api/internal/hardwarelifecycle"
	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

func (h *Handler) hardwareLifecycleSvc(w http.ResponseWriter) hardwarelifecycle.Service {
	if h.deps.HardwareLifecycle == nil {
		httpx.WriteError(w, apperr.Unavailable("hardware lifecycle unavailable"))
		return nil
	}
	return h.deps.HardwareLifecycle
}

func (h *Handler) lifecycleSummaryOpts(r *http.Request) hardwarelifecycle.SummaryOpts {
	tid, _ := tenant(r)
	days := 7
	if v := strings.TrimSpace(r.URL.Query().Get("days")); v == "30" {
		days = 30
	}
	return hardwarelifecycle.SummaryOpts{
		Days:            days,
		IncludeInstalls: h.hasEntitlement(r.Context(), tid, billing.EntitlementInstallWorkflow),
		IncludeWarranty: h.hasEntitlement(r.Context(), tid, billing.EntitlementWarranty),
	}
}

func (h *Handler) getHardwareLifecycleSummary(w http.ResponseWriter, r *http.Request) {
	if !h.requireHardwareStock(w, r) {
		return
	}
	svc := h.hardwareLifecycleSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := svc.Summary(r.Context(), tid, h.lifecycleSummaryOpts(r))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) getHardwareLifecycleDevice(w http.ResponseWriter, r *http.Request) {
	if !h.requireHardwareStock(w, r) {
		return
	}
	svc := h.hardwareLifecycleSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	deviceID := r.PathValue("id")
	includeOTA := h.hasEntitlement(r.Context(), tid, billing.EntitlementOTA)
	out, err := svc.DeviceLifecycle(r.Context(), tid, deviceID, includeOTA)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) listHardwareLifecycleSIMAlerts(w http.ResponseWriter, r *http.Request) {
	if !h.requireHardwareStock(w, r) {
		return
	}
	svc := h.hardwareLifecycleSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	agingDays := hardwarelifecycle.DefaultSIMAgingDays
	if v := strings.TrimSpace(r.URL.Query().Get("agingDays")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			agingDays = n
		}
	}
	items, err := svc.SIMAlerts(r.Context(), tid, strings.TrimSpace(r.URL.Query().Get("kind")), agingDays)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) listHardwareLifecycleAccessories(w http.ResponseWriter, r *http.Request) {
	if !h.requireHardwareStock(w, r) {
		return
	}
	svc := h.hardwareLifecycleSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	items, err := svc.ListAccessories(r.Context(), tid,
		strings.TrimSpace(r.URL.Query().Get("deviceId")),
		strings.TrimSpace(r.URL.Query().Get("vehicleId")),
	)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createHardwareLifecycleAccessory(w http.ResponseWriter, r *http.Request) {
	if !h.requireHardwareStock(w, r) {
		return
	}
	svc := h.hardwareLifecycleSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var in hardwarelifecycle.CreateAccessoryInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := svc.CreateAccessory(r.Context(), tid, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "hardware.accessory.create", out.ID)
	httpx.WriteJSON(w, http.StatusCreated, out)
}

func (h *Handler) patchHardwareLifecycleAccessory(w http.ResponseWriter, r *http.Request) {
	if !h.requireHardwareStock(w, r) {
		return
	}
	svc := h.hardwareLifecycleSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var in hardwarelifecycle.PatchAccessoryInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := svc.PatchAccessory(r.Context(), tid, r.PathValue("id"), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "hardware.accessory.update", out.ID)
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) deleteHardwareLifecycleAccessory(w http.ResponseWriter, r *http.Request) {
	if !h.requireHardwareStock(w, r) {
		return
	}
	svc := h.hardwareLifecycleSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	id := r.PathValue("id")
	if err := svc.DeleteAccessory(r.Context(), tid, id); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "hardware.accessory.delete", id)
	w.WriteHeader(http.StatusNoContent)
}
