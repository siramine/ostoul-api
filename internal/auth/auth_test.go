package auth_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"golang.org/x/crypto/bcrypt"
)

func TestJWTRoundTrip(t *testing.T) {
	m := auth.NewJWTManager("test-secret", 0)
	tok, err := m.Sign(auth.Principal{
		UserID:   "u1",
		TenantID: "org",
		Email:    "a@b.c",
		Name:     "Ada",
		Roles:    []string{"Dispatcher"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if tok.ExpiresIn != int((24 * time.Hour).Seconds()) {
		t.Fatalf("ExpiresIn=%d want 24h seconds (ttl<=0 default)", tok.ExpiresIn)
	}
	p, err := m.Authenticate(context.Background(), tok.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	if p.UserID != "u1" || p.TenantID != "org" || p.Name != "Ada" {
		t.Fatalf("%+v", p)
	}
	if len(p.Roles) != 1 || p.Roles[0] != "Dispatcher" {
		t.Fatalf("roles %+v", p.Roles)
	}
}

func TestJWTCustomTTL(t *testing.T) {
	ttl := 90 * time.Minute
	m := auth.NewJWTManager("test-secret", ttl)
	tok, err := m.Sign(auth.Principal{
		UserID:   "u1",
		TenantID: "org",
		Email:    "a@b.c",
		Name:     "Ada",
		Roles:    []string{"Admin"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if tok.ExpiresIn != int(ttl.Seconds()) {
		t.Fatalf("ExpiresIn=%d want %d", tok.ExpiresIn, int(ttl.Seconds()))
	}
	claims, err := m.ParseClaims(tok.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	if claims.ExpiresAt == nil {
		t.Fatal("missing exp")
	}
	got := claims.ExpiresAt.Time.Sub(claims.IssuedAt.Time)
	if got < ttl-time.Second || got > ttl+time.Second {
		t.Fatalf("claim TTL=%v want ~%v", got, ttl)
	}
}

func TestOIDCDisabled(t *testing.T) {
	a := auth.NewJWKSAuthenticator(auth.OIDCConfig{})
	if a.Enabled() {
		t.Fatal("expected disabled")
	}
	_, err := a.Authenticate(context.Background(), "x")
	if err == nil {
		t.Fatal("expected error")
	}
}

type fakeUsers struct {
	byEmail map[string]auth.UserRecord
	primary map[string]struct{ tenant, role string }
}

func (f fakeUsers) FindByEmail(_ context.Context, email string) (auth.UserRecord, error) {
	u, ok := f.byEmail[email]
	if !ok {
		return auth.UserRecord{}, apperr.NotFound("user")
	}
	return u, nil
}

func (f fakeUsers) HasMembership(context.Context, string, string) (string, bool, error) {
	return "", false, nil
}

func (f fakeUsers) PrimaryMembership(_ context.Context, userID string) (string, string, error) {
	m, ok := f.primary[userID]
	if !ok {
		return "", "", errors.New("no membership")
	}
	return m.tenant, m.role, nil
}

func (f fakeUsers) ListOrgs(_ context.Context, userID string) ([]auth.Org, error) {
	m, ok := f.primary[userID]
	if !ok {
		return []auth.Org{}, nil
	}
	return []auth.Org{{ID: m.tenant, Name: m.tenant, Role: m.role}}, nil
}

func TestLoginSuccess(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("password"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	users := fakeUsers{
		byEmail: map[string]auth.UserRecord{
			"dispatcher@atlas-transport.ma": {
				ID:           "user_dispatcher",
				Email:        "dispatcher@atlas-transport.ma",
				Name:         "Amine Kaabouch",
				PasswordHash: string(hash),
				Status:       "active",
				EmailVerified: true,
			},
		},
		primary: map[string]struct{ tenant, role string }{
			"user_dispatcher": {tenant: "org_atlas", role: "Dispatcher"},
		},
	}
	svc := &auth.AppService{
		Users: users,
		JWT:   auth.NewJWTManager("test-secret", 0),
	}
	tok, p, err := svc.Login(context.Background(), "dispatcher@atlas-transport.ma", "password")
	if err != nil {
		t.Fatal(err)
	}
	if tok.AccessToken == "" || tok.TokenType != "Bearer" {
		t.Fatalf("token %+v", tok)
	}
	if p.UserID != "user_dispatcher" || p.TenantID != "org_atlas" || p.Name != "Amine Kaabouch" {
		t.Fatalf("principal %+v", p)
	}
	if len(p.Roles) != 1 || p.Roles[0] != "Dispatcher" {
		t.Fatalf("roles %+v", p.Roles)
	}
}

func TestLoginNoMembership(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("password"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	users := fakeUsers{
		byEmail: map[string]auth.UserRecord{
			"orphan@example.com": {
				ID:            "user_orphan",
				Email:         "orphan@example.com",
				PasswordHash:  string(hash),
				Status:        "active",
				EmailVerified: true,
			},
		},
	}
	svc := &auth.AppService{
		Users: users,
		JWT:   auth.NewJWTManager("test-secret", 0),
	}
	_, _, err = svc.Login(context.Background(), "orphan@example.com", "password")
	if err == nil {
		t.Fatal("expected forbidden")
	}
	if !auth.IsForbidden(err) {
		t.Fatalf("got %v", err)
	}
}

func TestLoginInvalidPassword(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("password"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	users := fakeUsers{
		byEmail: map[string]auth.UserRecord{
			"dispatcher@atlas-transport.ma": {
				ID:           "user_dispatcher",
				Email:        "dispatcher@atlas-transport.ma",
				PasswordHash: string(hash),
				Status:       "active",
			},
		},
	}
	svc := &auth.AppService{
		Users: users,
		JWT:   auth.NewJWTManager("test-secret", 0),
	}
	_, _, err = svc.Login(context.Background(), "dispatcher@atlas-transport.ma", "wrong")
	if err == nil {
		t.Fatal("expected unauthorized")
	}
	if !auth.IsUnauthorized(err) {
		t.Fatalf("got %v", err)
	}
}

func TestLoginRejectsNonActiveStatus(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("password"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	for _, status := range []string{"disabled", "erased", "invited", ""} {
		t.Run(status, func(t *testing.T) {
			users := fakeUsers{
				byEmail: map[string]auth.UserRecord{
					"u@example.com": {
						ID:           "user_x",
						Email:        "u@example.com",
						PasswordHash: string(hash),
						Status:       status,
					},
				},
				primary: map[string]struct{ tenant, role string }{
					"user_x": {tenant: "org_atlas", role: "Viewer"},
				},
			}
			svc := &auth.AppService{
				Users: users,
				JWT:   auth.NewJWTManager("test-secret", 0),
			}
			_, _, err := svc.Login(context.Background(), "u@example.com", "password")
			if err == nil {
				t.Fatal("expected unauthorized")
			}
			if !auth.IsUnauthorized(err) {
				t.Fatalf("got %v", err)
			}
		})
	}
}

func TestLoginRejectsUnverifiedEmail(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("password"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	users := fakeUsers{
		byEmail: map[string]auth.UserRecord{
			"u@example.com": {
				ID: "user_x", Email: "u@example.com", PasswordHash: string(hash),
				Status: "active", EmailVerified: false,
			},
		},
		primary: map[string]struct{ tenant, role string }{
			"user_x": {tenant: "org_atlas", role: "Admin"},
		},
	}
	svc := &auth.AppService{Users: users, JWT: auth.NewJWTManager("test-secret", 0)}
	_, _, err = svc.Login(context.Background(), "u@example.com", "password")
	if err == nil || !auth.IsForbidden(err) {
		t.Fatalf("expected forbidden, got %v", err)
	}
}

func TestMeRequiresPrincipal(t *testing.T) {
	svc := &auth.AppService{}
	_, err := svc.Me(context.Background())
	if err == nil || !auth.IsUnauthorized(err) {
		t.Fatalf("expected unauthorized, got %v", err)
	}
	ctx := auth.WithPrincipal(context.Background(), auth.Principal{
		UserID: "u1", Email: "a@b.c", Roles: []string{"Viewer"},
	})
	p, err := svc.Me(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if p.UserID != "u1" || p.Roles[0] != "Viewer" {
		t.Fatalf("%+v", p)
	}
}
