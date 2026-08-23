package v1

import (
	"net/http"

	"github.com/ostoul/ostoul-api/internal/billing"
	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/internal/portal"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

func (h *Handler) portalSvc(w http.ResponseWriter) portal.Service {
	if h.deps.Portal == nil {
		httpx.WriteError(w, apperr.Unavailable("portal unavailable"))
		return nil
	}
	return h.deps.Portal
}

func (h *Handler) getPortalSettings(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementTrackingLinks) {
		return
	}
	svc := h.portalSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := svc.GetSettings(r.Context(), tid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) patchPortalSettings(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementTrackingLinks) {
		return
	}
	svc := h.portalSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var in portal.PatchInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := svc.PatchSettings(r.Context(), tid, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "portal.settings.update", tid)
	httpx.WriteJSON(w, http.StatusOK, out)
}
