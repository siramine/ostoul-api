package auth

import (
	"context"
	"net/url"
	"strings"
	"time"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/platformcontrol"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"golang.org/x/crypto/bcrypt"
)

const totpIssuerName = "Ostoul Control"

// LoginResult is either a full session or an MFA intermediate step.
type LoginResult struct {
	platformcontrol.TokenPair
	platformcontrol.Principal
	MFARequired              bool
	MFAEnrollmentRequired    bool
	PasswordChangeRequired   bool
	MFAToken                 string
	MFAExpiresIn             int
	PasswordChangeToken      string
	PasswordChangeExpiresIn  int
	OperatorID               string
	Email                    string
	Name                     string
}

// MFASetupResult is returned from TOTP setup.
type MFASetupResult struct {
	Secret     string `json:"secret"`
	OTPAuthURI string `json:"otpauthUri"`
}

// AppService is the platform operator auth boundary.
type AppService struct {
	Operators OperatorStore
	JWT       *JWTManager
	Denylist  TokenDenylist
	Refresh   RefreshStore
	Secrets   SecretBox
	RequireSecretsKey bool
	RefreshTTL        time.Duration
	// DevLoginWithoutMFA skips MFA enroll/challenge for pop_dev_admin (OSTOUL_ENV=development only).
	DevLoginWithoutMFA bool
}

func (s *AppService) Login(ctx context.Context, email, password string) (LoginResult, error) {
	if s.Operators == nil {
		return LoginResult{}, apperr.Unauthorized("invalid credentials")
	}
	op, err := s.Operators.FindByEmail(ctx, email)
	if err != nil {
		return LoginResult{}, apperr.Unauthorized("invalid credentials")
	}
	if !strings.EqualFold(strings.TrimSpace(op.Status), platformcontrol.StatusActive) {
		return LoginResult{}, apperr.Unauthorized("invalid credentials")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(op.PasswordHash), []byte(password)); err != nil {
		return LoginResult{}, apperr.Unauthorized("invalid credentials")
	}
	p := platformcontrol.Principal{
		OperatorID: op.ID,
		Email:      op.Email,
		Name:       op.Name,
		Roles:      append([]string(nil), op.Roles...),
	}
	if op.PasswordResetRequired {
		changeTok, exp, err := s.JWT.SignMFA(p, TokenUsePasswordChange)
		if err != nil {
			return LoginResult{}, err
		}
		return LoginResult{
			Principal:               p,
			PasswordChangeRequired:  true,
			PasswordChangeToken:     changeTok,
			PasswordChangeExpiresIn: exp,
			OperatorID:              op.ID,
			Email:                   op.Email,
			Name:                    op.Name,
		}, nil
	}
	if s.DevLoginWithoutMFA && platformcontrol.IsDevPlatformOperator(op.ID) {
		return s.loginDirect(ctx, p)
	}
	if op.MFAEnabled {
		mfaTok, exp, err := s.JWT.SignMFA(p, TokenUseMFAChallenge)
		if err != nil {
			return LoginResult{}, err
		}
		return LoginResult{
			Principal:    p,
			MFARequired:  true,
			MFAToken:     mfaTok,
			MFAExpiresIn: exp,
			OperatorID:   op.ID,
			Email:        op.Email,
			Name:         op.Name,
		}, nil
	}
	// Mandatory MFA for all platform operators (D9).
	mfaTok, exp, err := s.JWT.SignMFA(p, TokenUseMFAEnroll)
	if err != nil {
		return LoginResult{}, err
	}
	return LoginResult{
		Principal:             p,
		MFAEnrollmentRequired: true,
		MFAToken:              mfaTok,
		MFAExpiresIn:          exp,
		OperatorID:            op.ID,
		Email:                 op.Email,
		Name:                  op.Name,
	}, nil
}

