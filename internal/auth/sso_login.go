package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

// SsoConnectionView is the IdP connection shape used during login (no secrets).
type SsoConnectionView struct {
	ID           string
	TenantID     string
	Name         string
	Protocol     string
	Status       string
	Domain       string
	MetadataURL  string
	ClientID     string
	ClientSecret string
	RedirectURI  string
	DefaultRole  string
}

// SsoConnectionLookup finds active SSO connections for login.
type SsoConnectionLookup interface {
	FindActiveByDomain(ctx context.Context, domain string) (SsoConnectionView, error)
	GetSsoForLogin(ctx context.Context, id string) (SsoConnectionView, error)
}

// SsoLoginService starts and completes OIDC SSO that issues Ostoul JWTs.
type SsoLoginService struct {
	Connections  SsoConnectionLookup
	Users        UserLookup
	Provisioner  SSOUserProvisioner
	Entitlements EntitlementGate
	Auditor      Auditor
	JWT          *JWTManager
	Refresh      RefreshStore
	RefreshTTL   time.Duration
	Client       *http.Client
	// EntitlementSSO is the billing flag required for JIT (default "sso").
	EntitlementSSO string
}

type ssoStateClaims struct {
	ConnectionID string `json:"cid"`
	Nonce        string `json:"nonce"`
	RedirectURI  string `json:"redirect_uri"`
	jwt.RegisteredClaims
}

// Discover returns the public SSO provider for an email domain, if any.
// Connections on tenants without the `sso` entitlement are treated as not found
// (hard gate — plan downgrade stops SSO login discover/start).
func (s *SsoLoginService) Discover(ctx context.Context, email string) (map[string]any, error) {
	domain := emailDomain(email)
	if domain == "" {
		return nil, apperr.Validation("email required", apperr.FieldIssue{Field: "email", Issue: "required"})
	}
	conn, err := s.Connections.FindActiveByDomain(ctx, domain)
	if err != nil {
		return map[string]any{"found": false, "domain": domain}, nil
	}
	if err := s.requireSSO(ctx, conn.TenantID); err != nil {
		return map[string]any{"found": false, "domain": domain, "reason": "plan_required"}, nil
	}
	return map[string]any{
		"found":        true,
		"domain":       domain,
		"connectionId": conn.ID,
		"name":         conn.Name,
		"protocol":     conn.Protocol,
		"tenantId":     conn.TenantID,
	}, nil
}

// Start builds an OIDC authorize URL and signed state.
func (s *SsoLoginService) Start(ctx context.Context, connectionID, redirectURI string) (map[string]any, error) {
	if s.JWT == nil {
		return nil, apperr.Internal("jwt unavailable", nil)
	}
	conn, err := s.Connections.GetSsoForLogin(ctx, connectionID)
	if err != nil {
		return nil, err
	}
	if err := s.requireSSO(ctx, conn.TenantID); err != nil {
		return nil, err
	}
	if !strings.EqualFold(conn.Protocol, "oidc") {
		return nil, apperr.Validation("only OIDC SSO login is supported; SAML is not enabled", apperr.FieldIssue{Field: "protocol", Issue: "unsupported"})
	}
	metaURL := strings.TrimSpace(conn.MetadataURL)
	if metaURL == "" {
		return nil, apperr.Validation("SSO connection missing metadataUrl", apperr.FieldIssue{Field: "metadataUrl", Issue: "required"})
	}
	clientID := strings.TrimSpace(conn.ClientID)
	if clientID == "" {
		return nil, apperr.Validation("SSO connection missing clientId", apperr.FieldIssue{Field: "clientId", Issue: "required"})
	}
	redir := strings.TrimSpace(redirectURI)
	if redir == "" {
		redir = strings.TrimSpace(conn.RedirectURI)
	}
	if redir == "" {
		return nil, apperr.Validation("redirectUri required", apperr.FieldIssue{Field: "redirectUri", Issue: "required"})
	}
	_, authURL, _, _, err := DiscoverOIDC(ctx, s.httpClient(), metaURL)
	if err != nil {
		return nil, apperr.Unavailable("oidc discovery failed: " + err.Error())
	}
	nonce := fmt.Sprintf("%d", time.Now().UnixNano())
	state, err := s.signState(conn.ID, nonce, redir)
	if err != nil {
		return nil, err
	}
	q := url.Values{}
	q.Set("client_id", clientID)
	q.Set("response_type", "code")
	q.Set("scope", "openid email profile")
	q.Set("redirect_uri", redir)
	q.Set("state", state)
	q.Set("nonce", nonce)
	return map[string]any{
		"authorizeUrl": authURL + "?" + q.Encode(),
		"state":        state,
		"connectionId": conn.ID,
	}, nil
}

