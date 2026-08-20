package v1

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/billing"
	"github.com/ostoul/ostoul-api/internal/immobilize"
	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/internal/roles"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

func (h *Handler) requireImmobilize(w http.ResponseWriter, r *http.Request) bool {
	return h.requireEntitlement(w, r, billing.EntitlementImmobilize)
}

func (h *Handler) immobilizeSvc(w http.ResponseWriter) immobilize.Service {
	if h.deps.Immobilize == nil {
		httpx.WriteError(w, apperr.Unavailable("immobilize unavailable"))
		return nil
	}
	return h.deps.Immobilize
}

func (h *Handler) listImmobilizeRequests(w http.ResponseWriter, r *http.Request) {
	if !h.requireImmobilize(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.immobilizeSvc(w)
	if svc == nil {
		return
	}
	f := immobilize.ListFilter{
		VehicleID:   strings.TrimSpace(r.URL.Query().Get("vehicleId")),
		AgreementID: strings.TrimSpace(r.URL.Query().Get("agreementId")),
		Status:      strings.TrimSpace(r.URL.Query().Get("status")),
	}
	if v := strings.TrimSpace(r.URL.Query().Get("limit")); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			f.Limit = n
		}
	}
	items, err := svc.ListRequests(r.Context(), tid, f)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createImmobilizeRequest(w http.ResponseWriter, r *http.Request) {
	if !h.requireImmobilize(w, r) {
		return
	}
	if !h.requireCapability(w, r, roles.PermImmobilizeRequest) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.immobilizeSvc(w)
	if svc == nil {
		return
	}
	var in immobilize.CreateRequestInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	actor := ""
	if p, ok := auth.FromContext(r.Context()); ok {
		actor = p.UserID
	}
	item, err := svc.CreateRequest(r.Context(), tid, actor, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "immobilize.request.create", item.ID)
	httpx.WriteJSON(w, http.StatusCreated, item)
}

func (h *Handler) getImmobilizeRequest(w http.ResponseWriter, r *http.Request) {
	if !h.requireImmobilize(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.immobilizeSvc(w)
	if svc == nil {
		return
	}
	item, err := svc.GetRequest(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) approveImmobilizeRequest(w http.ResponseWriter, r *http.Request) {
	if !h.requireImmobilize(w, r) {
		return
	}
	if !h.requireCapability(w, r, roles.PermImmobilizeApprove) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.immobilizeSvc(w)
	if svc == nil {
		return
	}
	actor := ""
	if p, ok := auth.FromContext(r.Context()); ok {
		actor = p.UserID
	}
	item, err := svc.Approve(r.Context(), tid, r.PathValue("id"), actor)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "immobilize.request.approve", item.ID)
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) rejectImmobilizeRequest(w http.ResponseWriter, r *http.Request) {
	if !h.requireImmobilize(w, r) {
		return
	}
	if !h.requireCapability(w, r, roles.PermImmobilizeApprove) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.immobilizeSvc(w)
	if svc == nil {
		return
	}
	var in immobilize.RejectInput
	_ = httpx.DecodeJSON(r, &in) // body optional
	actor := ""
	if p, ok := auth.FromContext(r.Context()); ok {
		actor = p.UserID
	}
	item, err := svc.Reject(r.Context(), tid, r.PathValue("id"), actor, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "immobilize.request.reject", item.ID)
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) restoreImmobilizeRequest(w http.ResponseWriter, r *http.Request) {
	if !h.requireImmobilize(w, r) {
		return
	}
	if !h.requireCapability(w, r, roles.PermImmobilizeRestore) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.immobilizeSvc(w)
	if svc == nil {
		return
	}
	actor := ""
	if p, ok := auth.FromContext(r.Context()); ok {
		actor = p.UserID
	}
	item, err := svc.Restore(r.Context(), tid, r.PathValue("id"), actor)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "immobilize.request.restore", item.ID)
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) getImmobilizePolicy(w http.ResponseWriter, r *http.Request) {
	if !h.requireImmobilize(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.immobilizeSvc(w)
	if svc == nil {
		return
	}
	item, err := svc.GetPolicy(r.Context(), tid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) patchImmobilizePolicy(w http.ResponseWriter, r *http.Request) {
	if !h.requireImmobilize(w, r) {
		return
	}
	if !h.requireCapability(w, r, roles.PermImmobilizePolicy) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.immobilizeSvc(w)
	if svc == nil {
		return
	}
	var raw map[string]any
	if err := httpx.DecodeJSON(r, &raw); err != nil {
		httpx.WriteError(w, err)
		return
	}
	var twoPerson, school *bool
	if v, ok := raw["twoPersonRequired"].(bool); ok {
		twoPerson = &v
	}
	if v, ok := raw["schoolAllowed"].(bool); ok {
		school = &v
	}
	item, err := svc.PatchPolicy(r.Context(), tid, twoPerson, school)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "immobilize.policy.patch", tid)
	httpx.WriteJSON(w, http.StatusOK, item)
}
