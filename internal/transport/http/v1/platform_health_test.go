package v1_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/outbox"
	"github.com/ostoul/ostoul-api/internal/platformcontrol"
	platformauth "github.com/ostoul/ostoul-api/internal/platformcontrol/auth"
	v1 "github.com/ostoul/ostoul-api/internal/transport/http/v1"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

type memPlatformHealth struct {
	agg   platformcontrol.FleetHealthAggregates
	ing   platformcontrol.IngestionStats
	hist  platformcontrol.IngestionHistory
	cands []platformcontrol.TenantHealthCandidate
}

func (m *memPlatformHealth) FleetAggregates(context.Context) (platformcontrol.FleetHealthAggregates, error) {
	return m.agg, nil
}
func (m *memPlatformHealth) Ingestion(context.Context) (platformcontrol.IngestionStats, error) {
	return m.ing, nil
}
func (m *memPlatformHealth) IngestionHistory(_ context.Context, hours int) (platformcontrol.IngestionHistory, error) {
	h := m.hist
	if h.Hours == 0 {
		h.Hours = hours
	}
	if h.BucketSec == 0 {
		h.BucketSec = 3600
	}
	if h.Source == "" {
		h.Source = "event_outbox_event_dlq"
	}
	if h.AsOf.IsZero() {
		h.AsOf = time.Now().UTC()
	}
	return h, nil
}
func (m *memPlatformHealth) ListHealthCandidates(context.Context) ([]platformcontrol.TenantHealthCandidate, error) {
	return m.cands, nil
}

type memDLQ struct {
	mu      sync.Mutex
	entries map[string]outbox.DLQEntry
}

func (m *memDLQ) ensure() {
	if m.entries == nil {
		m.entries = map[string]outbox.DLQEntry{}
	}
}

func (m *memDLQ) List(_ context.Context, tenantID, status string, _ int) ([]outbox.DLQEntry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure()
	var out []outbox.DLQEntry
	for _, e := range m.entries {
		if tenantID != "" && e.TenantID != tenantID {
			continue
		}
		if status != "" && status != "all" && e.Status != status {
			continue
		}
		out = append(out, e)
	}
	return out, nil
}

func (m *memDLQ) Get(_ context.Context, id string) (outbox.DLQEntry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure()
	e, ok := m.entries[id]
	if !ok {
		return outbox.DLQEntry{}, apperr.NotFound("dlq")
	}
	return e, nil
}

func (m *memDLQ) Replay(_ context.Context, tenantID, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure()
	e, ok := m.entries[id]
	if !ok || (tenantID != "" && e.TenantID != tenantID) {
		return apperr.NotFound("dlq")
	}
	if e.Status != outbox.DLQStatusPending {
		return apperr.Conflict("dlq entry is not pending")
	}
	e.Status = outbox.DLQStatusReplayed
	m.entries[id] = e
	return nil
}

func (m *memDLQ) Discard(_ context.Context, tenantID, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure()
	e, ok := m.entries[id]
	if !ok || (tenantID != "" && e.TenantID != tenantID) {
		return apperr.NotFound("dlq")
	}
	if e.Status != outbox.DLQStatusPending {
		return apperr.Conflict("dlq entry is not pending")
	}
	e.Status = outbox.DLQStatusDiscarded
	m.entries[id] = e
	return nil
}

func healthHandler(t *testing.T, health platformcontrol.PlatformHealth, dlq v1.DLQOperator, auditor platformcontrol.Auditor, roles []string) (*v1.Handler, *platformauth.JWTManager, platformcontrol.Principal) {
	t.Helper()
	jwt := platformauth.NewJWTManager("health-test-secret", platformcontrol.DefaultAccessTTL)
	if len(roles) == 0 {
		roles = []string{platformcontrol.RoleOwner}
	}
	p := platformcontrol.Principal{
		OperatorID: "pop_ops", Email: "ops@ostoul.com", Name: "Ops",
		Roles: roles, MFAVerified: true,
	}
	authSvc := &platformauth.AppService{JWT: jwt}
	h := v1.NewHandler(v1.Dependencies{
		PlatformEnabled:       true,
		PlatformAuth:          authSvc,
		PlatformAuthenticator: jwt,
		PlatformAuditor:       auditor,
		PlatformHealth:        health,
		DLQ:                   dlq,
		ReadyCheck:            func(context.Context) error { return nil },
	})
	return h, jwt, p
}

