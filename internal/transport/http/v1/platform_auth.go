package v1

import (
	"net/http"
	"strings"

	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/internal/platformcontrol"
	platformauth "github.com/ostoul/ostoul-api/internal/platformcontrol/auth"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

func (h *Handler) platformLogin(w http.ResponseWriter, r *http.Request) {
	if h.deps.PlatformAuth == nil {
		httpx.WriteError(w, apperr.NotFound("not found"))
		return
	}
	if !h.allowPlatformHardening(w, r) {
		return
	}
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if !h.allowPlatformAuthAttempt(w, r, body.Email) {
		return
	}
	res, err := h.deps.PlatformAuth.Login(r.Context(), body.Email, body.Password)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if res.MFARequired || res.MFAEnrollmentRequired {
		httpx.WriteJSON(w, http.StatusOK, map[string]any{
			"mfaRequired":           res.MFARequired,
			"mfaEnrollmentRequired": res.MFAEnrollmentRequired,
			"mfaToken":              res.MFAToken,
			"expiresIn":             res.MFAExpiresIn,
			"tokenType":             "Bearer",
			"operator": map[string]any{
				"operatorId": res.OperatorID,
				"email":      res.Email,
				"name":       res.Name,
			},
		})
		return
	}
	if res.PasswordChangeRequired {
		httpx.WriteJSON(w, http.StatusOK, map[string]any{
			"passwordChangeRequired":  true,
			"passwordChangeToken":     res.PasswordChangeToken,
			"expiresIn":               res.PasswordChangeExpiresIn,
			"tokenType":               "Bearer",
			"operator": map[string]any{
				"operatorId": res.OperatorID,
				"email":      res.Email,
				"name":       res.Name,
			},
		})
		return
	}
	h.writePlatformSession(w, http.StatusOK, res.TokenPair, res.Principal, nil)
}

func (h *Handler) platformMfaSetup(w http.ResponseWriter, r *http.Request) {
	if h.deps.PlatformAuth == nil {
		httpx.WriteError(w, apperr.NotFound("not found"))
		return
	}
	if !h.allowPlatformHardening(w, r) {
		return
	}
	p, use, err := h.platformPrincipalFromMFA(r, true)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if use != platformauth.TokenUseMFAEnroll {
		httpx.WriteError(w, apperr.Forbidden("mfa enroll token required"))
		return
	}
	out, err := h.deps.PlatformAuth.SetupTOTP(r.Context(), p.OperatorID, p.Email)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) platformMfaVerify(w http.ResponseWriter, r *http.Request) {
	if h.deps.PlatformAuth == nil {
		httpx.WriteError(w, apperr.NotFound("not found"))
		return
	}
	if !h.allowPlatformHardening(w, r) {
		return
	}
	var body struct {
		MFAToken string `json:"mfaToken"`
		Code     string `json:"code"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if !h.allowPlatformAuthAttempt(w, r, "platform-mfa-verify") {
		return
	}
	_, use, err := h.deps.PlatformAuthenticator.ParseMFAToken(body.MFAToken)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	ip, ua := requestMeta(r)
	var tok platformcontrol.TokenPair
	var p platformcontrol.Principal
	switch use {
	case platformauth.TokenUseMFAChallenge:
		tok, p, err = h.deps.PlatformAuth.VerifyMFA(r.Context(), body.MFAToken, body.Code)
	case platformauth.TokenUseMFAEnroll:
		tok, p, err = h.deps.PlatformAuth.CompleteEnrollment(r.Context(), body.MFAToken, body.Code)
	default:
		httpx.WriteError(w, apperr.Unauthorized("invalid mfa token"))
		return
	}
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	_ = ip
	_ = ua
	h.writePlatformSession(w, http.StatusOK, tok, p, nil)
}

func (h *Handler) platformMfaStepUp(w http.ResponseWriter, r *http.Request) {
	if h.deps.PlatformAuth == nil {
		httpx.WriteError(w, apperr.NotFound("not found"))
		return
	}
	p, ok := platformcontrol.FromContext(r.Context())
	if !ok {
		httpx.WriteError(w, apperr.Unauthorized(""))
		return
	}
	var body struct {
		Code string `json:"code"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	tok, exp, err := h.deps.PlatformAuth.IssueStepUp(r.Context(), p, body.Code)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"stepUpToken": tok,
		"expiresIn":   exp,
		"tokenType":   "Bearer",
	})
}

