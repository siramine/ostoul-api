package auth

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"golang.org/x/crypto/bcrypt"
)

// Principal is the authenticated actor for a request.
type Principal struct {
	UserID   string   `json:"userId"`
	TenantID string   `json:"tenantId"`
	Email    string   `json:"email"`
	Name     string   `json:"name,omitempty"`
	Roles    []string `json:"roles"`
	DriverID string   `json:"driverId,omitempty"`
	// BreakGlassGrantID is set when a tenant-scoped elevation grant is active (COMP-12).
	BreakGlassGrantID string `json:"breakGlassGrantId,omitempty"`
}

type ctxKey struct{}

func WithPrincipal(ctx context.Context, p Principal) context.Context {
	return context.WithValue(ctx, ctxKey{}, p)
}

func FromContext(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(ctxKey{}).(Principal)
	return p, ok
}

// Authenticator validates credentials / tokens.
type Authenticator interface {
	Authenticate(ctx context.Context, token string) (Principal, error)
}

// UserLookup loads users for login / membership checks.
type UserLookup interface {
	FindByEmail(ctx context.Context, email string) (UserRecord, error)
	HasMembership(ctx context.Context, userID, tenantID string) (role string, ok bool, err error)
	PrimaryMembership(ctx context.Context, userID string) (tenantID, role string, err error)
	ListOrgs(ctx context.Context, userID string) ([]Org, error)
}

// Org is a tenant the authenticated user can access.
type Org struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Plan         string `json:"plan,omitempty"`
	Role         string `json:"role,omitempty"`
	HQ           string `json:"hq,omitempty"`
	Currency     string `json:"currency,omitempty"`
	ReportHeader string `json:"reportHeader,omitempty"`
	ReportFooter string `json:"reportFooter,omitempty"`
	HasLogo      bool   `json:"hasLogo,omitempty"`
	MFARequired  bool   `json:"mfaRequired,omitempty"`
	// LogoKey is storage-internal; omitted from JSON responses.
	LogoKey string `json:"-"`
}

// OrgUpdate is a partial organization profile write.
type OrgUpdate struct {
	Name string
	// ApplyBranding updates report header/footer when true (caller enforces entitlement).
	ApplyBranding bool
	ReportHeader  string
	ReportFooter  string
	// Currency, when non-empty, updates the tenant default ISO 4217 code.
	Currency string
	// MFARequired, when non-nil, updates tenants.mfa_required (Admin policy).
	MFARequired *bool
}

// OrgProfile loads and updates the current organization's profile fields.
type OrgProfile interface {
	GetOrg(ctx context.Context, tenantID string) (Org, error)
	UpdateOrg(ctx context.Context, tenantID string, in OrgUpdate) (Org, error)
	SetLogoKey(ctx context.Context, tenantID, key string) (Org, error)
}

// SSOUserProvisioner creates a local user + membership on first SSO login (JIT).
type SSOUserProvisioner interface {
	ProvisionSSOUser(ctx context.Context, tenantID, email, name, role string) (UserRecord, error)
}

// EntitlementGate checks commercial entitlements (e.g. SSO / Enterprise).
type EntitlementGate interface {
	Require(ctx context.Context, tenantID, entitlement string) error
}

// Auditor records security/admin events.
type Auditor interface {
	Audit(ctx context.Context, tenantID, actor, action, entity string) error
}

// TokenDenylist invalidates JWTs before expiry (logout / revoke-all).
type TokenDenylist interface {
	IsRevoked(ctx context.Context, jti, userID string, issuedAt time.Time) (bool, error)
	Revoke(ctx context.Context, jti, userID string, expiresAt time.Time) error
	RevokeAllForUser(ctx context.Context, userID string, before time.Time) error
}

type UserRecord struct {
	ID            string
	Email         string
	Name          string
	PasswordHash  string
	Status        string
	DriverID      string
	EmailVerified bool
}

type TokenPair struct {
	AccessToken      string `json:"accessToken"`
	TokenType        string `json:"tokenType"`
	ExpiresIn        int    `json:"expiresIn"`
	RefreshToken     string `json:"refreshToken,omitempty"`
	RefreshExpiresIn int    `json:"refreshExpiresIn,omitempty"`
}

type Service interface {
	Login(ctx context.Context, email, password string) (TokenPair, Principal, error)
	RefreshSession(ctx context.Context, rawRefresh string) (TokenPair, Principal, error)
	Me(ctx context.Context) (Principal, error)
	Logout(ctx context.Context, accessToken string) error
	RevokeAll(ctx context.Context) error
}

