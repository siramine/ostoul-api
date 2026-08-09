package auth_test

import (
	"context"
	"testing"

	"github.com/ostoul/ostoul-api/internal/auth"
)

type fakeAPIKeys struct {
	byPrefix map[string]auth.APIKeyRecord
	touched  string
}

func (f *fakeAPIKeys) FindActiveByPrefix(_ context.Context, prefix string) (auth.APIKeyRecord, error) {
	rec, ok := f.byPrefix[prefix]
	if !ok {
		return auth.APIKeyRecord{}, context.Canceled
	}
	return rec, nil
}

func (f *fakeAPIKeys) TouchLastUsed(_ context.Context, id, _ string) error {
	f.touched = id
	return nil
}

func TestAPIKeyAuthenticate(t *testing.T) {
	secret := "ost_deadbeefcafebabe"
	hash := auth.HashAPIKey(secret)
	prefix := auth.APIKeyPrefix(secret)
	keys := &fakeAPIKeys{byPrefix: map[string]auth.APIKeyRecord{
		prefix: {
			ID: "key_1", TenantID: "org_atlas", Name: "ci", Prefix: prefix,
			Scopes: "read,write", Status: "active", SecretHash: hash,
		},
	}}
	a := &auth.APIKeyAuthenticator{Keys: keys}
	p, err := a.Authenticate(context.Background(), secret)
	if err != nil {
		t.Fatal(err)
	}
	if p.TenantID != "org_atlas" || p.UserID != "apikey:key_1" {
		t.Fatalf("%+v", p)
	}
	if keys.touched != "key_1" {
		t.Fatalf("last used not touched: %q", keys.touched)
	}
}

func TestAPIKeyRejectsJWT(t *testing.T) {
	a := &auth.APIKeyAuthenticator{Keys: &fakeAPIKeys{byPrefix: map[string]auth.APIKeyRecord{}}}
	if _, err := a.Authenticate(context.Background(), "eyJhbGciOiJIUzI1NiJ9.x.y"); err == nil {
		t.Fatal("expected reject")
	}
}

func TestValidateAPIKeyScopes(t *testing.T) {
	ok := []string{"", "read", "write", "admin", "read,write", " READ , Admin ", "read,write,admin"}
	for _, s := range ok {
		if err := auth.ValidateAPIKeyScopes(s); err != nil {
			t.Fatalf("%q: %v", s, err)
		}
	}
	bad := []string{"fleet:*", "read,fleet:*", "*", "write,delete"}
	for _, s := range bad {
		if err := auth.ValidateAPIKeyScopes(s); err == nil {
			t.Fatalf("%q: expected validation error", s)
		}
	}
}

func TestAPIKeyEmptyScopesIsRead(t *testing.T) {
	secret := "ost_emptyscopes01"
	hash := auth.HashAPIKey(secret)
	prefix := auth.APIKeyPrefix(secret)
	keys := &fakeAPIKeys{byPrefix: map[string]auth.APIKeyRecord{
		prefix: {
			ID: "key_2", TenantID: "org_x", Name: "ro", Prefix: prefix,
			Scopes: "", Status: "active", SecretHash: hash,
		},
	}}
	a := &auth.APIKeyAuthenticator{Keys: keys}
	p, err := a.Authenticate(context.Background(), secret)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Roles) != 1 || p.Roles[0] != auth.RoleAPIKeyRead {
		t.Fatalf("roles %+v", p.Roles)
	}
}

func TestAPIKeyAdminScope(t *testing.T) {
	secret := "ost_adminscope0001"
	hash := auth.HashAPIKey(secret)
	prefix := auth.APIKeyPrefix(secret)
	keys := &fakeAPIKeys{byPrefix: map[string]auth.APIKeyRecord{
		prefix: {
			ID: "key_3", TenantID: "org_x", Name: "adm", Prefix: prefix,
			Scopes: "admin", Status: "active", SecretHash: hash,
		},
	}}
	a := &auth.APIKeyAuthenticator{Keys: keys}
	p, err := a.Authenticate(context.Background(), secret)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Roles) != 1 || p.Roles[0] != auth.RoleAPIKeyAdmin {
		t.Fatalf("roles %+v", p.Roles)
	}
}
