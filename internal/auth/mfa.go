package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"golang.org/x/crypto/bcrypt"
)

const (
	AudienceOstoulMFA = "ostoul_mfa"

	TokenUseMFAChallenge = "mfa_challenge"
	TokenUseMFAEnroll    = "mfa_enroll"

	DefaultMFAChallengeTTL = 5 * time.Minute
	backupCodeCount        = 10
)

// MFARecord is the user_mfa persistence shape.
type MFARecord struct {
	UserID          string
	SecretEncrypted string
	EnabledAt       *time.Time
	BackupCodesHash []string
	UpdatedAt       time.Time
}

// MFAStore persists TOTP enrollment (source of truth — not org_users.mfa).
type MFAStore interface {
	Get(ctx context.Context, userID string) (MFARecord, error)
	UpsertPending(ctx context.Context, userID, secretEncrypted string) error
	Confirm(ctx context.Context, userID string, backupHashes []string, enabledAt time.Time) error
	Disable(ctx context.Context, userID string) error
	ReplaceBackupHashes(ctx context.Context, userID string, hashes []string) error
	SetOrgUserMFACache(ctx context.Context, userID string, enabled bool) error
	TenantMFARequired(ctx context.Context, tenantID string) (bool, error)
}

// LoginResult is either a full session or an MFA intermediate step.
type LoginResult struct {
	TokenPair
	Principal
	MFARequired           bool
	MFAEnrollmentRequired bool
	MFAToken              string
	MFAExpiresIn          int
}

// LoginWithMFA performs password login and returns a session or MFA intermediate.
func (s *AppService) LoginWithMFA(ctx context.Context, email, password string) (LoginResult, error) {
	if s.Users == nil {
		return LoginResult{}, apperr.Unauthorized("user store unavailable")
	}
	u, err := s.Users.FindByEmail(ctx, email)
	if err != nil {
		return LoginResult{}, apperr.Unauthorized("invalid credentials")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)); err != nil {
		return LoginResult{}, apperr.Unauthorized("invalid credentials")
	}
	if !strings.EqualFold(strings.TrimSpace(u.Status), "active") {
		return LoginResult{}, apperr.Unauthorized("invalid credentials")
	}
	if !u.EmailVerified {
		return LoginResult{}, apperr.Forbidden("email not verified")
	}
	tenantID, role, err := s.Users.PrimaryMembership(ctx, u.ID)
	if err != nil || tenantID == "" {
		return LoginResult{}, apperr.Forbidden("no organization membership")
	}
	p := Principal{
		UserID:   u.ID,
		TenantID: tenantID,
		Email:    u.Email,
		Name:     u.Name,
		Roles:    []string{NormalizeRole(role)},
		DriverID: u.DriverID,
	}

	enabled, err := s.mfaEnabled(ctx, u.ID)
	if err != nil {
		return LoginResult{}, err
	}
	if enabled {
		mfaTok, exp, err := s.signMFAToken(p, TokenUseMFAChallenge)
		if err != nil {
			return LoginResult{}, err
		}
		return LoginResult{
			Principal:    p,
			MFARequired:  true,
			MFAToken:     mfaTok,
			MFAExpiresIn: exp,
		}, nil
	}

	required, err := s.tenantMFARequired(ctx, tenantID)
	if err != nil {
		return LoginResult{}, err
	}
	if required {
		mfaTok, exp, err := s.signMFAToken(p, TokenUseMFAEnroll)
		if err != nil {
			return LoginResult{}, err
		}
		return LoginResult{
			Principal:             p,
			MFAEnrollmentRequired: true,
			MFAToken:              mfaTok,
			MFAExpiresIn:          exp,
		}, nil
	}

	tok, err := s.JWT.Sign(p)
	if err != nil {
		return LoginResult{}, err
	}
	raw, exp, err := s.IssueRefresh(ctx, tenantID, RefreshSubjectUser, u.ID, nil)
	if err != nil {
		return LoginResult{}, err
	}
	tok.RefreshToken = raw
	tok.RefreshExpiresIn = exp
	return LoginResult{TokenPair: tok, Principal: p}, nil
}

