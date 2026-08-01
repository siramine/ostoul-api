package v1

import (
	"context"
	"net/http"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/billing"
	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

// SsoLoginAPI is the login-affecting SSO surface.
type SsoLoginAPI interface {
	Discover(ctx context.Context, email string) (map[string]any, error)
	Start(ctx context.Context, connectionID, redirectURI string) (map[string]any, error)
	Callback(ctx context.Context, code, state, idToken string) (auth.TokenPair, auth.Principal, error)
}

func (h *Handler) requireEntitlement(w http.ResponseWriter, r *http.Request, flag string) bool {
	if h.deps.Billing == nil {
		return true
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return false
	}
	if err := h.deps.Billing.Require(r.Context(), tid, flag); err != nil {
		httpx.WriteError(w, err)
		return false
	}
	return true
}

func (h *Handler) getBillingSubscription(w http.ResponseWriter, r *http.Request) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.Billing == nil {
		httpx.WriteJSON(w, http.StatusOK, billing.Subscription{
			TenantID:     tid,
			Plan:         "enterprise",
			Status:       "active",
			Entitlements: billing.PlanEntitlements("enterprise"),
		})
		return
	}
	sub, err := h.deps.Billing.GetSubscription(r.Context(), tid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, sub)
}

func (h *Handler) ssoDiscover(w http.ResponseWriter, r *http.Request) {
	if h.deps.SsoLogin == nil {
		httpx.WriteError(w, apperr.Unavailable("sso login unavailable"))
		return
	}
	email := r.URL.Query().Get("email")
	out, err := h.deps.SsoLogin.Discover(r.Context(), email)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) ssoStart(w http.ResponseWriter, r *http.Request) {
	if h.deps.SsoLogin == nil {
		httpx.WriteError(w, apperr.Unavailable("sso login unavailable"))
		return
	}
	var body struct {
		ConnectionID string `json:"connectionId"`
		Email        string `json:"email"`
		RedirectURI  string `json:"redirectUri"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if body.ConnectionID == "" && body.Email != "" {
		disc, err := h.deps.SsoLogin.Discover(r.Context(), body.Email)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		if found, _ := disc["found"].(bool); !found {
			httpx.WriteError(w, apperr.NotFound("sso connection"))
			return
		}
		body.ConnectionID, _ = disc["connectionId"].(string)
	}
	out, err := h.deps.SsoLogin.Start(r.Context(), body.ConnectionID, body.RedirectURI)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) ssoCallback(w http.ResponseWriter, r *http.Request) {
	if h.deps.SsoLogin == nil {
		httpx.WriteError(w, apperr.Unavailable("sso login unavailable"))
		return
	}
	var body struct {
		Code    string `json:"code"`
		State   string `json:"state"`
		IDToken string `json:"idToken"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	tok, user, err := h.deps.SsoLogin.Callback(r.Context(), body.Code, body.State, body.IDToken)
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
