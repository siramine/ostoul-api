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
