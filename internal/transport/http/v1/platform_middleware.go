package v1

import (
	"net"
	"net/http"
	"strings"

	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/internal/platformcontrol"
	platformauth "github.com/ostoul/ostoul-api/internal/platformcontrol/auth"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

func (h *Handler) registerPlatformRoutes() {
	if !h.deps.PlatformEnabled || h.deps.PlatformAuth == nil || h.deps.PlatformAuthenticator == nil {
		return
	}
	h.mux.HandleFunc("POST /api/v1/platform/auth/login", h.platformLogin)
	h.mux.HandleFunc("POST /api/v1/platform/auth/mfa/verify", h.platformMfaVerify)
	h.mux.HandleFunc("POST /api/v1/platform/auth/mfa/setup", h.platformMfaSetup)
	h.mux.Handle("POST /api/v1/platform/auth/mfa/step-up", h.requirePlatform(true, platformcontrol.PermRead, h.platformMfaStepUp))
	h.mux.HandleFunc("POST /api/v1/platform/auth/refresh", h.platformRefresh)
	h.mux.Handle("POST /api/v1/platform/auth/logout", h.requirePlatform(false, platformcontrol.PermRead, h.platformLogout))
	h.mux.Handle("POST /api/v1/platform/auth/revoke-all", h.requirePlatform(true, platformcontrol.PermRead, h.platformRevokeAll))
	h.mux.HandleFunc("POST /api/v1/platform/auth/change-password", h.platformChangePassword)
	h.mux.Handle("POST /api/v1/platform/auth/mfa/reset", h.requirePlatform(true, platformcontrol.PermRead, h.platformMfaReset))
	h.mux.Handle("GET /api/v1/platform/auth/me", h.requirePlatform(true, platformcontrol.PermRead, h.platformMe))
	h.registerPlatformTenantRoutes()
	h.registerPlatformHealthRoutes()
	h.registerPlatformDLQRoutes()
	h.registerPlatformAuditRoutes()
	h.registerPlatformOperatorRoutes()
	h.registerPlatformSupportRoutes()
}

func (h *Handler) requirePlatform(requireMFA bool, perm platformcontrol.Permission, next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !h.deps.PlatformEnabled {
			httpx.WriteError(w, apperr.NotFound("not found"))
			return
		}
		if !h.allowPlatformHardening(w, r) {
			return
		}
		token := bearer(r.Header.Get("Authorization"))
		if token == "" {
			httpx.WriteError(w, apperr.Unauthorized(""))
			return
		}
		p, err := h.deps.PlatformAuthenticator.Authenticate(r.Context(), token)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		if requireMFA && !p.MFAVerified {
			httpx.WriteError(w, apperr.Forbidden("mfa verification required"))
			return
		}
		if perm != "" && !platformcontrol.HasPermission(p.Roles, perm) {
			httpx.WriteError(w, apperr.Forbidden(""))
			return
		}
		ctx := platformcontrol.WithPrincipal(r.Context(), p)
		next(w, r.WithContext(ctx))
	})
}

// allowPlatformHardening applies IP allowlist, optional Origin allowlist, and X-Ostoul-App gate.
func (h *Handler) allowPlatformHardening(w http.ResponseWriter, r *http.Request) bool {
	if !h.allowPlatformIP(w, r) {
		return false
	}
	if !h.allowPlatformOrigin(w, r) {
		return false
	}
	if !h.allowPlatformAppHeader(w, r) {
		return false
	}
	return true
}

func (h *Handler) allowPlatformIP(w http.ResponseWriter, r *http.Request) bool {
	list := h.deps.PlatformIPAllowlist
	if len(list) == 0 {
		return true
	}
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err != nil {
		host = strings.TrimSpace(r.RemoteAddr)
	}
	ip := net.ParseIP(host)
	if ip == nil {
		httpx.WriteError(w, apperr.Forbidden(""))
		return false
	}
	for _, cidr := range list {
		cidr = strings.TrimSpace(cidr)
		if cidr == "" {
			continue
		}
		if strings.Contains(cidr, "/") {
			_, network, err := net.ParseCIDR(cidr)
			if err == nil && network.Contains(ip) {
				return true
			}
			continue
		}
		if ip.Equal(net.ParseIP(cidr)) {
			return true
		}
	}
	httpx.WriteError(w, apperr.Forbidden(""))
	return false
}