func (s *AppService) SetupTOTP(ctx context.Context, operatorID, email string) (MFASetupResult, error) {
	if s.Operators == nil || s.Secrets == nil {
		return MFASetupResult{}, apperr.Unavailable("mfa is not configured")
	}
	if s.RequireSecretsKey && !s.Secrets.HasKey() {
		return MFASetupResult{}, apperr.Unavailable("mfa requires OSTOUL_SECRETS_KEY")
	}
	op, err := s.Operators.FindByID(ctx, operatorID)
	if err != nil {
		return MFASetupResult{}, err
	}
	if op.MFAEnabled {
		return MFASetupResult{}, apperr.Conflict("mfa already enabled")
	}
	secret, err := auth.GenerateTOTPSecret()
	if err != nil {
		return MFASetupResult{}, apperr.Internal("generate totp secret", err)
	}
	enc := s.Secrets.Encrypt(secret)
	if s.RequireSecretsKey && !strings.HasPrefix(enc, "enc:v1:") {
		return MFASetupResult{}, apperr.Unavailable("mfa requires OSTOUL_SECRETS_KEY")
	}
	if err := s.Operators.SetMFAPending(ctx, operatorID, enc); err != nil {
		return MFASetupResult{}, err
	}
	return MFASetupResult{Secret: secret, OTPAuthURI: otpAuthURI(secret, email)}, nil
}

func (s *AppService) ConfirmTOTP(ctx context.Context, operatorID, code string) error {
	if s.Operators == nil || s.Secrets == nil {
		return apperr.Unavailable("mfa is not configured")
	}
	op, err := s.Operators.FindByID(ctx, operatorID)
	if err != nil {
		return err
	}
	if op.MFAEnabled {
		return apperr.Conflict("mfa already enabled")
	}
	plain, err := s.Secrets.Decrypt(op.MFASecret)
	if err != nil {
		return apperr.Internal("decrypt mfa secret", err)
	}
	if !auth.VerifyTOTP(plain, code, time.Now()) {
		return apperr.Unauthorized("invalid mfa code")
	}
	return s.Operators.ConfirmMFA(ctx, operatorID, time.Now().UTC())
}

func (s *AppService) VerifyMFA(ctx context.Context, mfaToken, code string) (platformcontrol.TokenPair, platformcontrol.Principal, error) {
	p, use, err := s.JWT.ParseMFAToken(mfaToken)
	if err != nil {
		return platformcontrol.TokenPair{}, platformcontrol.Principal{}, err
	}
	if use != TokenUseMFAChallenge {
		return platformcontrol.TokenPair{}, platformcontrol.Principal{}, apperr.Forbidden("mfa challenge token required")
	}
	code = strings.TrimSpace(code)
	if code == "" {
		return platformcontrol.TokenPair{}, platformcontrol.Principal{}, apperr.Validation("code is required", apperr.FieldIssue{Field: "code", Issue: "required"})
	}
	ok, err := s.verifyEnrolledCode(ctx, p.OperatorID, code)
	if err != nil {
		return platformcontrol.TokenPair{}, platformcontrol.Principal{}, err
	}
	if !ok {
		return platformcontrol.TokenPair{}, platformcontrol.Principal{}, apperr.Unauthorized("invalid mfa code")
	}
	return s.issueSession(ctx, p)
}

func (s *AppService) CompleteEnrollment(ctx context.Context, mfaToken, code string) (platformcontrol.TokenPair, platformcontrol.Principal, error) {
	p, use, err := s.JWT.ParseMFAToken(mfaToken)
	if err != nil {
		return platformcontrol.TokenPair{}, platformcontrol.Principal{}, err
	}
	if use != TokenUseMFAEnroll {
		return platformcontrol.TokenPair{}, platformcontrol.Principal{}, apperr.Forbidden("mfa enroll token required")
	}
	if err := s.ConfirmTOTP(ctx, p.OperatorID, code); err != nil {
		return platformcontrol.TokenPair{}, platformcontrol.Principal{}, err
	}
	p.MFAVerified = true
	return s.issueSession(ctx, p)
}

func (s *AppService) loginDirect(ctx context.Context, p platformcontrol.Principal) (LoginResult, error) {
	tok, pr, err := s.issueSession(ctx, p)
	if err != nil {
		return LoginResult{}, err
	}
	return LoginResult{
		TokenPair:  tok,
		Principal:  pr,
		OperatorID: pr.OperatorID,
		Email:      pr.Email,
		Name:       pr.Name,
	}, nil
}

