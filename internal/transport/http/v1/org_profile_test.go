package v1_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/auth"
	v1 "github.com/ostoul/ostoul-api/internal/transport/http/v1"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

type memOrgs struct {
	byID map[string]auth.Org
}

func (m *memOrgs) GetOrg(_ context.Context, tenantID string) (auth.Org, error) {
	o, ok := m.byID[tenantID]
	if !ok {
		return auth.Org{}, apperr.NotFound("organization")
	}
	return o, nil
}

func (m *memOrgs) UpdateOrg(_ context.Context, tenantID string, in auth.OrgUpdate) (auth.Org, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return auth.Org{}, apperr.Validation("name is required")
	}
	o, ok := m.byID[tenantID]
	if !ok {
		return auth.Org{}, apperr.NotFound("organization")
	}
	o.Name = name
	if in.ApplyBranding {
		o.ReportHeader = strings.TrimSpace(in.ReportHeader)
		o.ReportFooter = strings.TrimSpace(in.ReportFooter)
	}
	if in.Currency != "" {
		o.Currency = in.Currency
	}
	if in.MFARequired != nil {
		o.MFARequired = *in.MFARequired
	}
	m.byID[tenantID] = o
	return o, nil
}

func (m *memOrgs) SetLogoKey(_ context.Context, tenantID, key string) (auth.Org, error) {
	o, ok := m.byID[tenantID]
	if !ok {
		return auth.Org{}, apperr.NotFound("organization")
	}
	o.LogoKey = key
	o.HasLogo = key != ""
	m.byID[tenantID] = o
	return o, nil
}

func TestPatchOrgUpdatesName(t *testing.T) {
	jwt := auth.NewJWTManager("test-secret", time.Hour)
	tok, err := jwt.Sign(auth.Principal{
		UserID: "usr_a", TenantID: "org_a", Email: "a@example.com", Roles: []string{auth.RoleAdmin},
	})
	if err != nil {
		t.Fatal(err)
	}
	orgs := &memOrgs{byID: map[string]auth.Org{
		"org_a": {ID: "org_a", Name: "Old Name", Plan: "starter"},
	}}
	h := v1.NewHandler(v1.Dependencies{
		Auth: jwt,
		Orgs: orgs,
	})

	req := httptest.NewRequest(http.MethodPatch, "/api/v1/orgs", strings.NewReader(`{"name":"Atlas Transport"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+tok.AccessToken)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var got auth.Org
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if got.Name != "Atlas Transport" || got.ID != "org_a" {
		t.Fatalf("unexpected org %+v", got)
	}
}

func TestPatchOrgRequiresName(t *testing.T) {
	jwt := auth.NewJWTManager("test-secret", time.Hour)
	tok, err := jwt.Sign(auth.Principal{
		UserID: "usr_a", TenantID: "org_a", Email: "a@example.com", Roles: []string{auth.RoleAdmin},
	})
	if err != nil {
		t.Fatal(err)
	}
	orgs := &memOrgs{byID: map[string]auth.Org{
		"org_a": {ID: "org_a", Name: "Old Name", Plan: "starter"},
	}}
	h := v1.NewHandler(v1.Dependencies{
		Auth: jwt,
		Orgs: orgs,
	})

	req := httptest.NewRequest(http.MethodPatch, "/api/v1/orgs", strings.NewReader(`{"name":"  "}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+tok.AccessToken)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest && rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
}
