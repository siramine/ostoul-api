package v1_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/driversafety"
	v1 "github.com/ostoul/ostoul-api/internal/transport/http/v1"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/paging"
)

type memDriverSafety struct {
	mu       sync.Mutex
	scores   map[string]driversafety.DailyScore
	history  map[string][]driversafety.HistoryItem
	coaching map[string]driversafety.CoachingItem
}

func (m *memDriverSafety) ensure() {
	if m.scores == nil {
		m.scores = map[string]driversafety.DailyScore{}
	}
	if m.history == nil {
		m.history = map[string][]driversafety.HistoryItem{}
	}
	if m.coaching == nil {
		m.coaching = map[string]driversafety.CoachingItem{}
	}
}

func (m *memDriverSafety) GetSafety(_ context.Context, tenantID, driverID string) (driversafety.DailyScore, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure()
	key := tenantID + ":" + driverID
	if s, ok := m.scores[key]; ok {
		return s, nil
	}
	return driversafety.DailyScore{DriverID: driverID, Date: time.Now().UTC().Format("2006-01-02")}, nil
}

func (m *memDriverSafety) History(_ context.Context, tenantID, driverID string, _, _ time.Time) ([]driversafety.HistoryItem, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure()
	return m.history[tenantID+":"+driverID], nil
}

func (m *memDriverSafety) ListCoaching(_ context.Context, tenantID string, f driversafety.CoachingFilter) (paging.Result[driversafety.CoachingItem], error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure()
	now := time.Now().UTC()
	items := make([]driversafety.CoachingItem, 0)
	for _, c := range m.coaching {
		_ = tenantID
		if f.DriverID != "" && c.DriverID != f.DriverID {
			continue
		}
		if f.Status != "" && c.Status != f.Status {
			continue
		}
		driversafety.AttachSLA(&c, now)
		if f.SLA != "" && c.SLA.State != f.SLA {
			continue
		}
		items = append(items, c)
	}
	return paging.NewResult(items, len(items), f.Params), nil
}

