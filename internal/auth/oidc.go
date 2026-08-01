package auth

import (
	"context"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/big"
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
type JWKSAuthenticator struct {
	Cfg    OIDCConfig
	Client *http.Client

	mu        sync.Mutex
	keys      map[string]any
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
	if res.StatusCode >= 300 {
		return fmt.Errorf("oidc discovery status %d", res.StatusCode)
	}
	var disc struct {
		JWKSURI string `json:"jwks_uri"`
	}
	if err := json.NewDecoder(res.Body).Decode(&disc); err != nil {
		return err
	}
	if disc.JWKSURI == "" {
		return fmt.Errorf("jwks_uri missing")
	}
	keys, err := fetchJWKS(ctx, a.Client, disc.JWKSURI)
	if err != nil {
		return err
	}
	a.keys = keys
	a.fetchedAt = time.Now()
	return nil
}

// SetKeysForTest injects verification keys (kid → key) without network.
func (a *JWKSAuthenticator) SetKeysForTest(keys map[string]any) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.keys = keys
	a.fetchedAt = time.Now()
}

type jwkDoc struct {
	Keys []jwkKey `json:"keys"`
}

type jwkKey struct {
	Kid string `json:"kid"`
	Kty string `json:"kty"`
	Alg string `json:"alg"`
	Use string `json:"use"`
	N   string `json:"n"`
	E   string `json:"e"`
}

func fetchJWKS(ctx context.Context, client *http.Client, jwksURI string) (map[string]any, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, jwksURI, nil)
	if err != nil {
		return nil, err
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("jwks fetch: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		return nil, fmt.Errorf("jwks status %d", res.StatusCode)
	}
	var doc jwkDoc
	if err := json.NewDecoder(res.Body).Decode(&doc); err != nil {
		return nil, err
	}
	out := map[string]any{}
	for _, k := range doc.Keys {
		if !strings.EqualFold(k.Kty, "RSA") || k.N == "" || k.E == "" {
			continue
		}
		pub, err := rsaPublicFromJWK(k.N, k.E)
		if err != nil {
			continue
		}
		kid := k.Kid
		if kid == "" {
			kid = "default"
		}
		out[kid] = pub
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("jwks contained no usable RSA keys")
	}
	return out, nil
}

func rsaPublicFromJWK(nB64, eB64 string) (*rsa.PublicKey, error) {
	nb, err := base64.RawURLEncoding.DecodeString(nB64)
	if err != nil {
		nb, err = base64.URLEncoding.DecodeString(nB64)
		if err != nil {
			return nil, err
		}
	}
	eb, err := base64.RawURLEncoding.DecodeString(eB64)
	if err != nil {
		eb, err = base64.URLEncoding.DecodeString(eB64)
		if err != nil {
			return nil, err
		}
	}
	n := new(big.Int).SetBytes(nb)
	e := 0
	for _, b := range eb {
		e = e<<8 + int(b)
	}
	if e == 0 {
		return nil, fmt.Errorf("invalid rsa exponent")
	}
	return &rsa.PublicKey{N: n, E: e}, nil
}

// DiscoverOIDC fetches OpenID provider metadata.
func DiscoverOIDC(ctx context.Context, client *http.Client, metadataURL string) (issuer, authURL, tokenURL, jwksURI string, err error) {
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, metadataURL, nil)
	if err != nil {
		return "", "", "", "", err
	}
	res, err := client.Do(req)
	if err != nil {
		return "", "", "", "", err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		return "", "", "", "", fmt.Errorf("discovery status %d", res.StatusCode)
	}
	var disc struct {
		Issuer      string `json:"issuer"`
		AuthURL     string `json:"authorization_endpoint"`
		TokenURL    string `json:"token_endpoint"`
		JWKSURI     string `json:"jwks_uri"`
	}
	if err := json.NewDecoder(res.Body).Decode(&disc); err != nil {
		return "", "", "", "", err
	}
	if disc.AuthURL == "" || disc.TokenURL == "" {
		return "", "", "", "", fmt.Errorf("incomplete oidc discovery document")
	}
	return disc.Issuer, disc.AuthURL, disc.TokenURL, disc.JWKSURI, nil
}
