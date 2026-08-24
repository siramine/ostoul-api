package v1_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/platform/ratelimit"
	"github.com/ostoul/ostoul-api/internal/platformcontrol"
	platformauth "github.com/ostoul/ostoul-api/internal/platformcontrol/auth"
	v1 "github.com/ostoul/ostoul-api/internal/transport/http/v1"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/paging"
)

type phase6MemAudit struct {
	mu      sync.Mutex
	byID    map[string]platformcontrol.AuditEntry
	entries []platformcontrol.AuditRecordInput
}

func (m *phase6MemAudit) Record(_ context.Context, in platformcontrol.AuditRecordInput) (platformcontrol.AuditEntry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.byID == nil {
		m.byID = map[string]platformcontrol.AuditEntry{}
	}
	m.entries = append(m.entries, in)
	e := platformcontrol.AuditEntry{
		ID: "pa_" + in.Action, OperatorID: in.OperatorID, OperatorEmail: in.OperatorEmail,
		Action: in.Action, TargetResource: in.TargetResource, Reason: in.Reason,
		BeforeData: in.BeforeData, AfterData: in.AfterData, OccurredAt: time.Now().UTC(),
	}
	m.byID[e.ID] = e
	return e, nil
}

func (m *phase6MemAudit) List(_ context.Context, f platformcontrol.PlatformAuditListFilter) (paging.Result[platformcontrol.AuditEntry], error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	items := make([]platformcontrol.AuditEntry, 0, len(m.byID))
	for _, e := range m.byID {
		if f.Action != "" && !strings.Contains(strings.ToLower(e.Action), strings.ToLower(f.Action)) {
			continue
		}
		if f.OperatorID != "" && e.OperatorID != f.OperatorID {
			continue
		}
		if f.TargetTenantID != "" && e.TargetTenantID != f.TargetTenantID {
			continue
		}
		if f.From != nil && !f.From.IsZero() && e.OccurredAt.Before(f.From.UTC()) {
			continue
		}
		if f.To != nil && !f.To.IsZero() && e.OccurredAt.After(f.To.UTC()) {
			continue
		}
		items = append(items, e)
	}
	return paging.NewResult(items, len(items), f.Params), nil
}

func (m *phase6MemAudit) Get(_ context.Context, id string) (platformcontrol.AuditEntry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.byID[id]
	if !ok {
		return platformcontrol.AuditEntry{}, apperr.NotFound("platform audit entry")
	}
	return e, nil
}

type phase6MemOps struct {
	mu   sync.Mutex
	byID map[string]platformcontrol.OperatorAccount
}

func (m *phase6MemOps) ensure() {
	if m.byID == nil {
		m.byID = map[string]platformcontrol.OperatorAccount{}
	}
}

func (m *phase6MemOps) List(_ context.Context, f platformcontrol.OperatorListFilter) (paging.Result[platformcontrol.OperatorAccount], error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure()
	items := make([]platformcontrol.OperatorAccount, 0, len(m.byID))
	for _, op := range m.byID {
		items = append(items, op)
	}
	return paging.NewResult(items, len(items), f.Params), nil
}

func (m *phase6MemOps) Get(_ context.Context, id string) (platformcontrol.OperatorAccount, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure()
	op, ok := m.byID[id]
	if !ok {
		return platformcontrol.OperatorAccount{}, apperr.NotFound("platform operator")
	}
	return op, nil
}

