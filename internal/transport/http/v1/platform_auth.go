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
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"operator": map[string]any{
			"operatorId":  p.OperatorID,
			"email":       p.Email,
			"name":        p.Name,
			"roles":       p.Roles,
			"mfaVerified": p.MFAVerified,
		},
		"roles":      p.Roles,
		"mfaEnabled": mfaEnabled,
	})
}

func requestMeta(r *http.Request) (ip, userAgent string) {
	return clientIP(r), strings.TrimSpace(r.Header.Get("User-Agent"))
}