func (m *memDriverSafety) CreateCoaching(_ context.Context, tenantID string, in driversafety.CreateCoachingInput) (driversafety.CoachingItem, error) {
	in, err := driversafety.NormalizeCreateCoaching(in)
	if err != nil {
		return driversafety.CoachingItem{}, err
	}
	if in.DriverID == "" {
		return driversafety.CoachingItem{}, apperr.Validation("driverId required", apperr.FieldIssue{Field: "driverId", Issue: "required"})
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure()
	now := time.Now().UTC()
	item := driversafety.CoachingItem{
		ID: "dci_" + in.DriverID, DriverID: in.DriverID, AlertID: in.AlertID,
		Status: driversafety.StatusOpen, Notes: in.Notes,
		CreatedAt: now.Format(time.RFC3339), UpdatedAt: now.Format(time.RFC3339),
	}
	driversafety.AttachSLA(&item, now)
	m.coaching[tenantID+":"+item.ID] = item
	return item, nil
}

func (m *memDriverSafety) PatchCoaching(_ context.Context, tenantID, id string, in driversafety.PatchCoachingInput) (driversafety.CoachingItem, error) {
	in, err := driversafety.NormalizePatchCoaching(in)
	if err != nil {
		return driversafety.CoachingItem{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure()
	item, ok := m.coaching[tenantID+":"+id]
	if !ok {
		return driversafety.CoachingItem{}, apperr.NotFound("coaching item")
	}
	if in.Status != nil {
		item.Status = *in.Status
	}
	if in.Notes != nil {
		item.Notes = *in.Notes
	}
	now := time.Now().UTC()
	item.UpdatedAt = now.Format(time.RFC3339)
	driversafety.AttachSLA(&item, now)
	m.coaching[tenantID+":"+id] = item
	return item, nil
}

func (m *memDriverSafety) FleetSummary(_ context.Context, tenantID string) (driversafety.FleetSummary, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure()
	today := time.Now().UTC().Format("2006-01-02")
	out := driversafety.FleetSummary{
		Date:         today,
		Explanation:  driversafety.FormulaExplanation(),
		LowestScores: []driversafety.DriverScoreBrief{},
		Coaching: driversafety.FleetCoachingSummary{
			AcknowledgeSLAHours: driversafety.AcknowledgeSLAHours,
			CompleteSLAHours:    driversafety.CompleteSLAHours,
		},
	}
	for key, s := range m.scores {
		if !strings.HasPrefix(key, tenantID+":") || s.Score == nil {
			continue
		}
		out.DriversScored++
		out.LowestScores = append(out.LowestScores, driversafety.DriverScoreBrief{
			DriverID: s.DriverID, Score: *s.Score, Date: s.Date,
		})
	}
	for key, c := range m.coaching {
		if !strings.HasPrefix(key, tenantID+":") {
			continue
		}
		switch c.Status {
		case driversafety.StatusOpen:
			out.Coaching.Open++
		case driversafety.StatusAcknowledged:
			out.Coaching.Acknowledged++
		}
	}
	return out, nil
}

func TestDriverSafetyEntitlementAndRead(t *testing.T) {
	jwt := auth.NewJWTManager("driver-safety-secret", time.Hour)
	tokStarter, err := jwt.Sign(auth.Principal{
		UserID: "user_s", TenantID: "org_starter", Email: "s@example.com", Roles: []string{"Viewer"},
	})
	if err != nil {
		t.Fatal(err)
	}
	tokEnt, err := jwt.Sign(auth.Principal{
		UserID: "user_e", TenantID: "org_ent", Email: "e@example.com", Roles: []string{"Viewer"},
	})
	if err != nil {
		t.Fatal(err)
	}
	score := 76
	mem := &memDriverSafety{
		scores: map[string]driversafety.DailyScore{
			"org_ent:drv_1": {
				DriverID: "drv_1", Date: "2026-08-13", Score: &score,
				Components: driversafety.Components{Overspeed: 2, HarshBraking: 1, Deduction: 24},
			},
		},
	}
	h := v1.NewHandler(v1.Dependencies{
		Auth: jwt,
		Membership: memMembership{roles: map[string]map[string]string{
			"user_s": {"org_starter": "Viewer"},
			"user_e": {"org_ent": "Viewer"},
		}},
		Billing: planBilling{planByTenant: map[string]string{
			"org_starter": "starter",
			"org_ent":     "enterprise",
		}},
		DriverSafety: mem,
	})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/drivers/drv_1/safety", nil)
	req.Header.Set("Authorization", "Bearer "+tokStarter.AccessToken)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("starter: status=%d body=%s", rec.Code, rec.Body.String())
	}

	req2 := httptest.NewRequest(http.MethodGet, "/api/v1/drivers/drv_1/safety", nil)
	req2.Header.Set("Authorization", "Bearer "+tokEnt.AccessToken)
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("enterprise: status=%d body=%s", rec2.Code, rec2.Body.String())
	}
	var body driversafety.DailyScore
	if err := json.NewDecoder(rec2.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Score == nil || *body.Score != 76 {
		t.Fatalf("score=%v want 76", body.Score)
	}
}

func TestDriverSafetyCoachingWrite(t *testing.T) {
	jwt := auth.NewJWTManager("driver-safety-write", time.Hour)
	tokWrite, err := jwt.Sign(auth.Principal{
		UserID: "user_m", TenantID: "org_ent", Email: "m@example.com", Roles: []string{"Manager"},
	})
	if err != nil {
		t.Fatal(err)
	}
	mem := &memDriverSafety{}
	h := v1.NewHandler(v1.Dependencies{
		Auth: jwt,
		Membership: memMembership{roles: map[string]map[string]string{
			"user_m": {"org_ent": "Manager"},
		}},
		Billing:      planBilling{planByTenant: map[string]string{"org_ent": "enterprise"}},
		DriverSafety: mem,
	})

	req := httptest.NewRequest(http.MethodPost, "/api/v1/coaching", strings.NewReader(`{"driverId":"drv_1","notes":"coach"}`))
	req.Header.Set("Authorization", "Bearer "+tokWrite.AccessToken)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create coaching: status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestSafetyFleetSummary(t *testing.T) {
	jwt := auth.NewJWTManager("driver-safety-fleet", time.Hour)
	tokEnt, err := jwt.Sign(auth.Principal{
		UserID: "user_e", TenantID: "org_ent", Email: "e@example.com", Roles: []string{"Viewer"},
	})
	if err != nil {
		t.Fatal(err)
	}
	score := 62
	mem := &memDriverSafety{
		scores: map[string]driversafety.DailyScore{
			"org_ent:drv_1": {
				DriverID: "drv_1", Date: "2026-08-20", Score: &score,
				Components: driversafety.Components{Overspeed: 3, Deduction: 38},
			},
		},
	}
	h := v1.NewHandler(v1.Dependencies{
		Auth: jwt,
		Membership: memMembership{roles: map[string]map[string]string{
			"user_e": {"org_ent": "Viewer"},
		}},
		Billing:      planBilling{planByTenant: map[string]string{"org_ent": "enterprise"}},
		DriverSafety: mem,
	})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/safety/summary", nil)
	req.Header.Set("Authorization", "Bearer "+tokEnt.AccessToken)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("fleet summary: status=%d body=%s", rec.Code, rec.Body.String())
	}
	var body driversafety.FleetSummary
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.DriversScored != 1 {
		t.Fatalf("driversScored=%d want 1", body.DriversScored)
	}
	if body.Explanation.Formula != driversafety.FormulaID {
		t.Fatalf("formula=%q", body.Explanation.Formula)
	}
	if body.Coaching.AcknowledgeSLAHours != driversafety.AcknowledgeSLAHours {
		t.Fatalf("ack sla hours=%d", body.Coaching.AcknowledgeSLAHours)
	}
}