func (s *AppService) issueSession(ctx context.Context, p platformcontrol.Principal) (platformcontrol.TokenPair, platformcontrol.Principal, error) {
	p.MFAVerified = true
	if s.JWT == nil {
		return platformcontrol.TokenPair{}, platformcontrol.Principal{}, apperr.Internal("jwt unavailable", nil)
	}
	tok, err := s.JWT.Sign(p)
	if err != nil {
		return platformcontrol.TokenPair{}, platformcontrol.Principal{}, err
	}
	raw, exp, err := s.issueRefresh(ctx, p.OperatorID, "", "")
	if err != nil {
		return platformcontrol.TokenPair{}, platformcontrol.Principal{}, err
	}
	tok.RefreshToken = raw
	tok.RefreshExpiresIn = exp
	_ = s.Operators.UpdateLastLogin(ctx, p.OperatorID, time.Now().UTC())
	return tok, p, nil
}

func (s *AppService) issueRefresh(ctx context.Context, operatorID, ip, userAgent string) (string, int, error) {
	if s.Refresh == nil {
		return "", 0, nil
	}
	ttl := s.RefreshTTL
	if ttl <= 0 {
		ttl = platformcontrol.DefaultRefreshTTL
	}
	raw, _, err := s.Refresh.Create(ctx, operatorID, ttl, ip, userAgent)
	if err != nil {
		return "", 0, err
	}
	return raw, int(ttl.Seconds()), nil
}

func (s *AppService) verifyEnrolledCode(ctx context.Context, operatorID, code string) (bool, error) {
	if s.Operators == nil || s.Secrets == nil {
		return false, apperr.Unavailable("mfa is not configured")
	}
	op, err := s.Operators.FindByID(ctx, operatorID)
	if err != nil {
		return false, err
	}
	if !op.MFAEnabled {
		return false, apperr.Forbidden("mfa not enabled")
	}
	plain, err := s.Secrets.Decrypt(op.MFASecret)
	if err != nil {
		return false, apperr.Internal("decrypt mfa secret", err)
	}
	return auth.VerifyTOTP(plain, code, time.Now()), nil
}

func (s *AppService) RefreshSession(ctx context.Context, rawRefresh, ip, userAgent string) (platformcontrol.TokenPair, platformcontrol.Principal, error) {
	if s.Refresh == nil || s.JWT == nil {
		return platformcontrol.TokenPair{}, platformcontrol.Principal{}, apperr.Unavailable("refresh tokens are not configured")
	}
	rec, err := s.Refresh.Consume(ctx, rawRefresh)
	if err != nil {
		return platformcontrol.TokenPair{}, platformcontrol.Principal{}, err
	}
	op, err := s.Operators.FindByID(ctx, rec.OperatorID)
	if err != nil || !strings.EqualFold(strings.TrimSpace(op.Status), platformcontrol.StatusActive) {
		return platformcontrol.TokenPair{}, platformcontrol.Principal{}, apperr.Unauthorized("invalid or expired refresh token")
	}
	p := platformcontrol.Principal{
		OperatorID:  op.ID,
		Email:       op.Email,
		Name:        op.Name,
		Roles:       append([]string(nil), op.Roles...),
		MFAVerified: true,
	}
	tok, err := s.JWT.Sign(p)
	if err != nil {
		return platformcontrol.TokenPair{}, platformcontrol.Principal{}, err
	}
	raw, exp, err := s.issueRefresh(ctx, p.OperatorID, ip, userAgent)
	if err != nil {
		return platformcontrol.TokenPair{}, platformcontrol.Principal{}, err
	}
	tok.RefreshToken = raw
	tok.RefreshExpiresIn = exp
	return tok, p, nil
}

func (s *AppService) Me(ctx context.Context) (platformcontrol.Principal, error) {
	p, ok := platformcontrol.FromContext(ctx)
	if !ok {
		return platformcontrol.Principal{}, apperr.Unauthorized("")
	}
	return p, nil
}

