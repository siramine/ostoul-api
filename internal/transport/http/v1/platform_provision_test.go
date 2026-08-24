package v1_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/bootstrap"
	"github.com/ostoul/ostoul-api/internal/platformcontrol"
	platformauth "github.com/ostoul/ostoul-api/internal/platformcontrol/auth"
	v1 "github.com/ostoul/ostoul-api/internal/transport/http/v1"
	"github.com/ostoul/ostoul-api/pkg/paging"
)

type memAuditor struct {
	mu      sync.Mutex
	entries []platformcontrol.AuditRecordInput
}

func (m *memAuditor) Record(_ context.Context, in platformcontrol.AuditRecordInput) (platformcontrol.AuditEntry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.entries = append(m.entries, in)
	return platformcontrol.AuditEntry{ID: "pa_test", Action: in.Action, TargetTenantID: in.TargetTenantID}, nil
}

type memTenants struct{}

func (memTenants) List(context.Context, platformcontrol.ListTenantsFilter) (paging.Result[platformcontrol.TenantSummary], error) {
	return paging.Result[platformcontrol.TenantSummary]{}, nil
}
func (memTenants) Get(_ context.Context, id string) (platformcontrol.TenantSummary, error) {
	return platformcontrol.TenantSummary{
		ID: id, Name: "Acme Fleet", Plan: "professional", Status: "trialing",
		CreatedAt: time.Now().UTC(), Counts: platformcontrol.TenantCounts{},
	}, nil
}
func (memTenants) Patch(_ context.Context, id string, _ platformcontrol.TenantPatch) (platformcontrol.TenantSummary, error) {
	return platformcontrol.TenantSummary{
		ID: id, Name: "Acme Fleet", Plan: "professional", Status: "trialing",
		CreatedAt: time.Now().UTC(), Counts: platformcontrol.TenantCounts{},
	}, nil
}
func (memTenants) ListAudit(context.Context, string, platformcontrol.AuditListFilter) (paging.Result[platformcontrol.TenantAuditEntry], error) {
	return paging.Result[platformcontrol.TenantAuditEntry]{}, nil
}
func (memTenants) PendingDLQCount(context.Context, string) (int, error) { return 0, nil }
func (memTenants) LastDeviceMessageAt(context.Context, string) (*time.Time, error) {
	return nil, nil
}

func provisionHandler(t *testing.T, bootstrapFn func(context.Context, bootstrap.Options) (bootstrap.Result, error), auditor platformcontrol.Auditor) (*v1.Handler, *platformauth.JWTManager, platformcontrol.Principal) {
	t.Helper()
	jwt := platformauth.NewJWTManager("provision-test-secret", platformcontrol.DefaultAccessTTL)
	p := platformcontrol.Principal{
		OperatorID: "pop_owner", Email: "ops@ostoul.com", Name: "Ops",
		Roles: []string{platformcontrol.RoleOwner}, MFAVerified: true,
	}
	authSvc := &platformauth.AppService{JWT: jwt}
	h := v1.NewHandler(v1.Dependencies{
		PlatformEnabled:       true,
		PlatformAuth:          authSvc,
		PlatformAuthenticator: jwt,
		PlatformAuditor:       auditor,
		PlatformTenants:       memTenants{},
		PlatformBootstrap:     bootstrapFn,
	})
	return h, jwt, p
}