func (s *AppService) mfaEnabled(ctx context.Context, userID string) (bool, error) {
	if s.MFA == nil {
		return false, nil
	}
	rec, err := s.MFA.Get(ctx, userID)
	if err != nil {
		if apperr.IsNotFound(err) {
			return false, nil
		}
		return false, err
	}
	return rec.EnabledAt != nil, nil
}

func (s *AppService) tenantMFARequired(ctx context.Context, tenantID string) (bool, error) {
	if s.MFA == nil {
		return false, nil
	}
	return s.MFA.TenantMFARequired(ctx, tenantID)
}

func (s *AppService) signMFAToken(p Principal, tokenUse string) (string, int, error) {
	if s.JWT == nil {
		return "", 0, apperr.Internal("jwt unavailable", nil)
	}
	ttl := s.MFAChallengeTTL
	if ttl <= 0 {
		ttl = DefaultMFAChallengeTTL
	}
	now := time.Now()
	claims := Claims{
		TenantID: p.TenantID,
		Email:    p.Email,
		Name:     p.Name,
		Roles:    p.Roles,
		DriverID: p.DriverID,
		TokenUse: tokenUse,
		RegisteredClaims: jwt.RegisteredClaims{
			ID:        newJTI(),
			Subject:   p.UserID,
			Audience:  jwt.ClaimStrings{AudienceOstoulMFA},
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
			Issuer:    "ostoul",
		},
	}
	t := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := t.SignedString(s.JWT.Secret)
	if err != nil {
		return "", 0, err
	}
	return signed, int(ttl.Seconds()), nil
}

// ParseMFAToken validates an intermediate MFA JWT and returns the principal + token_use.
func (s *AppService) ParseMFAToken(raw string) (Principal, string, error) {
	if s == nil || s.JWT == nil || strings.TrimSpace(raw) == "" {
		return Principal{}, "", apperr.Unauthorized("invalid mfa token")
	}
	parsed, err := jwt.ParseWithClaims(raw, &Claims{}, func(t *jwt.Token) (any, error) {
		if t.Method != jwt.SigningMethodHS256 {
			return nil, apperr.Unauthorized("unexpected signing method")
		}
		return s.JWT.Secret, nil
	})
	if err != nil || !parsed.Valid {
		return Principal{}, "", apperr.Unauthorized("invalid mfa token")
	}
	claims, ok := parsed.Claims.(*Claims)
	if !ok {
		return Principal{}, "", apperr.Unauthorized("invalid mfa token")
	}
	if !claimsHasAudience(claims, AudienceOstoulMFA) {
		return Principal{}, "", apperr.Unauthorized("invalid mfa token")
	}
	use := strings.TrimSpace(claims.TokenUse)
	if use != TokenUseMFAChallenge && use != TokenUseMFAEnroll {
		return Principal{}, "", apperr.Unauthorized("invalid mfa token")
	}
	return Principal{
		UserID:   claims.Subject,
		TenantID: claims.TenantID,
		Email:    claims.Email,
		Name:     claims.Name,
		Roles:    claims.Roles,
		DriverID: claims.DriverID,
	}, use, nil
}

// MFASetupResult is returned from TOTP setup.
type MFASetupResult struct {
	Secret     string `json:"secret"`
	OTPAuthURI string `json:"otpauthUri"`
}

// SetupTOTP creates or replaces a pending MFA secret for the user.
func (s *AppService) SetupTOTP(ctx context.Context, userID, email string) (MFASetupResult, error) {
	if s.MFA == nil || s.Secrets == nil {
		return MFASetupResult{}, apperr.Unavailable("mfa is not configured")
	}
	if s.RequireSecretsKey && !s.Secrets.HasKey() {
		return MFASetupResult{}, apperr.Unavailable("mfa requires OSTOUL_SECRETS_KEY")
	}
	enabled, err := s.mfaEnabled(ctx, userID)
	if err != nil {
		return MFASetupResult{}, err
	}
	if enabled {
		return MFASetupResult{}, apperr.Conflict("mfa already enabled")
	}
	secret, err := GenerateTOTPSecret()
	if err != nil {
		return MFASetupResult{}, apperr.Internal("generate totp secret", err)
	}
	enc := s.Secrets.Encrypt(secret)
	if s.RequireSecretsKey && !strings.HasPrefix(enc, "enc:v1:") {
		return MFASetupResult{}, apperr.Unavailable("mfa requires OSTOUL_SECRETS_KEY")
	}
	if err := s.MFA.UpsertPending(ctx, userID, enc); err != nil {
		return MFASetupResult{}, err
	}
	return MFASetupResult{Secret: secret, OTPAuthURI: OTPAuthURI(secret, email)}, nil
}

