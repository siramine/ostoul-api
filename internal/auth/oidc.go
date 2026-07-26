package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

// OIDCConfig enables JWKS verification when Issuer is non-empty.
type OIDCConfig struct {
	Issuer   string
	Audience string
}

// JWKSAuthenticator validates RS256 tokens via the issuer's JWKS.
// Disabled (Authenticate returns unauthorized) when Issuer is empty.
// Stub: refreshLocked does not parse JWKS keys yet (I8); use SetKeysForTest in unit tests.
type JWKSAuthenticator struct {
	Cfg    OIDCConfig
	Client *http.Client

	mu    sync.Mutex
	keys  map[string]any
	fetchedAt time.Time
}

func NewJWKSAuthenticator(cfg OIDCConfig) *JWKSAuthenticator {
	return &JWKSAuthenticator{
		Cfg:    cfg,
		Client: &http.Client{Timeout: 10 * time.Second},
		keys:   map[string]any{},
	}
}

func (a *JWKSAuthenticator) Enabled() bool {
	return strings.TrimSpace(a.Cfg.Issuer) != ""
}

func (a *JWKSAuthenticator) Authenticate(ctx context.Context, token string) (Principal, error) {
	if !a.Enabled() {
		return Principal{}, apperr.Unauthorized("oidc not configured")
	}
	if token == "" {
		return Principal{}, apperr.Unauthorized("")
	}

	parsed, err := jwt.Parse(token, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodRSA); !ok {
			return nil, apperr.Unauthorized("unexpected oidc signing method")
		}
		kid, _ := t.Header["kid"].(string)
		key, err := a.lookupKey(ctx, kid)
		if err != nil {
			return nil, err
		}
		return key, nil
	}, jwt.WithAudience(a.Cfg.Audience), jwt.WithIssuer(a.Cfg.Issuer))
	if err != nil || !parsed.Valid {
		return Principal{}, apperr.Unauthorized("invalid oidc token")
	}

	claims, ok := parsed.Claims.(jwt.MapClaims)
	if !ok {
		return Principal{}, apperr.Unauthorized("invalid oidc claims")
	}
	sub, _ := claims["sub"].(string)
	email, _ := claims["email"].(string)
	tenant, _ := claims["tenant_id"].(string)
	if tenant == "" {
		tenant, _ = claims["org_id"].(string)
	}
	var roles []string
	if r, ok := claims["roles"].([]any); ok {
		for _, x := range r {
			if s, ok := x.(string); ok {
				roles = append(roles, s)
			}
		}
	}
	return Principal{UserID: sub, TenantID: tenant, Email: email, Roles: roles}, nil
}

func (a *JWKSAuthenticator) lookupKey(ctx context.Context, kid string) (any, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if time.Since(a.fetchedAt) > 10*time.Minute || len(a.keys) == 0 {
		if err := a.refreshLocked(ctx); err != nil {
			return nil, err
		}
	}
	key, ok := a.keys[kid]
	if !ok {
		if err := a.refreshLocked(ctx); err != nil {
			return nil, err
		}
		key, ok = a.keys[kid]
		if !ok {
			return nil, apperr.Unauthorized("unknown kid")
		}
	}
	return key, nil
}

func (a *JWKSAuthenticator) refreshLocked(ctx context.Context) error {
	url := strings.TrimRight(a.Cfg.Issuer, "/") + "/.well-known/openid-configuration"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	res, err := a.Client.Do(req)
	if err != nil {
		return fmt.Errorf("oidc discovery: %w", err)
	}
	defer res.Body.Close()
	var disc struct {
		JWKSURI string `json:"jwks_uri"`
	}
	if err := json.NewDecoder(res.Body).Decode(&disc); err != nil {
		return err
	}
	if disc.JWKSURI == "" {
		return fmt.Errorf("jwks_uri missing")
	}
	// Stub (I8): discovery succeeds but JWK parse is not implemented; tests inject keys.
	a.fetchedAt = time.Now()
	_ = disc
	return nil
}

// SetKeysForTest injects verification keys (kid → key) without network.
func (a *JWKSAuthenticator) SetKeysForTest(keys map[string]any) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.keys = keys
	a.fetchedAt = time.Now()
}