func TestPlatformHealthSummary(t *testing.T) {
	now := time.Now().UTC()
	health := &memPlatformHealth{
		agg: platformcontrol.FleetHealthAggregates{
			TenantTotal: 3, TenantActive: 2, TenantTrialing: 1, TenantSuspended: 0,
			DeviceTotal: 10, DeviceOnline: 8, DeviceStale: 1, DeviceOffline: 1,
		},
		ing: platformcontrol.IngestionStats{OutboxPending: 2, DLQPending: 1, OldestOutboxAgeSec: 30},
		cands: []platformcontrol.TenantHealthCandidate{
			{ID: "org_ok", Name: "Ok", Plan: "starter", SubscriptionStatus: "active", Online: 5, DeviceCount: 5, LastMessageAt: &now},
			{ID: "org_deg", Name: "Deg", Plan: "starter", SubscriptionStatus: "past_due", Online: 5, DeviceCount: 5, LastMessageAt: &now},
			{ID: "org_crit", Name: "Crit", Plan: "starter", SubscriptionStatus: "suspended", Online: 0, Offline: 6, DeviceCount: 6, LastMessageAt: &now},
		},
	}
	h, jwt, p := healthHandler(t, health, nil, nil, nil)
	access, _ := jwt.Sign(p)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/platform/health/summary", nil)
	req.Header.Set("Authorization", "Bearer "+access.AccessToken)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var out platformcontrol.PlatformHealthSummary
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Tenants.Total != 3 || out.Tenants.Active != 2 || out.Tenants.Degraded < 1 || out.Tenants.Critical < 1 {
		t.Fatalf("tenants %+v", out.Tenants)
	}
	if out.Devices.Total != 10 || out.Ingestion.DLQPending != 1 {
		t.Fatalf("devices/ingestion %+v %+v", out.Devices, out.Ingestion)
	}
	if out.Services.API != "ready" || out.Services.Database != "ready" {
		t.Fatalf("services %+v", out.Services)
	}
}