type Claims struct {
	TenantID   string   `json:"tenant_id"`
	Email      string   `json:"email"`
	Name       string   `json:"name,omitempty"`
	Roles      []string `json:"roles"`
	DriverID   string   `json:"driver_id,omitempty"`
	GuardianID string   `json:"guardian_id,omitempty"`
	// TokenUse marks intermediate MFA JWTs (rejected by Authenticate).
	TokenUse string `json:"token_use,omitempty"`
	jwt.RegisteredClaims
}

type JWTManager struct {
	Secret   []byte
	TTL      time.Duration
	Denylist TokenDenylist
}

func NewJWTManager(secret string, ttl time.Duration) *JWTManager {
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}
	return &JWTManager{Secret: []byte(secret), TTL: ttl}
}

func newJTI() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func (m *JWTManager) Sign(p Principal) (TokenPair, error) {
	now := time.Now()
	claims := Claims{
		TenantID: p.TenantID,
		Email:    p.Email,
		Name:     p.Name,
		Roles:    p.Roles,
		DriverID: p.DriverID,
		RegisteredClaims: jwt.RegisteredClaims{
			ID:        newJTI(),
			Subject:   p.UserID,
			Audience:  jwt.ClaimStrings{AudienceOstoul},
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(m.TTL)),
			Issuer:    "ostoul",
		},
	}
	t := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := t.SignedString(m.Secret)
	if err != nil {
		return TokenPair{}, err
	}
	return TokenPair{AccessToken: signed, TokenType: "Bearer", ExpiresIn: int(m.TTL.Seconds())}, nil
}

// SignParent issues a school parent / guardian access JWT (aud=school_parent).
func (m *JWTManager) SignParent(p Principal) (TokenPair, error) {
	now := time.Now()
	guardianID := p.UserID
	claims := Claims{
		TenantID:   p.TenantID,
		Email:      p.Email,
		Name:       p.Name,
		Roles:      []string{RoleSchoolParent},
		GuardianID: guardianID,
		RegisteredClaims: jwt.RegisteredClaims{
			ID:        newJTI(),
			Subject:   guardianID,
			Audience:  jwt.ClaimStrings{AudienceSchoolParent},
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(m.TTL)),
			Issuer:    "ostoul",
		},
	}
	t := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := t.SignedString(m.Secret)
	if err != nil {
		return TokenPair{}, err
	}
	return TokenPair{AccessToken: signed, TokenType: "Bearer", ExpiresIn: int(m.TTL.Seconds())}, nil
}

func (m *JWTManager) Authenticate(ctx context.Context, token string) (Principal, error) {
	if token == "" {
		return Principal{}, apperr.Unauthorized("")
	}
	parsed, err := jwt.ParseWithClaims(token, &Claims{}, func(t *jwt.Token) (any, error) {
		if t.Method != jwt.SigningMethodHS256 {
			return nil, apperr.Unauthorized("unexpected signing method")
		}
		return m.Secret, nil
	})
	if err != nil || !parsed.Valid {
		return Principal{}, apperr.Unauthorized("invalid token")
	}
	claims, ok := parsed.Claims.(*Claims)
	if !ok {
		return Principal{}, apperr.Unauthorized("invalid claims")
	}
	if strings.TrimSpace(claims.TokenUse) != "" || claimsHasAudience(claims, AudienceOstoulMFA) {
		return Principal{}, apperr.Unauthorized("mfa challenge token")
	}
	var iat time.Time
	if claims.IssuedAt != nil {
		iat = claims.IssuedAt.Time
	}
	if m.Denylist != nil {
		revoked, err := m.Denylist.IsRevoked(ctx, claims.ID, claims.Subject, iat)
		if err != nil {
			return Principal{}, apperr.Internal("token denylist check failed", err)
		}
		if revoked {
			return Principal{}, apperr.Unauthorized("token revoked")
		}
	}
	roles := claims.Roles
	if claimsHasAudience(claims, AudienceSchoolParent) {
		roles = []string{RoleSchoolParent}
	} else if !claimsHasAudience(claims, AudienceOstoul) {
		return Principal{}, apperr.Unauthorized("invalid token audience")
	}
	return Principal{
		UserID:   claims.Subject,
		TenantID: claims.TenantID,
		Email:    claims.Email,
		Name:     claims.Name,
		Roles:    roles,
		DriverID: claims.DriverID,
	}, nil
}

func claimsHasAudience(claims *Claims, aud string) bool {
	if claims == nil {
		return false
	}
	for _, a := range claims.Audience {
		if a == aud {
			return true
		}
	}
	if claims.GuardianID != "" && aud == AudienceSchoolParent {
		return true
	}
	return false
}

