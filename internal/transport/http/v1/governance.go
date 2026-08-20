package v1

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/billing"
	"github.com/ostoul/ostoul-api/internal/governance"
	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

func (h *Handler) requireGovernance(w http.ResponseWriter, r *http.Request) bool {
	return h.requireEntitlement(w, r, billing.EntitlementCustomRoles)
}

func (h *Handler) governanceSvc(w http.ResponseWriter) governance.Service {
	if h.deps.Governance == nil {
		httpx.WriteError(w, apperr.Unavailable("governance unavailable"))
		return nil
	}
	return h.deps.Governance
}

func (h *Handler) listBreakGlass(w http.ResponseWriter, r *http.Request) {
	if !h.requireGovernance(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.governanceSvc(w)
	if svc == nil {
		return
	}
	f := governance.ListFilter{Status: strings.TrimSpace(r.URL.Query().Get("status"))}
	if v := strings.TrimSpace(r.URL.Query().Get("limit")); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			f.Limit = n
		}
	}
	items, err := svc.ListGrants(r.Context(), tid, f)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createBreakGlass(w http.ResponseWriter, r *http.Request) {
	if !h.requireGovernance(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.governanceSvc(w)
	if svc == nil {
		return
	}
	var in governance.CreateGrantInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	actor := ""
	if p, ok := auth.FromContext(r.Context()); ok {
		actor = p.UserID
	}
	item, err := svc.CreateGrant(r.Context(), tid, actor, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "governance.break_glass.create", item.ID)
	httpx.WriteJSON(w, http.StatusCreated, item)
}

func (h *Handler) getBreakGlass(w http.ResponseWriter, r *http.Request) {
	if !h.requireGovernance(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.governanceSvc(w)
	if svc == nil {
		return
	}
	item, err := svc.GetGrant(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) revokeBreakGlass(w http.ResponseWriter, r *http.Request) {
	if !h.requireGovernance(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.governanceSvc(w)
	if svc == nil {
		return
	}
	actor := ""
	if p, ok := auth.FromContext(r.Context()); ok {
		actor = p.UserID
	}
	item, err := svc.RevokeGrant(r.Context(), tid, r.PathValue("id"), actor)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "governance.break_glass.revoke", item.ID)
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) governanceTrustSummary(w http.ResponseWriter, r *http.Request) {
	if !h.requireGovernance(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.governanceSvc(w)
	if svc == nil {
		return
	}
	out, err := svc.TrustSummary(r.Context(), tid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}