func (s *AppService) Logout(ctx context.Context, accessToken string) error {
	token := strings.TrimSpace(accessToken)
	var operatorID string
	if s.JWT != nil && token != "" {
		if claims, err := s.JWT.ParseClaims(token); err == nil {
			operatorID = claims.Subject
			if s.Denylist != nil && claims.ID != "" {
				exp := time.Now().UTC().Add(s.JWT.TTL)
				if claims.ExpiresAt != nil {
					exp = claims.ExpiresAt.Time
				}
				_ = s.Denylist.Revoke(ctx, claims.ID, exp)
			}
		}
	}
	if operatorID == "" {
		if p, ok := platformcontrol.FromContext(ctx); ok {
			operatorID = p.OperatorID
		}
	}
	if operatorID != "" && s.Refresh != nil {
		_ = s.Refresh.RevokeAllForOperator(ctx, operatorID)
	}
	return nil
}

func (s *AppService) RevokeAll(ctx context.Context) error {
	p, ok := platformcontrol.FromContext(ctx)
	if !ok {
		return apperr.Unauthorized("")
	}
	if s.Refresh != nil {
		if err := s.Refresh.RevokeAllForOperator(ctx, p.OperatorID); err != nil {
			return err
		}
	}
	return nil
}

// ChangePassword updates the caller's password after verifying the current one.
func (s *AppService) ChangePassword(ctx context.Context, currentPassword, newPassword string) error {
	p, ok := platformcontrol.FromContext(ctx)
	if !ok {
		return apperr.Unauthorized("")
	}
	return s.changePasswordForOperator(ctx, p.OperatorID, currentPassword, newPassword, true)
}

// ChangePasswordWithToken completes a forced password reset using a login-scoped change token.
func (s *AppService) ChangePasswordWithToken(ctx context.Context, changeToken, currentPassword, newPassword string) (LoginResult, error) {
	if s.JWT == nil || s.Operators == nil {
		return LoginResult{}, apperr.Unavailable("change password is not configured")
	}
	principal, use, err := s.JWT.ParseMFAToken(changeToken)
	if err != nil {
		return LoginResult{}, err
	}
	if use != TokenUsePasswordChange {
		return LoginResult{}, apperr.Forbidden("password change token required")
	}
	if err := s.changePasswordForOperator(ctx, principal.OperatorID, currentPassword, newPassword, true); err != nil {
		return LoginResult{}, err
	}
	op, err := s.Operators.FindByID(ctx, principal.OperatorID)
	if err != nil {
		return LoginResult{}, err
	}
	p := platformcontrol.Principal{
		OperatorID: op.ID,
		Email:      op.Email,
		Name:       op.Name,
		Roles:      append([]string(nil), op.Roles...),
	}
	if op.MFAEnabled {
		mfaTok, exp, err := s.JWT.SignMFA(p, TokenUseMFAChallenge)
		if err != nil {
			return LoginResult{}, err
		}
		return LoginResult{
			Principal:    p,
			MFARequired:  true,
			MFAToken:     mfaTok,
			MFAExpiresIn: exp,
			OperatorID:   op.ID,
			Email:        op.Email,
			Name:         op.Name,
		}, nil
	}
	mfaTok, exp, err := s.JWT.SignMFA(p, TokenUseMFAEnroll)
	if err != nil {
		return LoginResult{}, err
	}
	return LoginResult{
		Principal:             p,
		MFAEnrollmentRequired: true,
		MFAToken:              mfaTok,
		MFAExpiresIn:          exp,
		OperatorID:            op.ID,
		Email:                 op.Email,
		Name:                  op.Name,
	}, nil
}

func (s *AppService) changePasswordForOperator(ctx context.Context, operatorID, currentPassword, newPassword string, revokeOtherSessions bool) error {
	if s.Operators == nil {
		return apperr.Unavailable("change password is not configured")
	}
	currentPassword = strings.TrimSpace(currentPassword)
	newPassword = strings.TrimSpace(newPassword)
	if currentPassword == "" {
		return apperr.Validation("currentPassword is required", apperr.FieldIssue{Field: "currentPassword", Issue: "required"})
	}
	if err := auth.ValidateNewPassword(newPassword); err != nil {
		return err
	}
	op, err := s.Operators.FindByID(ctx, operatorID)
	if err != nil {
		return err
	}
	if err := bcrypt.CompareHashAndPassword([]byte(op.PasswordHash), []byte(currentPassword)); err != nil {
		return apperr.Unauthorized("current password is incorrect")
	}
	hash, err := auth.HashPassword(newPassword)
	if err != nil {
		return apperr.Internal("hash password", err)
	}
	if err := s.Operators.UpdatePasswordHash(ctx, operatorID, hash, true); err != nil {
		return err
	}
	if revokeOtherSessions && s.Refresh != nil {
		_ = s.Refresh.RevokeAllForOperator(ctx, operatorID)
	}
	return nil
}

