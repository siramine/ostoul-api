package v1

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/billing"
	"github.com/ostoul/ostoul-api/internal/catalog"
	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/internal/scim"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

func (h *Handler) requireFeatureFlag(w http.ResponseWriter, r *http.Request, key string, defaultOn bool) bool {
	if h.deps.Flags == nil {
		return defaultOn
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return false
	}
	if err := h.deps.Flags.Require(r.Context(), tid, key, defaultOn); err != nil {
		httpx.WriteError(w, err)
		return false
	}
	return true
}

func (h *Handler) rotateScimToken(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementSSO) {
		return
	}
	var body struct {
		ScimBaseURL string `json:"scimBaseUrl"`
	}
	_ = httpx.DecodeJSON(r, &body)
	h.catalogWrite(w, r, "sso.scim_token.rotate", func(tid string) (any, error) {
		return h.deps.Catalog.RotateScimToken(r.Context(), tid, r.PathValue("id"), body.ScimBaseURL)
	})
}

func (h *Handler) revokeAllTokens(w http.ResponseWriter, r *http.Request) {
	if h.deps.AuthSvc == nil {
		httpx.WriteError(w, apperr.Internal("auth service unavailable", nil))
		return
	}
	if err := h.deps.AuthSvc.RevokeAll(r.Context()); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if p, ok := auth.FromContext(r.Context()); ok {
		h.recordAudit(r, p.TenantID, "auth.revoke_all", p.UserID)
	}
	h.clearRefreshCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) withScimAuth(next func(http.ResponseWriter, *http.Request, string)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if h.deps.Scim == nil {
			httpx.WriteError(w, apperr.Unavailable("scim unavailable"))
			return
		}
		token := bearer(r.Header.Get("Authorization"))
		tid, _, err := h.deps.Scim.AuthenticateToken(r.Context(), token)
		if err != nil {
			writeSCIMError(w, http.StatusUnauthorized, err)
			return
		}
		next(w, r, tid)
	})
}

func (h *Handler) scimListUsers(w http.ResponseWriter, r *http.Request, tenantID string) {
	start, _ := strconv.Atoi(r.URL.Query().Get("startIndex"))
	count, _ := strconv.Atoi(r.URL.Query().Get("count"))
	out, err := h.deps.Scim.ListUsers(r.Context(), tenantID, r.URL.Query().Get("filter"), start, count)
	if err != nil {
		writeSCIMError(w, statusFromErr(err), err)
		return
	}
	writeSCIMJSON(w, http.StatusOK, out)
}

func (h *Handler) scimCreateUser(w http.ResponseWriter, r *http.Request, tenantID string) {
	raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		writeSCIMError(w, http.StatusBadRequest, apperr.Validation("invalid body"))
		return
	}
	body, err := scim.DecodeCreateUser(raw)
	if err != nil {
		writeSCIMError(w, http.StatusBadRequest, err)
		return
	}
	out, err := h.deps.Scim.CreateUser(r.Context(), tenantID, body)
	if err != nil {
		writeSCIMError(w, statusFromErr(err), err)
		return
	}
	h.recordAudit(r, tenantID, "scim.user.create", out.ID)
	writeSCIMJSON(w, http.StatusCreated, out)
}

func (h *Handler) scimGetUser(w http.ResponseWriter, r *http.Request, tenantID string) {
	out, err := h.deps.Scim.GetUser(r.Context(), tenantID, r.PathValue("id"))
	if err != nil {
		writeSCIMError(w, statusFromErr(err), err)
		return
	}
	writeSCIMJSON(w, http.StatusOK, out)
}

func (h *Handler) scimReplaceUser(w http.ResponseWriter, r *http.Request, tenantID string) {
	raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		writeSCIMError(w, http.StatusBadRequest, apperr.Validation("invalid body"))
		return
	}
	body, err := scim.DecodeReplaceUser(raw)
	if err != nil {
		writeSCIMError(w, http.StatusBadRequest, err)
		return
	}
	out, err := h.deps.Scim.ReplaceUser(r.Context(), tenantID, r.PathValue("id"), body)
	if err != nil {
		writeSCIMError(w, statusFromErr(err), err)
		return
	}
	h.recordAudit(r, tenantID, "scim.user.replace", out.ID)
	writeSCIMJSON(w, http.StatusOK, out)
}

func (h *Handler) scimPatchUser(w http.ResponseWriter, r *http.Request, tenantID string) {
	var patch scim.PatchOp
	if err := httpx.DecodeJSON(r, &patch); err != nil {
		writeSCIMError(w, http.StatusBadRequest, err)
		return
	}
	out, err := h.deps.Scim.PatchUser(r.Context(), tenantID, r.PathValue("id"), patch)
	if err != nil {
		writeSCIMError(w, statusFromErr(err), err)
		return
	}
	h.recordAudit(r, tenantID, "scim.user.patch", out.ID)
	writeSCIMJSON(w, http.StatusOK, out)
}

func (h *Handler) scimDeleteUser(w http.ResponseWriter, r *http.Request, tenantID string) {
	id := r.PathValue("id")
	if err := h.deps.Scim.DeleteUser(r.Context(), tenantID, id); err != nil {
		writeSCIMError(w, statusFromErr(err), err)
		return
	}
	h.recordAudit(r, tenantID, "scim.user.delete", id)
	w.WriteHeader(http.StatusNoContent)
}

func writeSCIMJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/scim+json")
	httpx.WriteJSON(w, status, v)
}

func writeSCIMError(w http.ResponseWriter, status int, err error) {
	msg := err.Error()
	scimType := "invalidValue"
	switch status {
	case http.StatusUnauthorized:
		scimType = "unauthorized"
	case http.StatusNotFound:
		scimType = "noTarget"
	case http.StatusForbidden:
		scimType = "forbidden"
	}
	w.Header().Set("Content-Type", "application/scim+json")
	httpx.WriteJSON(w, status, map[string]any{
		"schemas":  []string{scim.SchemaError},
		"detail":   msg,
		"status":   strconv.Itoa(status),
		"scimType": scimType,
	})
}

func statusFromErr(err error) int {
	var ae *apperr.Error
	if errors.As(err, &ae) {
		switch ae.Code {
		case apperr.CodeNotFound:
			return http.StatusNotFound
		case apperr.CodeUnauthorized:
			return http.StatusUnauthorized
		case apperr.CodeForbidden:
			return http.StatusForbidden
		case apperr.CodeValidationFailed:
			return http.StatusBadRequest
		}
	}
	return http.StatusInternalServerError
}

// CatalogAuditor adapts catalog.InsertAudit for SSO JIT.
type CatalogAuditor struct {
	Catalog catalog.Service
}

func (a CatalogAuditor) Audit(ctx context.Context, tenantID, actor, action, entity string) error {
	if a.Catalog == nil {
		return nil
	}
	_, err := a.Catalog.InsertAudit(ctx, tenantID, catalog.AuditEntry{
		Actor:  actor,
		Action: action,
		Entity: entity,
	})
	return err
}