// ConfirmTOTP enables MFA after a valid first code; returns plaintext backup codes once.
func (s *AppService) ConfirmTOTP(ctx context.Context, userID, code string) ([]string, error) {
	if s.MFA == nil || s.Secrets == nil {
		return nil, apperr.Unavailable("mfa is not configured")
	}
	rec, err := s.MFA.Get(ctx, userID)
	if err != nil {
		return nil, err
	}
	if rec.EnabledAt != nil {
		return nil, apperr.Conflict("mfa already enabled")
	}
	plain, err := s.Secrets.Decrypt(rec.SecretEncrypted)
	if err != nil {
		return nil, apperr.Internal("decrypt mfa secret", err)
	}
	if !VerifyTOTP(plain, code, time.Now()) {
		return nil, apperr.Unauthorized("invalid mfa code")
	}
	codes, hashes, err := generateBackupCodes(backupCodeCount)
	if err != nil {
		return nil, apperr.Internal("generate backup codes", err)
	}
	now := time.Now().UTC()
	if err := s.MFA.Confirm(ctx, userID, hashes, now); err != nil {
		return nil, err
	}
	_ = s.MFA.SetOrgUserMFACache(ctx, userID, true)
	return codes, nil
}

// DisableTOTP turns MFA off after password or backup-code proof.
func (s *AppService) DisableTOTP(ctx context.Context, userID, password, backupCode string) error {
	if s.MFA == nil {
		return apperr.Unavailable("mfa is not configured")
	}
	enabled, err := s.mfaEnabled(ctx, userID)
	if err != nil {
		return err
	}
	if !enabled {
		return apperr.NotFound("mfa")
	}
	password = strings.TrimSpace(password)
	backupCode = strings.TrimSpace(backupCode)
	if password == "" && backupCode == "" {
		return apperr.Validation("password or backupCode is required")
	}
	if password != "" {
		if s.Passwords == nil {
			return apperr.Unavailable("password store unavailable")
		}
		u, err := s.Passwords.FindByID(ctx, userID)
		if err != nil {
			return err
		}
		if err := bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)); err != nil {
			return apperr.Unauthorized("invalid credentials")
		}
	} else if _, err := s.consumeBackupCode(ctx, userID, backupCode); err != nil {
		return err
	}
	if err := s.MFA.Disable(ctx, userID); err != nil {
		return err
	}
	_ = s.MFA.SetOrgUserMFACache(ctx, userID, false)
	return nil
}

// VerifyMFAChallenge exchanges an MFA challenge token + code for a full session.
func (s *AppService) VerifyMFAChallenge(ctx context.Context, mfaToken, code string) (TokenPair, Principal, error) {
	p, use, err := s.ParseMFAToken(mfaToken)
	if err != nil {
		return TokenPair{}, Principal{}, err
	}
	if use != TokenUseMFAChallenge {
		return TokenPair{}, Principal{}, apperr.Forbidden("mfa challenge token required")
	}
	code = strings.TrimSpace(code)
	if code == "" {
		return TokenPair{}, Principal{}, apperr.Validation("code is required", apperr.FieldIssue{Field: "code", Issue: "required"})
	}
	ok, err := s.verifyEnrolledCode(ctx, p.UserID, code)
	if err != nil {
		return TokenPair{}, Principal{}, err
	}
	if !ok {
		return TokenPair{}, Principal{}, apperr.Unauthorized("invalid mfa code")
	}
	tok, err := s.JWT.Sign(p)
	if err != nil {
		return TokenPair{}, Principal{}, err
	}
	raw, exp, err := s.IssueRefresh(ctx, p.TenantID, RefreshSubjectUser, p.UserID, nil)
	if err != nil {
		return TokenPair{}, Principal{}, err
	}
	tok.RefreshToken = raw
	tok.RefreshExpiresIn = exp
	return tok, p, nil
}

