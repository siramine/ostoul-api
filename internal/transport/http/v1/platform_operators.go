package v1

import (
	"net/http"
	"strings"

	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/internal/platformcontrol"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

func (h *Handler) registerPlatformOperatorRoutes() {
	h.mux.Handle("GET /api/v1/platform/operators", h.requirePlatform(true, platformcontrol.PermOperators, h.platformListOperators))
	h.mux.Handle("POST /api/v1/platform/operators", h.requirePlatform(true, platformcontrol.PermOperators, h.platformCreateOperator))
	h.mux.Handle("PATCH /api/v1/platform/operators/{id}", h.requirePlatform(true, platformcontrol.PermOperators, h.platformPatchOperator))
	h.mux.Handle("POST /api/v1/platform/operators/{id}/disable", h.requirePlatform(true, platformcontrol.PermOperators, h.platformDisableOperator))
}

func (h *Handler) platformListOperators(w http.ResponseWriter, r *http.Request) {
	if h.deps.PlatformOperators == nil {
		httpx.WriteError(w, apperr.Internal("platform operators unavailable", nil))
		return
	}
	q := r.URL.Query()
	res, err := h.deps.PlatformOperators.List(r.Context(), platformcontrol.OperatorListFilter{
		Q:      q.Get("q"),
		Status: q.Get("status"),
		Params: platformPaging(r),
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

type platformCreateOperatorBody struct {
	Email    string   `json:"email"`
	Name     string   `json:"name"`
	Password string   `json:"password"`
	Roles    []string `json:"roles"`
	Reason   string   `json:"reason"`
}

func (h *Handler) platformCreateOperator(w http.ResponseWriter, r *http.Request) {
	if err := h.requireMFAStepUp(r); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.PlatformOperators == nil {
		httpx.WriteError(w, apperr.Internal("platform operators unavailable", nil))
		return
	}
	p, ok := platformcontrol.FromContext(r.Context())
	if !ok {
		httpx.WriteError(w, apperr.Unauthorized(""))
		return
	}
	var body platformCreateOperatorBody
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	reason := strings.TrimSpace(body.Reason)
	if reason == "" {
		httpx.WriteError(w, apperr.Validation("reason is required", apperr.FieldIssue{Field: "reason", Issue: "required"}))
		return
	}
	created, err := h.deps.PlatformOperators.Create(r.Context(), platformcontrol.CreateOperatorInput{
		Email: body.Email, Name: body.Name, Password: body.Password, Roles: body.Roles, Reason: reason,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.PlatformAuditor != nil {
		ip, ua := requestMeta(r)
		_, _ = h.deps.PlatformAuditor.Record(r.Context(), platformcontrol.AuditRecordInput{
			OperatorID:     p.OperatorID,
			OperatorEmail:  p.Email,
			Action:         "platform.operator.create",
			TargetResource: "platform_operator:" + created.ID,
			Reason:         reason,
			AfterData: map[string]any{
				"id": created.ID, "email": created.Email, "name": created.Name, "roles": created.Roles, "status": created.Status,
			},
			IP: ip, UserAgent: ua, RequestID: strings.TrimSpace(r.Header.Get("X-Request-Id")),
		})
	}
	httpx.WriteJSON(w, http.StatusCreated, created)
}

type platformPatchOperatorBody struct {
	Name               *string   `json:"name"`
	Roles              *[]string `json:"roles"`
	ForcePasswordReset *bool     `json:"forcePasswordReset"`
}

func (h *Handler) platformPatchOperator(w http.ResponseWriter, r *http.Request) {
	if h.deps.PlatformOperators == nil {
		httpx.WriteError(w, apperr.Internal("platform operators unavailable", nil))
		return
	}
	p, ok := platformcontrol.FromContext(r.Context())
	if !ok {
		httpx.WriteError(w, apperr.Unauthorized(""))
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	before, err := h.deps.PlatformOperators.Get(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var body platformPatchOperatorBody
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if body.Name == nil && body.Roles == nil && body.ForcePasswordReset == nil {
		httpx.WriteError(w, apperr.Validation("no fields to update"))
		return
	}
	if body.Roles != nil {
		if err := h.guardOwnerRoleChange(r, before, *body.Roles); err != nil {
			httpx.WriteError(w, err)
			return
		}
	}
	after, err := h.deps.PlatformOperators.Patch(r.Context(), id, platformcontrol.PatchOperatorInput{
		Name: body.Name, Roles: body.Roles, ForcePasswordReset: body.ForcePasswordReset,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.PlatformAuditor != nil {
		ip, ua := requestMeta(r)
		_, _ = h.deps.PlatformAuditor.Record(r.Context(), platformcontrol.AuditRecordInput{
			OperatorID:     p.OperatorID,
			OperatorEmail:  p.Email,
			Action:         "platform.operator.update",
			TargetResource: "platform_operator:" + after.ID,
			BeforeData: map[string]any{
				"name": before.Name, "roles": before.Roles, "status": before.Status,
				"passwordResetRequired": before.PasswordResetRequired,
			},
			AfterData: map[string]any{
				"name": after.Name, "roles": after.Roles, "status": after.Status,
				"passwordResetRequired": after.PasswordResetRequired,
			},
			IP: ip, UserAgent: ua, RequestID: strings.TrimSpace(r.Header.Get("X-Request-Id")),
		})
	}
	httpx.WriteJSON(w, http.StatusOK, after)
}

func (h *Handler) platformDisableOperator(w http.ResponseWriter, r *http.Request) {
	if err := h.requireMFAStepUp(r); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.PlatformOperators == nil {
		httpx.WriteError(w, apperr.Internal("platform operators unavailable", nil))
		return
	}
	p, ok := platformcontrol.FromContext(r.Context())
	if !ok {
		httpx.WriteError(w, apperr.Unauthorized(""))
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	if id == p.OperatorID {
		httpx.WriteError(w, apperr.Validation("cannot disable your own account"))
		return
	}
	before, err := h.deps.PlatformOperators.Get(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if platformcontrol.IsActiveOwner(before) {
		n, err := h.deps.PlatformOperators.CountActiveOwners(r.Context())
		if err != nil {
			httpx.WriteError(w, apperr.Internal("count owners", err))
			return
		}
		if n <= 1 {
			httpx.WriteError(w, apperr.Conflict("cannot disable the last PlatformOwner"))
			return
		}
	}

	var body platformReasonBody
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	reason := strings.TrimSpace(body.Reason)
	if reason == "" {
		httpx.WriteError(w, apperr.Validation("reason is required", apperr.FieldIssue{Field: "reason", Issue: "required"}))
		return
	}

	after, err := h.deps.PlatformOperators.Disable(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.PlatformAuth != nil && h.deps.PlatformAuth.Refresh != nil {
		_ = h.deps.PlatformAuth.Refresh.RevokeAllForOperator(r.Context(), id)
	}
	if h.deps.PlatformAuditor != nil {
		ip, ua := requestMeta(r)
		_, _ = h.deps.PlatformAuditor.Record(r.Context(), platformcontrol.AuditRecordInput{
			OperatorID:     p.OperatorID,
			OperatorEmail:  p.Email,
			Action:         "platform.operator.disable",
			TargetResource: "platform_operator:" + after.ID,
			Reason:         reason,
			BeforeData:     map[string]any{"status": before.Status, "email": before.Email, "roles": before.Roles},
			AfterData:      map[string]any{"status": after.Status, "email": after.Email, "roles": after.Roles},
			IP:             ip,
			UserAgent:      ua,
			RequestID:      strings.TrimSpace(r.Header.Get("X-Request-Id")),
		})
	}
	httpx.WriteJSON(w, http.StatusOK, after)
}

func (h *Handler) guardOwnerRoleChange(r *http.Request, before platformcontrol.OperatorAccount, newRoles []string) error {
	wasOwner := platformcontrol.IsActiveOwner(before)
	stillOwner := platformcontrol.HasRole(newRoles, platformcontrol.RoleOwner)
	if !wasOwner || stillOwner {
		return nil
	}
	n, err := h.deps.PlatformOperators.CountActiveOwners(r.Context())
	if err != nil {
		return apperr.Internal("count owners", err)
	}
	if n <= 1 {
		return apperr.Conflict("cannot remove PlatformOwner from the last owner")
	}
	return nil
}