func (m *phase6MemOps) Create(_ context.Context, in platformcontrol.CreateOperatorInput) (platformcontrol.OperatorAccount, error) {
	if err := platformcontrol.ValidateCreateOperator(in); err != nil {
		return platformcontrol.OperatorAccount{}, apperr.Validation(err.Error())
	}
	roles, msg := platformcontrol.NormalizeOperatorRoles(in.Roles)
	if msg != "" {
		return platformcontrol.OperatorAccount{}, apperr.Validation(msg)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure()
	now := time.Now().UTC()
	op := platformcontrol.OperatorAccount{
		ID: "pop_new", Email: in.Email, Name: in.Name, Roles: roles,
		Status: platformcontrol.StatusActive, CreatedAt: now, UpdatedAt: now,
	}
	m.byID[op.ID] = op
	return op, nil
}

func (m *phase6MemOps) Patch(_ context.Context, id string, in platformcontrol.PatchOperatorInput) (platformcontrol.OperatorAccount, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure()
	op, ok := m.byID[id]
	if !ok {
		return platformcontrol.OperatorAccount{}, apperr.NotFound("platform operator")
	}
	if in.Name != nil {
		op.Name = *in.Name
	}
	if in.Roles != nil {
		op.Roles = append([]string(nil), (*in.Roles)...)
	}
	if in.ForcePasswordReset != nil {
		op.PasswordResetRequired = *in.ForcePasswordReset
	}
	op.UpdatedAt = time.Now().UTC()
	m.byID[id] = op
	return op, nil
}

func (m *phase6MemOps) Disable(_ context.Context, id string) (platformcontrol.OperatorAccount, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure()
	op, ok := m.byID[id]
	if !ok {
		return platformcontrol.OperatorAccount{}, apperr.NotFound("platform operator")
	}
	op.Status = platformcontrol.StatusDisabled
	op.UpdatedAt = time.Now().UTC()
	m.byID[id] = op
	return op, nil
}

func (m *phase6MemOps) CountActiveOwners(_ context.Context) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure()
	n := 0
	for _, op := range m.byID {
		if platformcontrol.IsActiveOwner(op) {
			n++
		}
	}
	return n, nil
}

func phase6Handler(t *testing.T, audit *phase6MemAudit, ops *phase6MemOps, extra v1.Dependencies) (*v1.Handler, *platformauth.JWTManager, platformcontrol.Principal) {
	t.Helper()
	jwt := platformauth.NewJWTManager("phase6-test-secret", platformcontrol.DefaultAccessTTL)
	p := platformcontrol.Principal{
		OperatorID: "pop_owner", Email: "ops@ostoul.com", Name: "Ops",
		Roles: []string{platformcontrol.RoleOwner}, MFAVerified: true,
	}
	deps := v1.Dependencies{
		PlatformEnabled:       true,
		PlatformAuth:          &platformauth.AppService{JWT: jwt},
		PlatformAuthenticator: jwt,
		PlatformAuditor:       audit,
		PlatformAuditLog:      audit,
		PlatformOperators:     ops,
	}
	if extra.PlatformIPAllowlist != nil {
		deps.PlatformIPAllowlist = extra.PlatformIPAllowlist
	}
	if extra.PlatformCORSOrigins != nil {
		deps.PlatformCORSOrigins = extra.PlatformCORSOrigins
	}
	if extra.PlatformLoginLimiter != nil {
		deps.PlatformLoginLimiter = extra.PlatformLoginLimiter
	}
	return v1.NewHandler(deps), jwt, p
}

func TestPlatformListAuditRBAC(t *testing.T) {
	audit := &phase6MemAudit{byID: map[string]platformcontrol.AuditEntry{
		"pa_1": {ID: "pa_1", Action: "platform.tenant.suspend", OperatorEmail: "ops@ostoul.com", OccurredAt: time.Now().UTC()},
	}}
	h, jwt, owner := phase6Handler(t, audit, &phase6MemOps{}, v1.Dependencies{})
	access, _ := jwt.Sign(owner)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/platform/audit", nil)
	req.Header.Set("Authorization", "Bearer "+access.AccessToken)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("owner audit list: %d %s", rec.Code, rec.Body.String())
	}

	support := owner
	support.OperatorID = "pop_support"
	support.Roles = []string{platformcontrol.RoleSupport}
	supTok, _ := jwt.Sign(support)
	rec2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodGet, "/api/v1/platform/audit/pa_1", nil)
	req2.Header.Set("Authorization", "Bearer "+supTok.AccessToken)
	h.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("support get audit: %d", rec2.Code)
	}

	noPerm := owner
	noPerm.Roles = nil
	badTok, _ := jwt.Sign(noPerm)
	rec3 := httptest.NewRecorder()
	req3 := httptest.NewRequest(http.MethodGet, "/api/v1/platform/audit", nil)
	req3.Header.Set("Authorization", "Bearer "+badTok.AccessToken)
	h.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusForbidden {
		t.Fatalf("no roles audit: want 403 got %d", rec3.Code)
	}
}

