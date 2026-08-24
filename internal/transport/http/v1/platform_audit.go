package v1

import (
	"net/http"
	"strings"

	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/internal/platformcontrol"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

func (h *Handler) registerPlatformAuditRoutes() {
	h.mux.Handle("GET /api/v1/platform/audit", h.requirePlatform(true, platformcontrol.PermAudit, h.platformListAudit))
	h.mux.Handle("GET /api/v1/platform/audit/{id}", h.requirePlatform(true, platformcontrol.PermAudit, h.platformGetAudit))
}

func (h *Handler) platformListAudit(w http.ResponseWriter, r *http.Request) {
	if h.deps.PlatformAuditLog == nil {
		httpx.WriteError(w, apperr.Internal("platform audit unavailable", nil))
		return
	}
	q := r.URL.Query()
	f := platformcontrol.PlatformAuditListFilter{
		Action:         q.Get("action"),
		OperatorID:     q.Get("operatorId"),
		TargetTenantID: q.Get("targetTenantId"),
		Params:         platformPaging(r),
	}
	from, to := parseRange(r)
	if !from.IsZero() {
		f.From = &from
	}
	if !to.IsZero() {
		f.To = &to
	}
	res, err := h.deps.PlatformAuditLog.List(r.Context(), f)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) platformGetAudit(w http.ResponseWriter, r *http.Request) {
	if h.deps.PlatformAuditLog == nil {
		httpx.WriteError(w, apperr.Internal("platform audit unavailable", nil))
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	entry, err := h.deps.PlatformAuditLog.Get(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, entry)
}