// IssueSessionForPrincipal issues access + refresh for an already-authenticated principal.
func (s *AppService) IssueSessionForPrincipal(ctx context.Context, p Principal) (TokenPair, error) {
	tok, err := s.JWT.Sign(p)
	if err != nil {
		return TokenPair{}, err
	}
	raw, exp, err := s.IssueRefresh(ctx, p.TenantID, RefreshSubjectUser, p.UserID, nil)
	if err != nil {
		return TokenPair{}, err
	}
	tok.RefreshToken = raw
	tok.RefreshExpiresIn = exp
	return tok, nil
}

func (s *AppService) verifyEnrolledCode(ctx context.Context, userID, code string) (bool, error) {
	if s.MFA == nil || s.Secrets == nil {
		return false, apperr.Unavailable("mfa is not configured")
	}
	rec, err := s.MFA.Get(ctx, userID)
	if err != nil {
		return false, err
	}
	if rec.EnabledAt == nil {
		return false, apperr.Forbidden("mfa not enabled")
	}
	if looksLikeTOTP(code) {
		plain, err := s.Secrets.Decrypt(rec.SecretEncrypted)
		if err != nil {
			return false, apperr.Internal("decrypt mfa secret", err)
		}
		if VerifyTOTP(plain, code, time.Now()) {
			return true, nil
		}
	}
	used, err := s.consumeBackupCode(ctx, userID, code)
	if err != nil {
		if IsUnauthorized(err) {
			return false, nil
		}
		return false, err
	}
	return used, nil
}

func (s *AppService) consumeBackupCode(ctx context.Context, userID, raw string) (bool, error) {
	rec, err := s.MFA.Get(ctx, userID)
	if err != nil {
		return false, err
	}
	norm := normalizeBackupCode(raw)
	if norm == "" {
		return false, apperr.Unauthorized("invalid mfa code")
	}
	want := HashToken(norm)
	kept := make([]string, 0, len(rec.BackupCodesHash))
	matched := false
	for _, h := range rec.BackupCodesHash {
		if !matched && subtle.ConstantTimeCompare([]byte(h), []byte(want)) == 1 {
			matched = true
			continue
		}
		kept = append(kept, h)
	}
	if !matched {
		return false, apperr.Unauthorized("invalid mfa code")
	}
	if err := s.MFA.ReplaceBackupHashes(ctx, userID, kept); err != nil {
		return false, err
	}
	return true, nil
}

func looksLikeTOTP(code string) bool {
	code = strings.TrimSpace(code)
	if len(code) != totpDigits {
		return false
	}
	for _, ch := range code {
		if ch < '0' || ch > '9' {
			return false
		}
	}
	return true
}

func generateBackupCodes(n int) (plain []string, hashes []string, err error) {
	plain = make([]string, 0, n)
	hashes = make([]string, 0, n)
	for i := 0; i < n; i++ {
		var b [4]byte
		if _, err = rand.Read(b[:]); err != nil {
			return nil, nil, err
		}
		hexStr := hex.EncodeToString(b[:])
		code := strings.ToUpper(hexStr[:4] + "-" + hexStr[4:])
		plain = append(plain, code)
		hashes = append(hashes, HashToken(normalizeBackupCode(code)))
	}
	return plain, hashes, nil
}

func normalizeBackupCode(s string) string {
	s = strings.ToUpper(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, "-", "")
	s = strings.ReplaceAll(s, " ", "")
	if len(s) != 8 {
		return ""
	}
	for _, ch := range s {
		if (ch < '0' || ch > '9') && (ch < 'A' || ch > 'F') {
			return ""
		}
	}
	return s[:4] + "-" + s[4:]
}

// MFAEnabled reports whether the user has completed TOTP enrollment.
func (s *AppService) MFAEnabled(ctx context.Context, userID string) (bool, error) {
	return s.mfaEnabled(ctx, userID)
}