// Callback exchanges an authorization code (or verifies idToken) and issues an Ostoul JWT.
func (s *SsoLoginService) Callback(ctx context.Context, code, state, idToken string) (TokenPair, Principal, error) {
	if s.JWT == nil || s.Users == nil {
		return TokenPair{}, Principal{}, apperr.Internal("sso login unavailable", nil)
	}
	claims, err := s.parseState(state)
	if err != nil {
		return TokenPair{}, Principal{}, apperr.Unauthorized("invalid sso state")
	}
	conn, err := s.Connections.GetSsoForLogin(ctx, claims.ConnectionID)
	if err != nil {
		return TokenPair{}, Principal{}, err
	}
	if err := s.requireSSO(ctx, conn.TenantID); err != nil {
		return TokenPair{}, Principal{}, err
	}
	metaURL := strings.TrimSpace(conn.MetadataURL)
	issuer, _, tokenURL, jwksURI, err := DiscoverOIDC(ctx, s.httpClient(), metaURL)
	if err != nil {
		return TokenPair{}, Principal{}, apperr.Unavailable("oidc discovery failed: " + err.Error())
	}

	token := strings.TrimSpace(idToken)
	if token == "" {
		if strings.TrimSpace(code) == "" {
			return TokenPair{}, Principal{}, apperr.Validation("code or idToken required", apperr.FieldIssue{Field: "code", Issue: "required"})
		}
		token, err = s.exchangeCode(ctx, tokenURL, conn, code, claims.RedirectURI)
		if err != nil {
			return TokenPair{}, Principal{}, err
		}
	}

	email, name, sub, err := s.verifyIDToken(ctx, token, issuer, conn.ClientID, jwksURI)
	if err != nil {
		return TokenPair{}, Principal{}, err
	}
	if email == "" {
		return TokenPair{}, Principal{}, apperr.Unauthorized("id_token missing email")
	}
	domain := emailDomain(email)
	connDomain := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(conn.Domain)), "@")
	if connDomain != "" && domain != connDomain {
		return TokenPair{}, Principal{}, apperr.Forbidden("email domain does not match SSO connection")
	}

	u, err := s.Users.FindByEmail(ctx, email)
	provisioned := false
	if err != nil {
		u, err = s.jitProvision(ctx, conn, email, name)
		if err != nil {
			return TokenPair{}, Principal{}, err
		}
		provisioned = true
	}
	role, ok, err := s.Users.HasMembership(ctx, u.ID, conn.TenantID)
	if err != nil {
		return TokenPair{}, Principal{}, apperr.Internal("membership check failed", err)
	}
	if !ok {
		// Existing local user without membership: attempt JIT membership when Enterprise.
		u2, err2 := s.jitProvision(ctx, conn, email, name)
		if err2 != nil {
			return TokenPair{}, Principal{}, apperr.Forbidden("user is not a member of the SSO organization")
		}
		u = u2
		role, ok, err = s.Users.HasMembership(ctx, u.ID, conn.TenantID)
		if err != nil || !ok {
			return TokenPair{}, Principal{}, apperr.Forbidden("user is not a member of the SSO organization")
		}
		provisioned = true
	}
	if provisioned && s.Auditor != nil {
		_ = s.Auditor.Audit(ctx, conn.TenantID, email, "sso.jit_provision", u.ID)
	}
	p := Principal{
		UserID:   u.ID,
		TenantID: conn.TenantID,
		Email:    u.Email,
		Name:     u.Name,
		Roles:    []string{NormalizeRole(role)},
		DriverID: u.DriverID,
	}
	if p.UserID == "" {
		p.UserID = sub
	}
	tok, err := s.JWT.Sign(p)
	if err != nil {
		return TokenPair{}, Principal{}, err
	}
	if s.Refresh != nil {
		ttl := s.RefreshTTL
		if ttl <= 0 {
			ttl = DefaultRefreshTTL
		}
		raw, _, rerr := s.Refresh.Create(ctx, p.TenantID, RefreshSubjectUser, p.UserID, ttl, nil)
		if rerr != nil {
			return TokenPair{}, Principal{}, rerr
		}
		tok.RefreshToken = raw
		tok.RefreshExpiresIn = int(ttl.Seconds())
	}
	return tok, p, nil
}

func (s *SsoLoginService) requireSSO(ctx context.Context, tenantID string) error {
	if s.Entitlements == nil {
		return nil
	}
	ent := s.EntitlementSSO
	if ent == "" {
		ent = "sso"
	}
	return s.Entitlements.Require(ctx, tenantID, ent)
}

