package auth_test

import (
	"context"
	"testing"

	"github.com/ostoul/ostoul-api/internal/auth"
)

func TestJWTRoundTrip(t *testing.T) {
	m := auth.NewJWTManager("test-secret", 0)
	tok, err := m.Sign(auth.Principal{UserID: "u1", TenantID: "org", Email: "a@b.c", Roles: []string{"Dispatcher"}})
	if err != nil {
		t.Fatal(err)
	}
	p, err := m.Authenticate(context.Background(), tok.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	if p.UserID != "u1" || p.TenantID != "org" {
		t.Fatalf("%+v", p)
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