// ParseClaims returns claims for a valid local JWT without denylist checks (logout helpers).
func (m *JWTManager) ParseClaims(token string) (*Claims, error) {
	if m == nil || token == "" {
		return nil, apperr.Unauthorized("")
	}
	parsed, err := jwt.ParseWithClaims(token, &Claims{}, func(t *jwt.Token) (any, error) {
		if t.Method != jwt.SigningMethodHS256 {
			return nil, apperr.Unauthorized("unexpected signing method")
		}
		return m.Secret, nil
	})
	if err != nil || !parsed.Valid {
		return nil, apperr.Unauthorized("invalid token")
	}
	claims, ok := parsed.Claims.(*Claims)
	if !ok {
		return nil, apperr.Unauthorized("invalid claims")
	}
	return claims, nil
}

type AppService struct {
	Users             UserLookup
	Passwords         PasswordStore
	JWT               *JWTManager
	Authn             Authenticator
	Denylist          TokenDenylist
	Refresh           RefreshStore
	RefreshTTL        time.Duration
	GuardianLookup    GuardianLookup
	MFA               MFAStore
	Secrets           SecretBox
	RequireSecretsKey bool
	MFAChallengeTTL   time.Duration
}

// SecretBox encrypts MFA secrets at rest (OSTOUL_SECRETS_KEY).
type SecretBox interface {
	Encrypt(plaintext string) string
	Decrypt(ciphertext string) (string, error)
	HasKey() bool
}

func (s *AppService) Login(ctx context.Context, email, password string) (TokenPair, Principal, error) {
	res, err := s.LoginWithMFA(ctx, email, password)
	if err != nil {
		return TokenPair{}, Principal{}, err
	}
	if res.MFARequired || res.MFAEnrollmentRequired {
		return TokenPair{}, Principal{}, apperr.Forbidden("mfa required")
	}
	return res.TokenPair, res.Principal, nil
}

func (s *AppService) Me(ctx context.Context) (Principal, error) {
	p, ok := FromContext(ctx)
	if !ok {
		return Principal{}, apperr.Unauthorized("")
	}
	return p, nil
}

func (s *AppService) Logout(ctx context.Context, accessToken string) error {
	token := strings.TrimSpace(accessToken)
	var subject string
	if s.JWT != nil && token != "" {
		if claims, err := s.JWT.ParseClaims(token); err == nil {
			subject = claims.Subject
			if dl := s.denylist(); dl != nil && claims.ID != "" {
				exp := time.Now().UTC().Add(s.JWT.TTL)
				if claims.ExpiresAt != nil {
					exp = claims.ExpiresAt.Time
				}
				_ = dl.Revoke(ctx, claims.ID, claims.Subject, exp)
			}
		}
	}
	if subject == "" {
		if p, ok := FromContext(ctx); ok {
			subject = p.UserID
		}
	}
	if s.Refresh != nil && subject != "" {
		_ = s.Refresh.RevokeAllForSubject(ctx, RefreshSubjectUser, subject)
	}
	return nil
}

func (s *AppService) RevokeAll(ctx context.Context) error {
	p, ok := FromContext(ctx)
	if !ok || p.UserID == "" {
		return apperr.Unauthorized("")
	}
	if dl := s.denylist(); dl != nil {
		if err := dl.RevokeAllForUser(ctx, p.UserID, time.Now().UTC()); err != nil {
			return err
		}
	}
	if s.Refresh != nil {
		_ = s.Refresh.RevokeAllForSubject(ctx, RefreshSubjectUser, p.UserID)
	}
	return nil
}

func (s *AppService) denylist() TokenDenylist {
	if s.Denylist != nil {
		return s.Denylist
	}
	if s.JWT != nil {
		return s.JWT.Denylist
	}
	return nil
}

// Composite tries authenticators in order.
type Composite struct {
	Authns []Authenticator
}

func (c Composite) Authenticate(ctx context.Context, token string) (Principal, error) {
	var last error
	for _, a := range c.Authns {
		if a == nil {
			continue
		}
		p, err := a.Authenticate(ctx, token)
		if err == nil {
			return p, nil
		}
		last = err
	}
	if last == nil {
		last = apperr.Unauthorized("")
	}
	return Principal{}, last
}

// HashPassword is a helper for tests/seeds.
func HashPassword(pw string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
	return string(b), err
}

func IsUnauthorized(err error) bool {
	var ae *apperr.Error
	return errors.As(err, &ae) && ae.Code == apperr.CodeUnauthorized
}

func IsForbidden(err error) bool {
	var ae *apperr.Error
	return errors.As(err, &ae) && ae.Code == apperr.CodeForbidden
}
