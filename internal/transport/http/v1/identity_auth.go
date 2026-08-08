package v1

import (
	"net/http"
	"strings"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

func (h *Handler) verifyEmail(w http.ResponseWriter, r *http.Request) {
	if h.deps.Identity == nil {
		httpx.WriteError(w, apperr.Unavailable("email verification is not configured"))
		return
	}
	var body struct {
		Token string `json:"token"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if !h.allowAuthAttempt(w, r, "") {
		return
	}
	if err := h.deps.Identity.VerifyEmail(r.Context(), body.Token); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"verified": true})
}

func (h *Handler) resendVerification(w http.ResponseWriter, r *http.Request) {
	if h.deps.Identity == nil || h.deps.Membership == nil {
		httpx.WriteError(w, apperr.Unavailable("email verification is not configured"))
		return
	}
	var body struct {
		Email string `json:"email"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if !h.allowAuthAttempt(w, r, body.Email) {
		return
	}
	// Avoid enumeration: always 200.
	u, err := h.deps.Membership.FindByEmail(r.Context(), strings.ToLower(strings.TrimSpace(body.Email)))
	if err == nil && u.ID != "" && !u.EmailVerified {
		_ = h.deps.Identity.IssueEmailVerification(r.Context(), u.ID, u.Email)
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (h *Handler) forgotPassword(w http.ResponseWriter, r *http.Request) {
	if h.deps.Identity == nil {
		httpx.WriteError(w, apperr.Unavailable("password reset is not configured"))
		return
	}
	var body struct {
		Email string `json:"email"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if !h.allowAuthAttempt(w, r, body.Email) {
		return
	}
	_ = h.deps.Identity.RequestPasswordReset(r.Context(), body.Email)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (h *Handler) resetPassword(w http.ResponseWriter, r *http.Request) {
	if h.deps.Identity == nil {
		httpx.WriteError(w, apperr.Unavailable("password reset is not configured"))
		return
	}
	var body struct {
		Token       string `json:"token"`
		NewPassword string `json:"newPassword"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if !h.allowAuthAttempt(w, r, "") {
		return
	}
	if err := h.deps.Identity.ResetPassword(r.Context(), body.Token, body.NewPassword); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (h *Handler) changePassword(w http.ResponseWriter, r *http.Request) {
	if h.deps.Identity == nil {
		httpx.WriteError(w, apperr.Unavailable("change password is not configured"))
		return
	}
	p, ok := auth.FromContext(r.Context())
	if !ok {
		httpx.WriteError(w, apperr.Unauthorized(""))
		return
	}
	var body struct {
		CurrentPassword string `json:"currentPassword"`
		NewPassword     string `json:"newPassword"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.deps.Identity.ChangePassword(r.Context(), p.UserID, body.CurrentPassword, body.NewPassword); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (h *Handler) acceptInvite(w http.ResponseWriter, r *http.Request) {
	if h.deps.Identity == nil || h.deps.AuthSvc == nil {
		httpx.WriteError(w, apperr.Unavailable("invite accept is not configured"))
		return
	}
	var body struct {
		Token    string `json:"token"`
		Name     string `json:"name"`
		Password string `json:"password"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if !h.allowAuthAttempt(w, r, "") {
		return
	}
	u, err := h.deps.Identity.AcceptInvite(r.Context(), body.Token, body.Name, body.Password)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	tok, user, err := h.deps.AuthSvc.Login(r.Context(), u.Email, body.Password)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"accessToken": tok.AccessToken,
		"tokenType":   tok.TokenType,
		"expiresIn":   tok.ExpiresIn,
		"user":        user,
	})
}