func (s *SsoLoginService) jitProvision(ctx context.Context, conn SsoConnectionView, email, name string) (UserRecord, error) {
	if s.Provisioner == nil {
		return UserRecord{}, apperr.Forbidden("no local user for SSO email; provision via SCIM/sync first")
	}
	if err := s.requireSSO(ctx, conn.TenantID); err != nil {
		return UserRecord{}, err
	}
	role := strings.TrimSpace(conn.DefaultRole)
	if role == "" {
		role = "Viewer"
	}
	return s.Provisioner.ProvisionSSOUser(ctx, conn.TenantID, email, name, role)
}

func (s *SsoLoginService) exchangeCode(ctx context.Context, tokenURL string, conn SsoConnectionView, code, redirectURI string) (string, error) {
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("redirect_uri", redirectURI)
	form.Set("client_id", conn.ClientID)
	if conn.ClientSecret != "" {
		form.Set("client_secret", conn.ClientSecret)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := s.httpClient().Do(req)
	if err != nil {
		return "", apperr.Unavailable("token exchange failed: " + err.Error())
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode >= 300 {
		return "", apperr.Unauthorized("token exchange rejected")
	}
	var tok struct {
		IDToken     string `json:"id_token"`
		AccessToken string `json:"access_token"`
		Error       string `json:"error"`
	}
	if err := json.Unmarshal(body, &tok); err != nil {
		return "", apperr.Unauthorized("invalid token response")
	}
	if tok.IDToken == "" {
		return "", apperr.Unauthorized("id_token missing from token response")
	}
	return tok.IDToken, nil
}

func (s *SsoLoginService) verifyIDToken(ctx context.Context, raw, issuer, audience, jwksURI string) (email, name, sub string, err error) {
	keys, err := fetchJWKS(ctx, s.httpClient(), jwksURI)
	if err != nil {
		return "", "", "", apperr.Unavailable("jwks fetch failed: " + err.Error())
	}
	opts := []jwt.ParserOption{jwt.WithIssuer(issuer)}
	if audience != "" {
		opts = append(opts, jwt.WithAudience(audience))
	}
	parsed, err := jwt.Parse(raw, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodRSA); !ok {
			return nil, apperr.Unauthorized("unexpected id_token signing method")
		}
		kid, _ := t.Header["kid"].(string)
		if kid == "" {
			kid = "default"
		}
		key, ok := keys[kid]
		if !ok {
			for _, k := range keys {
				return k, nil
			}
			return nil, apperr.Unauthorized("unknown kid")
		}
		return key, nil
	}, opts...)
	if err != nil || !parsed.Valid {
		return "", "", "", apperr.Unauthorized("invalid id_token")
	}
	claims, ok := parsed.Claims.(jwt.MapClaims)
	if !ok {
		return "", "", "", apperr.Unauthorized("invalid id_token claims")
	}
	email, _ = claims["email"].(string)
	if email == "" {
		if pref, _ := claims["preferred_username"].(string); strings.Contains(pref, "@") {
			email = pref
		}
	}
	name, _ = claims["name"].(string)
	if name == "" {
		given, _ := claims["given_name"].(string)
		family, _ := claims["family_name"].(string)
		name = strings.TrimSpace(given + " " + family)
	}
	sub, _ = claims["sub"].(string)
	return email, name, sub, nil
}

func (s *SsoLoginService) signState(connectionID, nonce, redirectURI string) (string, error) {
	now := time.Now()
	claims := ssoStateClaims{
		ConnectionID: connectionID,
		Nonce:        nonce,
		RedirectURI:  redirectURI,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   "sso_state",
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(10 * time.Minute)),
			Issuer:    "ostoul-sso",
		},
	}
	t := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return t.SignedString(s.JWT.Secret)
}

func (s *SsoLoginService) parseState(state string) (ssoStateClaims, error) {
	var claims ssoStateClaims
	parsed, err := jwt.ParseWithClaims(state, &claims, func(t *jwt.Token) (any, error) {
		if t.Method != jwt.SigningMethodHS256 {
			return nil, apperr.Unauthorized("unexpected state signing method")
		}
		return s.JWT.Secret, nil
	})
	if err != nil || !parsed.Valid {
		return ssoStateClaims{}, err
	}
	return claims, nil
}

func (s *SsoLoginService) httpClient() *http.Client {
	if s.Client != nil {
		return s.Client
	}
	return &http.Client{Timeout: 10 * time.Second}
}

func emailDomain(email string) string {
	email = strings.ToLower(strings.TrimSpace(email))
	i := strings.LastIndex(email, "@")
	if i < 0 || i == len(email)-1 {
		return ""
	}
	return email[i+1:]
}
