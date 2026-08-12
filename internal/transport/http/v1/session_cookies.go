package v1

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

const (
	refreshCookieName     = "ostoul_refresh"
	requestedWithHeader   = "X-Ostoul-Requested-With"
)

func (h *Handler) sessionCookiesEnabled() bool {
	return h != nil && h.deps.SessionCookies
}

func (h *Handler) maybeSetRefreshCookie(w http.ResponseWriter, raw string, expiresInSec int) {
	if !h.sessionCookiesEnabled() || strings.TrimSpace(raw) == "" {
		return
	}
	maxAge := expiresInSec
	if maxAge <= 0 {
		maxAge = int(auth.DefaultRefreshTTL.Seconds())
	}
	http.SetCookie(w, &http.Cookie{
		Name:     refreshCookieName,
		Value:    raw,
		Path:     "/api/v1/auth",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   !strings.EqualFold(h.deps.Env, "development"),
		SameSite: http.SameSiteLaxMode,
	})
}

func (h *Handler) clearRefreshCookie(w http.ResponseWriter) {
	if !h.sessionCookiesEnabled() {
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     refreshCookieName,
		Value:    "",
		Path:     "/api/v1/auth",
		MaxAge:   -1,
		Expires:  time.Unix(0, 0).UTC(),
		HttpOnly: true,
		Secure:   !strings.EqualFold(h.deps.Env, "development"),
		SameSite: http.SameSiteLaxMode,
	})
}

func refreshTokenFromRequest(r *http.Request, bodyToken string) string {
	if t := strings.TrimSpace(bodyToken); t != "" {
		return t
	}
	c, err := r.Cookie(refreshCookieName)
	if err != nil || c == nil {
		return ""
	}
	return strings.TrimSpace(c.Value)
}

// decodeJSONOptional decodes JSON when a body is present; empty body is OK.
func decodeJSONOptional(r *http.Request, dest any) error {
	if r.Body == nil {
		return nil
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dest); err != nil {
		if errors.Is(err, io.EOF) {
			return nil
		}
		return apperr.Validation("invalid JSON body", apperr.FieldIssue{
			Field: "body",
			Issue: err.Error(),
		})
	}
	return nil
}

func (h *Handler) enforceCookieCSRF(w http.ResponseWriter, r *http.Request) bool {
	if !h.sessionCookiesEnabled() {
		return true
	}
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodTrace:
		return true
	}
	path := r.URL.Path
	if path == "/api/v1/billing/stripe/webhook" || strings.HasPrefix(path, "/api/v1/public/") {
		return true
	}
	c, err := r.Cookie(refreshCookieName)
	if err != nil || c == nil || strings.TrimSpace(c.Value) == "" {
		return true
	}
	if strings.TrimSpace(r.Header.Get(requestedWithHeader)) == "" {
		httpx.WriteError(w, apperr.Forbidden("missing X-Ostoul-Requested-With"))
		return false
	}
	return true
}

func (h *Handler) writeAuthSession(w http.ResponseWriter, status int, tok auth.TokenPair, user auth.Principal, extra map[string]any) {
	resp := map[string]any{
		"accessToken": tok.AccessToken,
		"tokenType":   tok.TokenType,
		"expiresIn":   tok.ExpiresIn,
		"user":        user,
	}
	if tok.RefreshToken != "" {
		resp["refreshToken"] = tok.RefreshToken
		resp["refreshExpiresIn"] = tok.RefreshExpiresIn
		h.maybeSetRefreshCookie(w, tok.RefreshToken, tok.RefreshExpiresIn)
	}
	for k, v := range extra {
		resp[k] = v
	}
	httpx.WriteJSON(w, status, resp)
}