func stepUpHeader(t *testing.T, jwt *platformauth.JWTManager, p platformcontrol.Principal) string {
	t.Helper()
	tok, _, err := jwt.SignMFA(p, platformauth.TokenUseMFAStepUp)
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

func TestPlatformCreateTenantHappyPath(t *testing.T) {
	auditor := &memAuditor{}
	var gotOpts bootstrap.Options
	h, jwt, p := provisionHandler(t, func(_ context.Context, opts bootstrap.Options) (bootstrap.Result, error) {
		gotOpts = opts
		return bootstrap.Result{TenantID: "org_acme", UserID: "usr_admin", Email: opts.Email, Plan: "professional", Role: "Admin"}, nil
	}, auditor)

	access, err := jwt.Sign(p)
	if err != nil {
		t.Fatal(err)
	}
	body := map[string]any{
		"tenant": map[string]any{
			"name": "Acme Fleet", "plan": "professional", "defaultLocale": "fr",
			"timezone": "Africa/Casablanca", "countryCode": "MA", "currency": "MAD",
		},
		"subscription": map[string]any{
			"status": "trialing", "trialEndsAt": time.Now().UTC().Add(30 * 24 * time.Hour).Format(time.RFC3339),
		},
		"initialAdmin": map[string]any{
			"email": "admin@acme.ma", "name": "Fleet Admin", "inviteOnly": true,
		},
		"reason": "Sales contract #1234",
	}
	raw, _ := json.Marshal(body)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/platform/tenants", bytes.NewReader(raw))
	req.Header.Set("Authorization", "Bearer "+access.AccessToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(platformauth.HeaderMFAStepUp, stepUpHeader(t, jwt, p))
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	if !gotOpts.InviteOnly || gotOpts.TenantName != "Acme Fleet" {
		t.Fatalf("unexpected opts %+v", gotOpts)
	}
	auditor.mu.Lock()
	defer auditor.mu.Unlock()
	if len(auditor.entries) != 1 || auditor.entries[0].Action != "platform.tenant.create" {
		t.Fatalf("audit %+v", auditor.entries)
	}
	if auditor.entries[0].Reason != "Sales contract #1234" {
		t.Fatalf("reason %q", auditor.entries[0].Reason)
	}
}

func TestPlatformCreateTenantRequiresStepUp(t *testing.T) {
	h, jwt, p := provisionHandler(t, func(context.Context, bootstrap.Options) (bootstrap.Result, error) {
		t.Fatal("bootstrap should not run")
		return bootstrap.Result{}, nil
	}, &memAuditor{})
	access, _ := jwt.Sign(p)
	raw, _ := json.Marshal(map[string]any{
		"tenant":       map[string]any{"name": "X", "plan": "starter"},
		"initialAdmin": map[string]any{"email": "a@x.com", "name": "A", "inviteOnly": true},
		"reason":       "needed",
	})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/platform/tenants", bytes.NewReader(raw))
	req.Header.Set("Authorization", "Bearer "+access.AccessToken)
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 without step-up, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestPlatformCreateTenantRequiresReason(t *testing.T) {
	h, jwt, p := provisionHandler(t, func(context.Context, bootstrap.Options) (bootstrap.Result, error) {
		t.Fatal("bootstrap should not run")
		return bootstrap.Result{}, nil
	}, &memAuditor{})
	access, _ := jwt.Sign(p)
	raw, _ := json.Marshal(map[string]any{
		"tenant":       map[string]any{"name": "X", "plan": "starter"},
		"initialAdmin": map[string]any{"email": "a@x.com", "name": "A", "inviteOnly": true},
	})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/platform/tenants", bytes.NewReader(raw))
	req.Header.Set("Authorization", "Bearer "+access.AccessToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(platformauth.HeaderMFAStepUp, stepUpHeader(t, jwt, p))
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest && rec.Code != http.StatusUnprocessableEntity {
		// apperr validation typically 400
		if rec.Code != 400 {
			t.Fatalf("expected validation error, got %d %s", rec.Code, rec.Body.String())
		}
	}
}

func TestPlatformCreateTenantDuplicateEmail(t *testing.T) {
	h, jwt, p := provisionHandler(t, func(context.Context, bootstrap.Options) (bootstrap.Result, error) {
		return bootstrap.Result{}, bootstrap.ErrEmailExists
	}, &memAuditor{})
	access, _ := jwt.Sign(p)
	raw, _ := json.Marshal(map[string]any{
		"tenant":       map[string]any{"name": "X", "plan": "starter"},
		"initialAdmin": map[string]any{"email": "dup@x.com", "name": "A", "inviteOnly": true},
		"reason":       "dup check",
	})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/platform/tenants", bytes.NewReader(raw))
	req.Header.Set("Authorization", "Bearer "+access.AccessToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(platformauth.HeaderMFAStepUp, stepUpHeader(t, jwt, p))
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestPlatformCreateTenantBootstrapErrorNoAudit(t *testing.T) {
	auditor := &memAuditor{}
	h, jwt, p := provisionHandler(t, func(context.Context, bootstrap.Options) (bootstrap.Result, error) {
		return bootstrap.Result{}, errors.New("db boom")
	}, auditor)
	access, _ := jwt.Sign(p)
	raw, _ := json.Marshal(map[string]any{
		"tenant":       map[string]any{"name": "X", "plan": "starter"},
		"initialAdmin": map[string]any{"email": "a@x.com", "name": "A", "inviteOnly": true},
		"reason":       "should fail",
	})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/platform/tenants", bytes.NewReader(raw))
	req.Header.Set("Authorization", "Bearer "+access.AccessToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(platformauth.HeaderMFAStepUp, stepUpHeader(t, jwt, p))
	h.ServeHTTP(rec, req)
	if rec.Code < 500 {
		t.Fatalf("expected 5xx, got %d", rec.Code)
	}
	auditor.mu.Lock()
	defer auditor.mu.Unlock()
	if len(auditor.entries) != 0 {
		t.Fatalf("should not audit failed provision: %+v", auditor.entries)
	}
}
