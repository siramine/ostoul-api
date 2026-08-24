package auth

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/ostoul/ostoul-api/internal/platformcontrol"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

const (
	TokenUseMFAChallenge   = "mfa_challenge"
	TokenUseMFAEnroll      = "mfa_enroll"
	TokenUseMFAStepUp      = "mfa_step_up"
	TokenUsePasswordChange = "password_change"

	DefaultMFAChallengeTTL = 5 * time.Minute
	DefaultMFAStepUpTTL    = 5 * time.Minute

	// HeaderMFAStepUp is required on high-risk platform mutations.
	HeaderMFAStepUp = "X-Ostoul-Mfa-Step-Up"
)

// Claims are platform operator JWT claims (no tenant_id).
type Claims struct {
	Email       string   `json:"email"`
	Name        string   `json:"name"`
	Roles       []string `json:"roles"`
	MFAVerified bool     `json:"mfa_verified"`
	TokenUse    string   `json:"token_use,omitempty"`
	jwt.RegisteredClaims
}

// JWTManager signs and validates platform access / MFA intermediate tokens.
type JWTManager struct {
	Secret   []byte
	TTL      time.Duration
	Denylist TokenDenylist
}

func NewJWTManager(secret string, ttl time.Duration) *JWTManager {
	if ttl <= 0 {
		ttl = platformcontrol.DefaultAccessTTL
	}
	return &JWTManager{Secret: []byte(secret), TTL: ttl}
}

func newJTI() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func (m *JWTManager) Sign(p platformcontrol.Principal) (platformcontrol.TokenPair, error) {
	now := time.Now()
	roles := append([]string(nil), p.Roles...)
	claims := Claims{
		Email:       p.Email,
		Name:        p.Name,
		Roles:       roles,
		MFAVerified: p.MFAVerified,
		RegisteredClaims: jwt.RegisteredClaims{
			ID:        newJTI(),
			Subject:   p.OperatorID,
			Audience:  jwt.ClaimStrings{platformcontrol.AudiencePlatform},
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(m.TTL)),
			Issuer:    "ostoul",
		},
	}
	t := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := t.SignedString(m.Secret)
	if err != nil {
		return platformcontrol.TokenPair{}, err
	}
	return platformcontrol.TokenPair{
		AccessToken: signed,
		TokenType:   "Bearer",
		ExpiresIn:   int(m.TTL.Seconds()),
	}, nil
}

func (m *JWTManager) SignMFA(p platformcontrol.Principal, tokenUse string) (string, int, error) {
	ttl := DefaultMFAChallengeTTL
	if tokenUse == TokenUseMFAStepUp {
		ttl = DefaultMFAStepUpTTL
	}
	now := time.Now()
	roles := append([]string(nil), p.Roles...)
	claims := Claims{
		Email:    p.Email,
		Name:     p.Name,
		Roles:    roles,
		TokenUse: tokenUse,
		RegisteredClaims: jwt.RegisteredClaims{
			ID:        newJTI(),
			Subject:   p.OperatorID,
			Audience:  jwt.ClaimStrings{platformcontrol.AudiencePlatformMFA},
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
			Issuer:    "ostoul",
		},
	}
	t := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := t.SignedString(m.Secret)
	if err != nil {
		return "", 0, err
	}
	return signed, int(ttl.Seconds()), nil
}

func (m *JWTManager) Authenticate(ctx context.Context, token string) (platformcontrol.Principal, error) {
	if token == "" {
		return platformcontrol.Principal{}, apperr.Unauthorized("")
	}
	parsed, err := jwt.ParseWithClaims(token, &Claims{}, func(t *jwt.Token) (any, error) {
		if t.Method != jwt.SigningMethodHS256 {
			return nil, apperr.Unauthorized("unexpected signing method")
		}
		return m.Secret, nil
	})
	if err != nil || !parsed.Valid {
		return platformcontrol.Principal{}, apperr.Unauthorized("invalid token")
	}
	claims, ok := parsed.Claims.(*Claims)
	if !ok {
		return platformcontrol.Principal{}, apperr.Unauthorized("invalid claims")
	}
	if strings.TrimSpace(claims.TokenUse) != "" || hasAudience(claims, platformcontrol.AudiencePlatformMFA) {
		return platformcontrol.Principal{}, apperr.Unauthorized("mfa challenge token")
	}
	if !hasAudience(claims, platformcontrol.AudiencePlatform) {
		return platformcontrol.Principal{}, apperr.Unauthorized("invalid token audience")
	}
	if m.Denylist != nil && claims.ID != "" {
		revoked, err := m.Denylist.IsRevoked(ctx, claims.ID)
		if err != nil {
			return platformcontrol.Principal{}, apperr.Internal("token denylist check failed", err)
		}
		if revoked {
			return platformcontrol.Principal{}, apperr.Unauthorized("token revoked")
		}
	}
	return platformcontrol.Principal{
		OperatorID:  claims.Subject,
		Email:       claims.Email,
		Name:        claims.Name,
		Roles:       claims.Roles,
		MFAVerified: claims.MFAVerified,
	}, nil
}

func (m *JWTManager) ParseMFAToken(raw string) (platformcontrol.Principal, string, error) {
	if m == nil || strings.TrimSpace(raw) == "" {
		return platformcontrol.Principal{}, "", apperr.Unauthorized("invalid mfa token")
	}
	parsed, err := jwt.ParseWithClaims(raw, &Claims{}, func(t *jwt.Token) (any, error) {
		if t.Method != jwt.SigningMethodHS256 {
			return nil, apperr.Unauthorized("unexpected signing method")
		}
		return m.Secret, nil
	})
	if err != nil || !parsed.Valid {
		return platformcontrol.Principal{}, "", apperr.Unauthorized("invalid mfa token")
	}
	claims, ok := parsed.Claims.(*Claims)
	if !ok {
		return platformcontrol.Principal{}, "", apperr.Unauthorized("invalid mfa token")
	}
	if !hasAudience(claims, platformcontrol.AudiencePlatformMFA) {
		return platformcontrol.Principal{}, "", apperr.Unauthorized("invalid mfa token")
	}
	use := strings.TrimSpace(claims.TokenUse)
	if use != TokenUseMFAChallenge && use != TokenUseMFAEnroll && use != TokenUseMFAStepUp && use != TokenUsePasswordChange {
		return platformcontrol.Principal{}, "", apperr.Unauthorized("invalid mfa token")
	}
	return platformcontrol.Principal{
		OperatorID: claims.Subject,
		Email:      claims.Email,
		Name:       claims.Name,
		Roles:      claims.Roles,
	}, use, nil
}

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

func hasAudience(claims *Claims, aud string) bool {
	if claims == nil {
		return false
	}
	for _, a := range claims.Audience {
		if a == aud {
			return true
		}
	}
	return false
}
