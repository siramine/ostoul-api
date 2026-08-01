package auth

import (
	"context"
	"errors"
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
	ID   string `json:"id"`
	Name string `json:"name"`
	Plan string `json:"plan,omitempty"`
	Role string `json:"role,omitempty"`
	HQ   string `json:"hq,omitempty"`
}

type UserRecord struct {
	ID           string
	Email        string
	Name         string
	PasswordHash string
	Status       string
	DriverID     string
}

type TokenPair struct {
	AccessToken string `json:"accessToken"`
	TokenType   string `json:"tokenType"`
	ExpiresIn   int    `json:"expiresIn"`
}

type Service interface {
	Login(ctx context.Context, email, password string) (TokenPair, Principal, error)
	Me(ctx context.Context) (Principal, error)
	Logout(ctx context.Context) error
}

type Claims struct {
	TenantID string   `json:"tenant_id"`
	Email    string   `json:"email"`
	Name     string   `json:"name,omitempty"`
	Roles    []string `json:"roles"`
	DriverID string   `json:"driver_id,omitempty"`
	jwt.RegisteredClaims
}

type JWTManager struct {
	Secret []byte
	TTL    time.Duration
}

func NewJWTManager(secret string, ttl time.Duration) *JWTManager {
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}
	return &JWTManager{Secret: []byte(secret), TTL: ttl}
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
			Subject:   p.UserID,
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

func (m *JWTManager) Authenticate(_ context.Context, token string) (Principal, error) {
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
	return Principal{
		UserID:   claims.Subject,
		TenantID: claims.TenantID,
		Email:    claims.Email,
		Name:     claims.Name,
		Roles:    claims.Roles,
		DriverID: claims.DriverID,
	}, nil
}

type AppService struct {
	Users  UserLookup
	JWT    *JWTManager
	Authn  Authenticator
}

func (s *AppService) Login(ctx context.Context, email, password string) (TokenPair, Principal, error) {
	if s.Users == nil {
		return TokenPair{}, Principal{}, apperr.Unauthorized("user store unavailable")
	}
	u, err := s.Users.FindByEmail(ctx, email)
	if err != nil {
		return TokenPair{}, Principal{}, apperr.Unauthorized("invalid credentials")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)); err != nil {
		return TokenPair{}, Principal{}, apperr.Unauthorized("invalid credentials")
	}
	tenantID, role, err := s.Users.PrimaryMembership(ctx, u.ID)
	if err != nil || tenantID == "" {
		return TokenPair{}, Principal{}, apperr.Forbidden("no organization membership")
	}
	p := Principal{
		UserID:   u.ID,
		TenantID: tenantID,
		Email:    u.Email,
		Name:     u.Name,
		Roles:    []string{NormalizeRole(role)},
		DriverID: u.DriverID,
	}
	tok, err := s.JWT.Sign(p)
	return tok, p, err
}

func (s *AppService) Me(ctx context.Context) (Principal, error) {
	p, ok := FromContext(ctx)
	if !ok {
		return Principal{}, apperr.Unauthorized("")
	}
	return p, nil
}

func (s *AppService) Logout(context.Context) error { return nil }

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
