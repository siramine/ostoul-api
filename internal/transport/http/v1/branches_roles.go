package v1

import (
	"net/http"
	"strings"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/billing"
	"github.com/ostoul/ostoul-api/internal/branches"
	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/internal/roles"
	"github.com/ostoul/ostoul-api/internal/vehicles"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

func (h *Handler) requireBranches(w http.ResponseWriter, r *http.Request) bool {
	return h.requireEntitlement(w, r, billing.EntitlementBranches)
}

func (h *Handler) branchesSvc(w http.ResponseWriter) branches.Service {
	if h.deps.Branches == nil {
		httpx.WriteError(w, apperr.Unavailable("branches unavailable"))
		return nil
	}
	return h.deps.Branches
}

// branchListScope returns (branchIDs ptr, queryBranchID, applyScope).
// Admin / API-key admin: no membership scope; optional ?branchId= filter only.
// Other users when entitlement active: membership scope (empty = unassigned only).
func (h *Handler) branchListScope(r *http.Request) (branchIDs *[]string, queryBranchID string, apply bool) {
	queryBranchID = strings.TrimSpace(r.URL.Query().Get("branchId"))
	if h.deps.Branches == nil {
		return nil, queryBranchID, false
	}
	tid, err := tenant(r)
	if err != nil {
		return nil, queryBranchID, false
	}
	// Entitlement off → no scoping (backward compatible).
	if h.deps.Billing != nil {
		if err := h.deps.Billing.Require(r.Context(), tid, billing.EntitlementBranches); err != nil {
			return nil, queryBranchID, false
		}
	}
	p, ok := auth.FromContext(r.Context())
	if !ok {
		return nil, queryBranchID, false
	}
	if auth.HasPermission(p.Roles, auth.PermAdmin) {
		return nil, queryBranchID, queryBranchID != ""
	}
	ids, err := h.deps.Branches.MemberBranchIDs(r.Context(), tid, p.UserID)
	if err != nil {
		ids = []string{}
	}
	return &ids, queryBranchID, true
}

func (h *Handler) vehicleListFilter(r *http.Request) vehicles.ListFilter {
	ids, q, apply := h.branchListScope(r)
	f := vehicles.ListFilter{}
	if queryTruthy(r.URL.Query().Get("includeDeleted")) {
		if p, ok := auth.FromContext(r.Context()); ok && auth.HasPermission(p.Roles, auth.PermAdmin) {
			// Entitlement checked in listVehicles when includeDeleted is requested.
			f.IncludeDeleted = true
		}
	}
	if !apply {
		if q != "" {
			f.BranchID = q
		}
		return f
	}
	if q != "" && auth.HasPermission(principalRoles(r), auth.PermAdmin) {
		f.BranchID = q
		return f
	}
	if q != "" {
		// Non-admin may only filter within their memberships.
		f.BranchID = q
		return f
	}
	f.BranchIDs = ids
	return f
}

func principalRoles(r *http.Request) []string {
	if p, ok := auth.FromContext(r.Context()); ok {
		return p.Roles
	}
	return nil
}

func (h *Handler) listBranches(w http.ResponseWriter, r *http.Request) {
	if !h.requireBranches(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.branchesSvc(w)
	if svc == nil {
		return
	}
	items, err := svc.List(r.Context(), tid, branches.ListFilter{})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createBranch(w http.ResponseWriter, r *http.Request) {
	if !h.requireBranches(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.branchesSvc(w)
	if svc == nil {
		return
	}
	var in branches.CreateInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	item, err := svc.Create(r.Context(), tid, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "branch.create", item.ID)
	httpx.WriteJSON(w, http.StatusCreated, item)
}

func (h *Handler) getBranch(w http.ResponseWriter, r *http.Request) {
	if !h.requireBranches(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.branchesSvc(w)
	if svc == nil {
		return
	}
	item, err := svc.Get(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) patchBranch(w http.ResponseWriter, r *http.Request) {
	if !h.requireBranches(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.branchesSvc(w)
	if svc == nil {
		return
	}
	var in branches.PatchInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	item, err := svc.Patch(r.Context(), tid, r.PathValue("id"), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "branch.patch", item.ID)
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) deleteBranch(w http.ResponseWriter, r *http.Request) {
	if !h.requireBranches(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.branchesSvc(w)
	if svc == nil {
		return
	}
	id := r.PathValue("id")
	if err := svc.Delete(r.Context(), tid, id); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "branch.delete", id)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) listBranchMembers(w http.ResponseWriter, r *http.Request) {
	if !h.requireBranches(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.branchesSvc(w)
	if svc == nil {
		return
	}
	items, err := svc.ListMembers(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) setBranchMembers(w http.ResponseWriter, r *http.Request) {
	if !h.requireBranches(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.branchesSvc(w)
	if svc == nil {
		return
	}
	var in branches.SetMembersInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	items, err := svc.SetMembers(r.Context(), tid, r.PathValue("id"), in.UserIDs)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "branch.members.set", r.PathValue("id"))
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) listMyBranches(w http.ResponseWriter, r *http.Request) {
	if !h.requireBranches(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.branchesSvc(w)
	if svc == nil {
		return
	}
	p, _ := auth.FromContext(r.Context())
	ids, err := svc.MemberBranchIDs(r.Context(), tid, p.UserID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"branchIds": ids})
}

// --- Custom roles (O5) ---

func (h *Handler) requireCustomRoles(w http.ResponseWriter, r *http.Request) bool {
	return h.requireEntitlement(w, r, billing.EntitlementCustomRoles)
}

func (h *Handler) rolesSvc(w http.ResponseWriter) roles.Service {
	if h.deps.Roles == nil {
		httpx.WriteError(w, apperr.Unavailable("roles unavailable"))
		return nil
	}
	return h.deps.Roles
}

func (h *Handler) listPermissions(w http.ResponseWriter, r *http.Request) {
	if !h.requireCustomRoles(w, r) {
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": roles.Catalog()})
}

func (h *Handler) listRoles(w http.ResponseWriter, r *http.Request) {
	if !h.requireCustomRoles(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.rolesSvc(w)
	if svc == nil {
		return
	}
	items, err := svc.List(r.Context(), tid, roles.ListFilter{})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createRole(w http.ResponseWriter, r *http.Request) {
	if !h.requireCustomRoles(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.rolesSvc(w)
	if svc == nil {
		return
	}
	var in roles.CreateInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	item, err := svc.Create(r.Context(), tid, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "role.create", item.ID)
	httpx.WriteJSON(w, http.StatusCreated, item)
}

func (h *Handler) getRole(w http.ResponseWriter, r *http.Request) {
	if !h.requireCustomRoles(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.rolesSvc(w)
	if svc == nil {
		return
	}
	item, err := svc.Get(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) patchRole(w http.ResponseWriter, r *http.Request) {
	if !h.requireCustomRoles(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.rolesSvc(w)
	if svc == nil {
		return
	}
	var in roles.PatchInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	item, err := svc.Patch(r.Context(), tid, r.PathValue("id"), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "role.patch", item.ID)
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) deleteRole(w http.ResponseWriter, r *http.Request) {
	if !h.requireCustomRoles(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.rolesSvc(w)
	if svc == nil {
		return
	}
	id := r.PathValue("id")
	if err := svc.Delete(r.Context(), tid, id); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "role.delete", id)
	w.WriteHeader(http.StatusNoContent)
}

// requireCapability enforces fine-grained permission for custom roles on write surfaces.
// Built-in roles that already pass withWrite continue; custom roles need the key.
func (h *Handler) requireCapability(w http.ResponseWriter, r *http.Request, key string) bool {
	if h.principalHasCapability(r, key) {
		return true
	}
	if _, ok := auth.FromContext(r.Context()); !ok {
		httpx.WriteError(w, apperr.Unauthorized(""))
		return false
	}
	httpx.WriteError(w, apperr.Forbidden(""))
	return false
}

// principalHasCapability is requireCapability without writing the response.
func (h *Handler) principalHasCapability(r *http.Request, key string) bool {
	p, ok := auth.FromContext(r.Context())
	if !ok {
		return false
	}
	for _, role := range p.Roles {
		nr := auth.NormalizeRole(role)
		switch nr {
		case auth.RoleAdmin, auth.RoleAPIKeyAdmin:
			return true
		case auth.RoleDispatcher, auth.RoleManager, auth.RoleAPIKeyWrite:
			if roles.AdminOnlyCapability(key) {
				return false
			}
			return true
		case auth.RoleViewer, auth.RoleDriver, auth.RoleAPIKeyRead:
			return false
		}
		if h.deps.Roles == nil {
			return false
		}
		tid, err := tenant(r)
		if err != nil {
			return false
		}
		perms, err := h.deps.Roles.ResolvePermissions(r.Context(), tid, role)
		if err != nil || !roles.Has(perms, key) {
			return false
		}
		return true
	}
	return false
}

// expandCustomRoleForRBAC maps a custom role's permissions onto synthetic built-in roles
// so existing withWrite/withAdmin middleware keeps working.
func expandCustomRoleForRBAC(perms []string) []string {
	if roles.Has(perms, roles.PermUsersAdmin) || roles.Has(perms, roles.PermRolesAdmin) {
		return []string{auth.RoleAdmin}
	}
	for _, p := range perms {
		if roles.WriteEquivalentCapability(p) {
			return []string{auth.RoleDispatcher}
		}
	}
	for _, p := range perms {
		if strings.HasSuffix(p, ".read") || p == roles.PermExportsDownload {
			return []string{auth.RoleViewer}
		}
	}
	return []string{auth.RoleViewer}
}

// requireExportDownload allows built-in Viewer+ and custom roles with exports.download.
func (h *Handler) requireExportDownload(w http.ResponseWriter, r *http.Request) bool {
	p, ok := auth.FromContext(r.Context())
	if !ok {
		httpx.WriteError(w, apperr.Unauthorized(""))
		return false
	}
	for _, role := range p.Roles {
		nr := auth.NormalizeRole(role)
		switch nr {
		case auth.RoleAdmin, auth.RoleDispatcher, auth.RoleManager, auth.RoleViewer,
			auth.RoleAPIKeyAdmin, auth.RoleAPIKeyWrite, auth.RoleAPIKeyRead:
			return true
		case auth.RoleDriver:
			httpx.WriteError(w, apperr.Forbidden(""))
			return false
		}
		if h.deps.Roles == nil {
			httpx.WriteError(w, apperr.Forbidden(""))
			return false
		}
		tid, err := tenant(r)
		if err != nil {
			httpx.WriteError(w, err)
			return false
		}
		perms, err := h.deps.Roles.ResolvePermissions(r.Context(), tid, role)
		if err != nil || !roles.Has(perms, roles.PermExportsDownload) {
			httpx.WriteError(w, apperr.Forbidden(""))
			return false
		}
		return true
	}
	httpx.WriteError(w, apperr.Forbidden(""))
	return false
}