func (h *Handler) allowPlatformOrigin(w http.ResponseWriter, r *http.Request) bool {
	list := h.deps.PlatformCORSOrigins
	if len(list) == 0 {
		return true
	}
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" {
		// Same-origin / non-browser clients (curl, server-side) omit Origin.
		return true
	}
	if httpx.OriginAllowed(origin, list) {
		return true
	}
	httpx.WriteError(w, apperr.Forbidden(""))
	return false
}

func (h *Handler) allowPlatformAppHeader(w http.ResponseWriter, r *http.Request) bool {
	// Enforce ostoul-control client header when platform CORS origins are configured (production / staging).
	// Unit tests omit PlatformCORSOrigins so auth-boundary coverage stays focused on JWT audience.
	if len(h.deps.PlatformCORSOrigins) == 0 {
		return true
	}
	app := strings.TrimSpace(r.Header.Get("X-Ostoul-App"))
	if strings.HasPrefix(strings.ToLower(app), "ostoul-control/") {
		return true
	}
	httpx.WriteError(w, apperr.Forbidden("X-Ostoul-App ostoul-control/<semver> required"))
	return false
}

func (h *Handler) allowPlatformAuthAttempt(w http.ResponseWriter, r *http.Request, email string) bool {
	if h.deps.PlatformLoginLimiter == nil {
		return true
	}
	ip := clientIP(r)
	if !h.deps.PlatformLoginLimiter.Allow("ip:" + ip) {
		writeRateLimited(w)
		return false
	}
	email = strings.ToLower(strings.TrimSpace(email))
	if email != "" && !h.deps.PlatformLoginLimiter.Allow("ipemail:"+ip+":"+email) {
		writeRateLimited(w)
		return false
	}
	return true
}

func (h *Handler) platformPrincipalFromMFA(r *http.Request, allowEnroll bool) (platformcontrol.Principal, string, error) {
	if h.deps.PlatformAuthenticator == nil {
		return platformcontrol.Principal{}, "", apperr.Internal("platform auth unavailable", nil)
	}
	token := bearer(r.Header.Get("Authorization"))
	if token == "" {
		return platformcontrol.Principal{}, "", apperr.Unauthorized("mfa token required")
	}
	p, use, err := h.deps.PlatformAuthenticator.ParseMFAToken(token)
	if err != nil {
		return platformcontrol.Principal{}, "", err
	}
	if use == platformauth.TokenUseMFAEnroll && !allowEnroll {
		return platformcontrol.Principal{}, "", apperr.Forbidden("mfa enroll token not allowed")
	}
	return p, use, nil
}

// requireMFAStepUp enforces X-Ostoul-Mfa-Step-Up on high-risk platform mutations.
func (h *Handler) requireMFAStepUp(r *http.Request) error {
	p, ok := platformcontrol.FromContext(r.Context())
	if !ok {
		return apperr.Unauthorized("")
	}
	if h.deps.PlatformAuth == nil {
		return apperr.Forbidden("mfa step-up required")
	}
	return h.deps.PlatformAuth.ValidateStepUpToken(r.Header.Get(platformauth.HeaderMFAStepUp), p.OperatorID)
}

func (h *Handler) writePlatformSession(w http.ResponseWriter, status int, tok platformcontrol.TokenPair, p platformcontrol.Principal, extra map[string]any) {
	resp := map[string]any{
		"accessToken": tok.AccessToken,
		"tokenType":   tok.TokenType,
		"expiresIn":   tok.ExpiresIn,
		"operator": map[string]any{
			"operatorId":  p.OperatorID,
			"email":       p.Email,
			"name":        p.Name,
			"roles":       p.Roles,
			"mfaVerified": p.MFAVerified,
		},
	}
	if tok.RefreshToken != "" {
		resp["refreshToken"] = tok.RefreshToken
		resp["refreshExpiresIn"] = tok.RefreshExpiresIn
	}
	for k, v := range extra {
		resp[k] = v
	}
	httpx.WriteJSON(w, status, resp)
}
