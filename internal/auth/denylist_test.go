package auth_test

import (
	"context"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/auth"
)

type memDenylist struct {
	jti   map[string]time.Time
	users map[string]time.Time
}

func (m *memDenylist) IsRevoked(_ context.Context, jti, userID string, issuedAt time.Time) (bool, error) {
	if exp, ok := m.jti[jti]; ok && time.Now().Before(exp) {
		return true, nil
	}
	if before, ok := m.users[userID]; ok && !issuedAt.After(before) {
		return true, nil
	}
	return false, nil
}

func (m *memDenylist) Revoke(_ context.Context, jti, userID string, expiresAt time.Time) error {
	if m.jti == nil {
		m.jti = map[string]time.Time{}
	}
	m.jti[jti] = expiresAt
	return nil
}

func (m *memDenylist) RevokeAllForUser(_ context.Context, userID string, before time.Time) error {
	if m.users == nil {
		m.users = map[string]time.Time{}
	}
	m.users[userID] = before
	return nil
}

func TestJWTDenylistLogout(t *testing.T) {
	dl := &memDenylist{}
	m := auth.NewJWTManager("test-secret", time.Hour)
	m.Denylist = dl
	tok, err := m.Sign(auth.Principal{UserID: "u1", TenantID: "t1", Email: "a@b.c", Roles: []string{"Admin"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Authenticate(context.Background(), tok.AccessToken); err != nil {
		t.Fatal(err)
	}
	svc := &auth.AppService{JWT: m, Denylist: dl}
	ctx := auth.WithPrincipal(context.Background(), auth.Principal{UserID: "u1", TenantID: "t1"})
	if err := svc.Logout(ctx, tok.AccessToken); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Authenticate(context.Background(), tok.AccessToken); err == nil {
		t.Fatal("expected revoked")
	}
}

func TestJWTRevokeAll(t *testing.T) {
	dl := &memDenylist{}
	m := auth.NewJWTManager("test-secret", time.Hour)
	m.Denylist = dl
	tok, err := m.Sign(auth.Principal{UserID: "u1", TenantID: "t1", Email: "a@b.c", Roles: []string{"Admin"}})
	if err != nil {
		t.Fatal(err)
	}
	svc := &auth.AppService{JWT: m, Denylist: dl}
	ctx := auth.WithPrincipal(context.Background(), auth.Principal{UserID: "u1", TenantID: "t1"})
	// Ensure iat is in the past relative to revoke watermark.
	time.Sleep(5 * time.Millisecond)
	if err := svc.RevokeAll(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Authenticate(context.Background(), tok.AccessToken); err == nil {
		t.Fatal("expected revoked by revoke-all")
	}
}