func TestPlatformListAuditDateRangeFilter(t *testing.T) {
	now := time.Date(2026, 8, 20, 12, 0, 0, 0, time.UTC)
	audit := &phase6MemAudit{byID: map[string]platformcontrol.AuditEntry{
		"pa_old": {
			ID: "pa_old", Action: "platform.tenant.suspend", OperatorEmail: "ops@ostoul.com",
			OccurredAt: now.Add(-72 * time.Hour),
		},
		"pa_mid": {
			ID: "pa_mid", Action: "platform.tenant.create", OperatorEmail: "ops@ostoul.com",
			OccurredAt: now.Add(-24 * time.Hour),
		},
		"pa_new": {
			ID: "pa_new", Action: "platform.tenant.reactivate", OperatorEmail: "ops@ostoul.com",
			OccurredAt: now,
		},
	}}
	h, jwt, owner := phase6Handler(t, audit, &phase6MemOps{}, v1.Dependencies{})
	access, _ := jwt.Sign(owner)

	from := now.Add(-48 * time.Hour).Format(time.RFC3339)
	to := now.Add(-1 * time.Hour).Format(time.RFC3339)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/platform/audit?from="+from+"&to="+to, nil)
	req.Header.Set("Authorization", "Bearer "+access.AccessToken)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("audit date range: %d %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Items []platformcontrol.AuditEntry `json:"items"`
		Total int                          `json:"total"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Total != 1 || len(body.Items) != 1 || body.Items[0].ID != "pa_mid" {
		t.Fatalf("want pa_mid only, got total=%d items=%v", body.Total, body.Items)
	}
}

func TestPlatformOperatorCRUD(t *testing.T) {
	ops := &phase6MemOps{byID: map[string]platformcontrol.OperatorAccount{
		"pop_owner": {
			ID: "pop_owner", Email: "ops@ostoul.com", Name: "Ops", Roles: []string{platformcontrol.RoleOwner},
			Status: platformcontrol.StatusActive, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
		},
		"pop_support": {
			ID: "pop_support", Email: "support@ostoul.com", Name: "Support", Roles: []string{platformcontrol.RoleSupport},
			Status: platformcontrol.StatusActive, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
		},
	}}
	audit := &phase6MemAudit{}
	h, jwt, owner := phase6Handler(t, audit, ops, v1.Dependencies{})
	access, _ := jwt.Sign(owner)

	// Support cannot list operators
	support := owner
	support.Roles = []string{platformcontrol.RoleSupport}
	supTok, _ := jwt.Sign(support)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/platform/operators", nil)
	req.Header.Set("Authorization", "Bearer "+supTok.AccessToken)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("support list operators: want 403 got %d", rec.Code)
	}

	// Owner lists
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/platform/operators", nil)
	req.Header.Set("Authorization", "Bearer "+access.AccessToken)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("owner list: %d %s", rec.Code, rec.Body.String())
	}

	// Create requires step-up
	raw, _ := json.Marshal(map[string]any{
		"email": "new@ostoul.com", "name": "New Op", "password": "super-secret-12",
		"roles": []string{platformcontrol.RoleOps}, "reason": "onboard ops",
	})
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/v1/platform/operators", bytes.NewReader(raw))
	req.Header.Set("Authorization", "Bearer "+access.AccessToken)
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("create without step-up: want 403 got %d", rec.Code)
	}

	step, _, err := jwt.SignMFA(owner, platformauth.TokenUseMFAStepUp)
	if err != nil {
		t.Fatal(err)
	}
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/v1/platform/operators", bytes.NewReader(raw))
	req.Header.Set("Authorization", "Bearer "+access.AccessToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(platformauth.HeaderMFAStepUp, step)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}

	// Disable support with step-up
	disRaw, _ := json.Marshal(map[string]any{"reason": "left company"})
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/v1/platform/operators/pop_support/disable", bytes.NewReader(disRaw))
	req.Header.Set("Authorization", "Bearer "+access.AccessToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(platformauth.HeaderMFAStepUp, step)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("disable: %d %s", rec.Code, rec.Body.String())
	}

	// Cannot disable self
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/v1/platform/operators/pop_owner/disable", bytes.NewReader(disRaw))
	req.Header.Set("Authorization", "Bearer "+access.AccessToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(platformauth.HeaderMFAStepUp, step)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("self-disable: want 422 got %d body %s", rec.Code, rec.Body.String())
	}

	audit.mu.Lock()
	defer audit.mu.Unlock()
	if len(audit.entries) < 2 {
		t.Fatalf("expected create+disable audit, got %d", len(audit.entries))
	}
}

func TestPlatformIPAllowlistRejects(t *testing.T) {
	audit := &phase6MemAudit{byID: map[string]platformcontrol.AuditEntry{
		"pa_1": {ID: "pa_1", Action: "platform.tenant.create", OccurredAt: time.Now().UTC()},
	}}
	h, jwt, owner := phase6Handler(t, audit, &phase6MemOps{}, v1.Dependencies{
		PlatformIPAllowlist: []string{"10.0.0.0/8"},
	})
	access, _ := jwt.Sign(owner)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/platform/audit", nil)
	req.Header.Set("Authorization", "Bearer "+access.AccessToken)
	req.RemoteAddr = "203.0.113.10:12345"
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("want 403 for IP outside allowlist, got %d", rec.Code)
	}

	rec2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodGet, "/api/v1/platform/audit", nil)
	req2.Header.Set("Authorization", "Bearer "+access.AccessToken)
	req2.RemoteAddr = "10.1.2.3:9999"
	h.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("want 200 for allowed IP, got %d %s", rec2.Code, rec2.Body.String())
	}
}

func TestPlatformCORSOriginAndAppHeader(t *testing.T) {
	audit := &phase6MemAudit{byID: map[string]platformcontrol.AuditEntry{
		"pa_1": {ID: "pa_1", Action: "platform.tenant.create", OccurredAt: time.Now().UTC()},
	}}
	h, jwt, owner := phase6Handler(t, audit, &phase6MemOps{}, v1.Dependencies{
		PlatformCORSOrigins: []string{"https://control.example.com"},
	})
	access, _ := jwt.Sign(owner)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/platform/audit", nil)
	req.Header.Set("Authorization", "Bearer "+access.AccessToken)
	req.Header.Set("Origin", "https://fleet.example.com")
	req.Header.Set("X-Ostoul-App", "ostoul-control/0.1.0")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("fleet origin: want 403 got %d", rec.Code)
	}

	rec2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodGet, "/api/v1/platform/audit", nil)
	req2.Header.Set("Authorization", "Bearer "+access.AccessToken)
	req2.Header.Set("Origin", "https://control.example.com")
	h.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusForbidden {
		t.Fatalf("missing app header: want 403 got %d", rec2.Code)
	}

	rec3 := httptest.NewRecorder()
	req3 := httptest.NewRequest(http.MethodGet, "/api/v1/platform/audit", nil)
	req3.Header.Set("Authorization", "Bearer "+access.AccessToken)
	req3.Header.Set("Origin", "https://control.example.com")
	req3.Header.Set("X-Ostoul-App", "ostoul-control/0.1.0")
	h.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusOK {
		t.Fatalf("control origin+app: want 200 got %d %s", rec3.Code, rec3.Body.String())
	}
}

func TestPlatformLoginRateLimit(t *testing.T) {
	lim := ratelimit.New(time.Minute, 2)
	h, _, _ := phase6Handler(t, &phase6MemAudit{}, &phase6MemOps{}, v1.Dependencies{
		PlatformLoginLimiter: lim,
	})
	body := []byte(`{"email":"ops@ostoul.com","password":"wrong-password-12"}`)
	for i := 0; i < 2; i++ {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/platform/auth/login", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.RemoteAddr = "192.0.2.10:1"
		h.ServeHTTP(rec, req)
		if rec.Code == http.StatusTooManyRequests {
			t.Fatalf("hit %d should not be rate limited yet", i)
		}
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/platform/auth/login", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "192.0.2.10:1"
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("want rate limit 429, got %d", rec.Code)
	}
}