func TestPlatformHealthDegraded(t *testing.T) {
	now := time.Now().UTC()
	health := &memPlatformHealth{
		cands: []platformcontrol.TenantHealthCandidate{
			{ID: "org_ok", Name: "Ok", Plan: "starter", SubscriptionStatus: "active", Online: 5, DeviceCount: 5, LastMessageAt: &now},
			{ID: "org_deg", Name: "Deg", Plan: "starter", SubscriptionStatus: "past_due", Online: 5, DeviceCount: 5, LastMessageAt: &now},
		},
	}
	h, jwt, p := healthHandler(t, health, nil, nil, []string{platformcontrol.RoleSupport})
	access, _ := jwt.Sign(p)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/platform/health/tenants/degraded", nil)
	req.Header.Set("Authorization", "Bearer "+access.AccessToken)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var out struct {
		Items []platformcontrol.DegradedTenant `json:"items"`
		Count int                              `json:"count"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || len(out.Items) != 1 || out.Items[0].ID != "org_deg" {
		t.Fatalf("degraded %+v", out)
	}
}

func TestPlatformHealthIngestionRequiresOps(t *testing.T) {
	health := &memPlatformHealth{ing: platformcontrol.IngestionStats{OutboxPending: 1}}
	h, jwt, p := healthHandler(t, health, nil, nil, []string{platformcontrol.RoleSupport})
	access, _ := jwt.Sign(p)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/platform/health/ingestion", nil)
	req.Header.Set("Authorization", "Bearer "+access.AccessToken)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("support expected 403, got %d", rec.Code)
	}

	p.Roles = []string{platformcontrol.RoleOps}
	access, _ = jwt.Sign(p)
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/platform/health/ingestion", nil)
	req.Header.Set("Authorization", "Bearer "+access.AccessToken)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("ops expected 200, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestPlatformHealthIngestionHistory(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Hour)
	health := &memPlatformHealth{
		hist: platformcontrol.IngestionHistory{
			AsOf:      now,
			Hours:     24,
			BucketSec: 3600,
			Source:    "event_outbox_event_dlq",
			Buckets: []platformcontrol.IngestionHistoryBucket{
				{
					Start:           now.Add(-23 * time.Hour),
					End:             now.Add(-22 * time.Hour),
					OutboxPending:   2,
					DLQPending:      1,
					OutboxProcessed: 10,
				},
			},
		},
	}
	h, jwt, p := healthHandler(t, health, nil, nil, []string{platformcontrol.RoleOps})
	access, _ := jwt.Sign(p)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/platform/health/ingestion/history?hours=24", nil)
	req.Header.Set("Authorization", "Bearer "+access.AccessToken)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("history status %d %s", rec.Code, rec.Body.String())
	}
	var out platformcontrol.IngestionHistory
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Source != "event_outbox_event_dlq" || len(out.Buckets) != 1 {
		t.Fatalf("history %+v", out)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/platform/health/ingestion/history?hours=0", nil)
	req.Header.Set("Authorization", "Bearer "+access.AccessToken)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest && rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid hours expected 400/422, got %d", rec.Code)
	}
}

func TestPlatformDLQListReplayDiscard(t *testing.T) {
	dlq := &memDLQ{entries: map[string]outbox.DLQEntry{
		"dlq_1": {
			ID: "dlq_1", TenantID: "org_acme", Reason: "boom", Attempts: 3,
			Status: outbox.DLQStatusPending, ConsumerName: "worker", CreatedAt: time.Now().UTC(),
			Payload: []byte(`{"type":"x"}`),
		},
	}}
	auditor := &memAuditor{}
	h, jwt, p := healthHandler(t, nil, dlq, auditor, []string{platformcontrol.RoleOps})
	access, _ := jwt.Sign(p)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/platform/dlq", nil)
	req.Header.Set("Authorization", "Bearer "+access.AccessToken)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("list status %d %s", rec.Code, rec.Body.String())
	}

	// Replay without step-up → 403
	raw, _ := json.Marshal(map[string]any{"reason": "retry poison"})
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/v1/platform/dlq/dlq_1/replay", bytes.NewReader(raw))
	req.Header.Set("Authorization", "Bearer "+access.AccessToken)
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("replay without step-up expected 403, got %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/v1/platform/dlq/dlq_1/replay", bytes.NewReader(raw))
	req.Header.Set("Authorization", "Bearer "+access.AccessToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(platformauth.HeaderMFAStepUp, stepUpHeader(t, jwt, p))
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("replay status %d %s", rec.Code, rec.Body.String())
	}
	auditor.mu.Lock()
	if len(auditor.entries) != 1 || auditor.entries[0].Action != "platform.dlq.replay" {
		auditor.mu.Unlock()
		t.Fatalf("audit %+v", auditor.entries)
	}
	if auditor.entries[0].TargetTenantID != "org_acme" {
		auditor.mu.Unlock()
		t.Fatalf("target tenant %s", auditor.entries[0].TargetTenantID)
	}
	auditor.mu.Unlock()

	// Insert another for discard
	dlq.mu.Lock()
	dlq.entries["dlq_2"] = outbox.DLQEntry{
		ID: "dlq_2", TenantID: "org_b", Status: outbox.DLQStatusPending, Reason: "drop",
		CreatedAt: time.Now().UTC(),
	}
	dlq.mu.Unlock()

	raw, _ = json.Marshal(map[string]any{"reason": "poison message"})
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/v1/platform/dlq/dlq_2/discard", bytes.NewReader(raw))
	req.Header.Set("Authorization", "Bearer "+access.AccessToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(platformauth.HeaderMFAStepUp, stepUpHeader(t, jwt, p))
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("discard status %d %s", rec.Code, rec.Body.String())
	}
}

func TestPlatformDLQForbiddenForSupport(t *testing.T) {
	dlq := &memDLQ{entries: map[string]outbox.DLQEntry{}}
	h, jwt, p := healthHandler(t, nil, dlq, nil, []string{platformcontrol.RoleSupport})
	access, _ := jwt.Sign(p)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/platform/dlq", nil)
	req.Header.Set("Authorization", "Bearer "+access.AccessToken)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rec.Code)
	}
}