func (h *Handler) platformRefresh(w http.ResponseWriter, r *http.Request) {
	if h.deps.PlatformAuth == nil {
		httpx.WriteError(w, apperr.NotFound("not found"))
		return
	}
	if !h.allowPlatformHardening(w, r) {
		return
	}
	var body struct {
		RefreshToken string `json:"refreshToken"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	ip, ua := requestMeta(r)
	tok, p, err := h.deps.PlatformAuth.RefreshSession(r.Context(), body.RefreshToken, ip, ua)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.writePlatformSession(w, http.StatusOK, tok, p, nil)
}

func (h *Handler) platformLogout(w http.ResponseWriter, r *http.Request) {
	if h.deps.PlatformAuth == nil {
		httpx.WriteError(w, apperr.NotFound("not found"))
		return
	}
	token := bearer(r.Header.Get("Authorization"))
	if err := h.deps.PlatformAuth.Logout(r.Context(), token); err != nil {
		httpx.WriteError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) platformRevokeAll(w http.ResponseWriter, r *http.Request) {
	if h.deps.PlatformAuth == nil {
		httpx.WriteError(w, apperr.NotFound("not found"))
		return
	}
	if err := h.deps.PlatformAuth.RevokeAll(r.Context()); err != nil {
		httpx.WriteError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) platformChangePassword(w http.ResponseWriter, r *http.Request) {
	if h.deps.PlatformAuth == nil {
		httpx.WriteError(w, apperr.NotFound("not found"))
		return
	}
	if !h.allowPlatformHardening(w, r) {
		return
	}
	var body struct {
		CurrentPassword     string `json:"currentPassword"`
		NewPassword         string `json:"newPassword"`
		PasswordChangeToken string `json:"passwordChangeToken"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if strings.TrimSpace(body.PasswordChangeToken) != "" {
		res, err := h.deps.PlatformAuth.ChangePasswordWithToken(r.Context(), body.PasswordChangeToken, body.CurrentPassword, body.NewPassword)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		if res.MFARequired || res.MFAEnrollmentRequired {
			httpx.WriteJSON(w, http.StatusOK, map[string]any{
				"ok":                    true,
				"mfaRequired":           res.MFARequired,
				"mfaEnrollmentRequired": res.MFAEnrollmentRequired,
				"mfaToken":              res.MFAToken,
				"expiresIn":             res.MFAExpiresIn,
				"tokenType":             "Bearer",
				"operator": map[string]any{
					"operatorId": res.OperatorID,
					"email":      res.Email,
					"name":       res.Name,
				},
			})
			return
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}
	token := bearer(r.Header.Get("Authorization"))
	if token == "" || h.deps.PlatformAuthenticator == nil {
		httpx.WriteError(w, apperr.Unauthorized(""))
		return
	}
	p, err := h.deps.PlatformAuthenticator.Authenticate(r.Context(), token)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if !p.MFAVerified {
		httpx.WriteError(w, apperr.Forbidden("mfa verification required"))
		return
	}
	if !platformcontrol.HasPermission(p.Roles, platformcontrol.PermRead) {
		httpx.WriteError(w, apperr.Forbidden(""))
		return
	}
	ctx := platformcontrol.WithPrincipal(r.Context(), p)
	if err := h.deps.PlatformAuth.ChangePassword(ctx, body.CurrentPassword, body.NewPassword); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.PlatformAuditor != nil {
		ip, ua := requestMeta(r)
		_, _ = h.deps.PlatformAuditor.Record(ctx, platformcontrol.AuditRecordInput{
			OperatorID:     p.OperatorID,
			OperatorEmail:  p.Email,
			Action:         "platform.operator.password_change",
			TargetResource: "platform_operator:" + p.OperatorID,
			AfterData:      map[string]any{"self": true},
			IP:             ip,
			UserAgent:      ua,
			RequestID:      strings.TrimSpace(r.Header.Get("X-Request-Id")),
		})
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (h *Handler) platformMfaReset(w http.ResponseWriter, r *http.Request) {
	if h.deps.PlatformAuth == nil {
		httpx.WriteError(w, apperr.NotFound("not found"))
		return
	}
	var body struct {
		Code string `json:"code"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	tok, exp, err := h.deps.PlatformAuth.StartMFAReenroll(r.Context(), body.Code)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	p, _ := platformcontrol.FromContext(r.Context())
	if h.deps.PlatformAuditor != nil && p.OperatorID != "" {
		ip, ua := requestMeta(r)
		_, _ = h.deps.PlatformAuditor.Record(r.Context(), platformcontrol.AuditRecordInput{
			OperatorID:     p.OperatorID,
			OperatorEmail:  p.Email,
			Action:         "platform.operator.mfa_reset",
			TargetResource: "platform_operator:" + p.OperatorID,
			AfterData:      map[string]any{"self": true},
			IP:             ip,
			UserAgent:      ua,
			RequestID:      strings.TrimSpace(r.Header.Get("X-Request-Id")),
		})
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"mfaEnrollmentRequired": true,
		"mfaToken":              tok,
		"expiresIn":             exp,
		"tokenType":             "Bearer",
	})
}

func (h *Handler) platformMe(w http.ResponseWriter, r *http.Request) {
	if h.deps.PlatformAuth == nil {
		httpx.WriteError(w, apperr.NotFound("not found"))
		return
	}
	p, err := h.deps.PlatformAuth.Me(r.Context())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	mfaEnabled, _ := h.deps.PlatformAuth.MFAEnabled(r.Context(), p.OperatorID)
	ip := platformcontrol.ParseClientIP(r.Header.Get("X-Forwarded-For"), r.RemoteAddr)
	ipStr := ""
	if ip != nil {
		ipStr = ip.String()
	}
	allowlist := h.deps.PlatformIPAllowlist
	resp := map[string]any{
		"operator": map[string]any{
			"operatorId":  p.OperatorID,
			"email":       p.Email,
			"name":        p.Name,
			"roles":       p.Roles,
			"mfaVerified": p.MFAVerified,
		},
		"roles":      p.Roles,
		"mfaEnabled": mfaEnabled,
		"session": map[string]any{
			"clientIp": ipStr,
			"ipAllowlist": map[string]any{
				"configured": len(allowlist) > 0,
				"permitted":  platformcontrol.IPPermitted(ip, allowlist),
				"ranges":     allowlist,
			},
		},
	}
	httpx.WriteJSON(w, http.StatusOK, resp)
}

func requestMeta(r *http.Request) (ip, userAgent string) {
	return clientIP(r), strings.TrimSpace(r.Header.Get("User-Agent"))
}