// StartMFAReenroll verifies the current TOTP, clears MFA, and returns an enroll token.
func (s *AppService) StartMFAReenroll(ctx context.Context, code string) (string, int, error) {
	if s.JWT == nil || s.Operators == nil {
		return "", 0, apperr.Unavailable("mfa is not configured")
	}
	p, ok := platformcontrol.FromContext(ctx)
	if !ok {
		return "", 0, apperr.Unauthorized("")
	}
	if !p.MFAVerified {
		return "", 0, apperr.Forbidden("mfa verification required")
	}
	code = strings.TrimSpace(code)
	if code == "" {
		return "", 0, apperr.Validation("code is required", apperr.FieldIssue{Field: "code", Issue: "required"})
	}
	okCode, err := s.verifyEnrolledCode(ctx, p.OperatorID, code)
	if err != nil {
		return "", 0, err
	}
	if !okCode {
		return "", 0, apperr.Forbidden("invalid mfa code")
	}
	if err := s.Operators.ResetMFA(ctx, p.OperatorID); err != nil {
		return "", 0, err
	}
	if s.Refresh != nil {
		_ = s.Refresh.RevokeAllForOperator(ctx, p.OperatorID)
	}
	tok, exp, err := s.JWT.SignMFA(p, TokenUseMFAEnroll)
	if err != nil {
		return "", 0, err
	}
	return tok, exp, nil
}

func (s *AppService) MFAEnabled(ctx context.Context, operatorID string) (bool, error) {
	op, err := s.Operators.FindByID(ctx, operatorID)
	if err != nil {
		return false, err
	}
	return op.MFAEnabled, nil
}

// IssueStepUp verifies a TOTP code for an already MFA-verified session and returns a short-lived step-up token.
func (s *AppService) IssueStepUp(ctx context.Context, p platformcontrol.Principal, code string) (token string, expiresIn int, err error) {
	if s.JWT == nil {
		return "", 0, apperr.Internal("jwt unavailable", nil)
	}
	if !p.MFAVerified {
		return "", 0, apperr.Forbidden("mfa verification required")
	}
	code = strings.TrimSpace(code)
	if code == "" {
		return "", 0, apperr.Validation("code is required", apperr.FieldIssue{Field: "code", Issue: "required"})
	}
	ok, err := s.verifyEnrolledCode(ctx, p.OperatorID, code)
	if err != nil {
		return "", 0, err
	}
	if !ok {
		return "", 0, apperr.Forbidden("invalid mfa code")
	}
	tok, exp, err := s.JWT.SignMFA(p, TokenUseMFAStepUp)
	if err != nil {
		return "", 0, err
	}
	return tok, exp, nil
}

// ValidateStepUpToken checks that raw is a step-up token for the given operator.
func (s *AppService) ValidateStepUpToken(raw string, operatorID string) error {
	if s == nil || s.JWT == nil {
		return apperr.Forbidden("mfa step-up required")
	}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return apperr.Forbidden("mfa step-up required")
	}
	p, use, err := s.JWT.ParseMFAToken(raw)
	if err != nil {
		return apperr.Forbidden("mfa step-up required")
	}
	if use != TokenUseMFAStepUp {
		return apperr.Forbidden("mfa step-up required")
	}
	if p.OperatorID == "" || p.OperatorID != operatorID {
		return apperr.Forbidden("mfa step-up required")
	}
	return nil
}

func otpAuthURI(secret, accountEmail string) string {
	label := url.PathEscape(totpIssuerName + ":" + strings.TrimSpace(accountEmail))
	q := url.Values{}
	q.Set("secret", secret)
	q.Set("issuer", totpIssuerName)
	return "otpauth://totp/" + label + "?" + q.Encode()
}
