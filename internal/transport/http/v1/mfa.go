package v1

import (
	"net/http"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	if h.deps.AuthSvc == nil {
		httpx.WriteError(w, apperr.Internal("auth service unavailable", nil))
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
	if !h.allowAuthAttempt(w, r, body.Email) {
		return
	}
	res, err := h.deps.AuthSvc.LoginWithMFA(r.Context(), body.Email, body.Password)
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
			"user": map[string]any{
				"userId":   res.UserID,
				"tenantId": res.TenantID,
				"email":    res.Email,
				"name":     res.Name,
			},
		})
		return
	}
	h.recordAuditAs(r, res.TenantID, res.Email, "auth.login", res.UserID)
	h.writeAuthSession(w, http.StatusOK, res.TokenPair, res.Principal, nil)
}

func (h *Handler) mfaTotpSetup(w http.ResponseWriter, r *http.Request) {
	p, err := h.principalForMFAMutate(r, true)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := h.deps.AuthSvc.SetupTOTP(r.Context(), p.UserID, p.Email)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) mfaTotpConfirm(w http.ResponseWriter, r *http.Request) {
	p, tokenUse, err := h.principalForMFAMutateWithUse(r, true)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var body struct {
		Code string `json:"code"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	codes, err := h.deps.AuthSvc.ConfirmTOTP(r.Context(), p.UserID, body.Code)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAuditAs(r, p.TenantID, p.Email, "auth.mfa_enable", p.UserID)
	resp := map[string]any{
		"backupCodes": codes,
		"mfaEnabled":  true,
	}
	// Enrollment-required login: issue full session after confirm.
	if tokenUse == auth.TokenUseMFAEnroll {
		tok, err := h.deps.AuthSvc.IssueSessionForPrincipal(r.Context(), p)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		h.recordAuditAs(r, p.TenantID, p.Email, "auth.login", p.UserID)
		h.writeAuthSession(w, http.StatusOK, tok, p, resp)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, resp)
}

func (h *Handler) mfaTotpDisable(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.FromContext(r.Context())
	if !ok {
		httpx.WriteError(w, apperr.Unauthorized(""))
		return
	}
	var body struct {
		Password   string `json:"password"`
		BackupCode string `json:"backupCode"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.deps.AuthSvc.DisableTOTP(r.Context(), p.UserID, body.Password, body.BackupCode); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAuditAs(r, p.TenantID, p.Email, "auth.mfa_disable", p.UserID)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"mfaEnabled": false})
}

func (h *Handler) mfaTotpVerify(w http.ResponseWriter, r *http.Request) {
	if h.deps.AuthSvc == nil {
		httpx.WriteError(w, apperr.Internal("auth service unavailable", nil))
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
	if !h.allowAuthAttempt(w, r, "mfa-verify") {
		return
	}
	tok, user, err := h.deps.AuthSvc.VerifyMFAChallenge(r.Context(), body.MFAToken, body.Code)
	if err != nil {
		if p, _, perr := h.deps.AuthSvc.ParseMFAToken(body.MFAToken); perr == nil {
			h.recordAuditAs(r, p.TenantID, p.Email, "auth.mfa_challenge_fail", p.UserID)
		}
		httpx.WriteError(w, err)
		return
	}
	h.recordAuditAs(r, user.TenantID, user.Email, "auth.mfa_challenge_ok", user.UserID)
	h.recordAuditAs(r, user.TenantID, user.Email, "auth.login", user.UserID)
	h.writeAuthSession(w, http.StatusOK, tok, user, nil)
}

// principalForMFAMutate accepts a normal session Bearer or an enroll-scoped mfaToken.
func (h *Handler) principalForMFAMutate(r *http.Request, allowEnrollToken bool) (auth.Principal, error) {
	p, _, err := h.principalForMFAMutateWithUse(r, allowEnrollToken)
	return p, err
}

func (h *Handler) principalForMFAMutateWithUse(r *http.Request, allowEnrollToken bool) (auth.Principal, string, error) {
	if h.deps.AuthSvc == nil {
		return auth.Principal{}, "", apperr.Internal("auth service unavailable", nil)
	}
	if p, ok := auth.FromContext(r.Context()); ok && p.UserID != "" {
		return p, "", nil
	}
	raw := bearer(r.Header.Get("Authorization"))
	if raw == "" {
		return auth.Principal{}, "", apperr.Unauthorized("")
	}
	// Prefer normal session auth.
	if h.deps.Auth != nil {
		if p, err := h.deps.Auth.Authenticate(r.Context(), raw); err == nil && p.UserID != "" {
			return p, "", nil
		}
	}
	if !allowEnrollToken {
		return auth.Principal{}, "", apperr.Unauthorized("")
	}
	p, use, err := h.deps.AuthSvc.ParseMFAToken(raw)
	if err != nil {
		return auth.Principal{}, "", err
	}
	if use != auth.TokenUseMFAEnroll && use != auth.TokenUseMFAChallenge {
		return auth.Principal{}, "", apperr.Unauthorized("invalid mfa token")
	}
	// Challenge tokens may not enroll; enroll tokens may setup/confirm.
	if use == auth.TokenUseMFAChallenge {
		return auth.Principal{}, "", apperr.Forbidden("complete mfa verify instead")
	}
	return p, use, nil
}
