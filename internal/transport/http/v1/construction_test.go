package v1

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/billing"
	"github.com/ostoul/ostoul-api/internal/construction"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

type constructionStub struct {
	hours     []construction.HourEntry
	util      []construction.UtilizationRow
	worksites []construction.Worksite
	events    []construction.MovementEvent
}

func (s *constructionStub) GetAsset(context.Context, string, string) (construction.Asset, error) {
	return construction.Asset{}, apperr.NotFound("construction asset")
}
func (s *constructionStub) EnsureAsset(_ context.Context, tenantID, vehicleID string) (construction.Asset, error) {
	return construction.Asset{TenantID: tenantID, VehicleID: vehicleID, HourMeterSource: construction.SourceAuto}, nil
}
func (s *constructionStub) PatchAsset(_ context.Context, tenantID, vehicleID string, in construction.PatchAssetInput) (construction.Asset, error) {
	a := construction.Asset{TenantID: tenantID, VehicleID: vehicleID, HourMeterSource: construction.SourceAuto}
	if in.HourMeterSource != nil {
		a.HourMeterSource = *in.HourMeterSource
	}
	return a, nil
}
func (s *constructionStub) ListAssets(context.Context, string) ([]construction.Asset, error) {
	return nil, nil
}
func (s *constructionStub) ListHours(context.Context, string, construction.ListHoursOpts) ([]construction.HourEntry, error) {
	if s.hours == nil {
		return []construction.HourEntry{}, nil
	}
	return s.hours, nil
}
func (s *constructionStub) Utilization(context.Context, string, construction.UtilizationOpts) ([]construction.UtilizationRow, error) {
	if s.util == nil {
		return []construction.UtilizationRow{}, nil
	}
	return s.util, nil
}
func (s *constructionStub) AdvanceHours(context.Context, string, string, time.Time, *float64, bool) (construction.AdvanceResult, error) {
	return construction.AdvanceResult{}, nil
}
func (s *constructionStub) TenantHasConstruction(context.Context, string) (bool, error) {
	return true, nil
}
func (s *constructionStub) ListWorksites(context.Context, string) ([]construction.Worksite, error) {
	if s.worksites == nil {
		return []construction.Worksite{}, nil
	}
	return s.worksites, nil
}
func (s *constructionStub) GetWorksite(_ context.Context, _, id string) (construction.Worksite, error) {
	for _, w := range s.worksites {
		if w.ID == id {
			return w, nil
		}
	}
	return construction.Worksite{}, apperr.NotFound("construction worksite")
}
func (s *constructionStub) CreateWorksite(_ context.Context, tenantID string, in construction.CreateWorksiteInput) (construction.Worksite, error) {
	w := construction.Worksite{
		ID: "cws_1", TenantID: tenantID, GeofenceID: in.GeofenceID, Name: in.Name,
		ScheduleStart: "07:00", ScheduleEnd: "18:00", Timezone: "UTC", Active: true,
	}
	s.worksites = append(s.worksites, w)
	return w, nil
}
func (s *constructionStub) PatchWorksite(_ context.Context, _, id string, in construction.PatchWorksiteInput) (construction.Worksite, error) {
	w, err := s.GetWorksite(context.Background(), "", id)
	if err != nil {
		return construction.Worksite{}, err
	}
	if in.Name != nil {
		w.Name = *in.Name
	}
	return w, nil
}
func (s *constructionStub) CreateAssignment(_ context.Context, tenantID string, in construction.CreateAssignmentInput) (construction.Assignment, error) {
	return construction.Assignment{
		ID: "cas_1", TenantID: tenantID, WorksiteID: in.WorksiteID, VehicleID: in.VehicleID, StartsAt: time.Now().UTC(),
	}, nil
}
func (s *constructionStub) ListAssignments(context.Context, string, construction.ListAssignmentsOpts) ([]construction.Assignment, error) {
	return []construction.Assignment{}, nil
}
func (s *constructionStub) FindActiveAssignment(context.Context, string, string, time.Time) (construction.ActiveAssignment, bool, error) {
	return construction.ActiveAssignment{}, false, nil
}
func (s *constructionStub) ListMovementEvents(context.Context, string, construction.ListMovementOpts) ([]construction.MovementEvent, error) {
	if s.events == nil {
		return []construction.MovementEvent{}, nil
	}
	return s.events, nil
}
func (s *constructionStub) AckMovementEvent(_ context.Context, _, id, userID string) (construction.MovementEvent, error) {
	for i := range s.events {
		if s.events[i].ID == id {
			now := time.Now().UTC()
			s.events[i].Status = construction.MovementStatusAcked
			s.events[i].AckedAt = &now
			s.events[i].AckedBy = userID
			return s.events[i], nil
		}
	}
	return construction.MovementEvent{}, apperr.NotFound("construction movement event")
}
func (s *constructionStub) RecordMovementEvent(context.Context, string, construction.RecordMovementInput) (construction.MovementEvent, bool, error) {
	return construction.MovementEvent{}, false, nil
}
func (s *constructionStub) AttachMovementAlert(context.Context, string, string, string) error {
	return nil
}

type constructionBilling struct {
	plan string
}

func (b constructionBilling) GetSubscription(_ context.Context, tenantID string) (billing.Subscription, error) {
	return billing.Subscription{
		TenantID: tenantID, Plan: b.plan, Status: "active",
		Entitlements: billing.PlanEntitlements(b.plan),
	}, nil
}
func (b constructionBilling) Require(_ context.Context, _, entitlement string) error {
	if !billing.HasEntitlement(b.plan, entitlement) {
		return billing.PlanRequired(b.plan, entitlement)
	}
	return nil
}
func (b constructionBilling) CreateCheckoutSession(context.Context, string, string, string, string) (billing.CheckoutSession, error) {
	return billing.CheckoutSession{}, apperr.Unavailable("n/a")
}
func (b constructionBilling) CreatePortalSession(context.Context, string, string) (billing.PortalSession, error) {
	return billing.PortalSession{}, apperr.Unavailable("n/a")
}
func (b constructionBilling) HandleStripeWebhook(context.Context, []byte, string) error { return nil }
func (b constructionBilling) EnsureQuota(context.Context, string, string) error         { return nil }
func (b constructionBilling) SetPlan(context.Context, string, billing.PlanUpdate) (billing.Subscription, error) {
	return billing.Subscription{}, apperr.Unavailable("n/a")
}
func (b constructionBilling) SetSubscriptionStatus(context.Context, string, string) (billing.Subscription, error) {
	return billing.Subscription{}, apperr.Unavailable("n/a")
}
func (b constructionBilling) ProviderConfigured() bool { return false }

func authedConstructionReq(method, path, plan string) *http.Request {
	req := httptest.NewRequest(method, path, nil)
	ctx := auth.WithPrincipal(req.Context(), auth.Principal{
		UserID: "u1", TenantID: "t1", Roles: []string{"Admin"},
	})
	return req.WithContext(ctx)
}

func TestListConstructionHours_Starter403(t *testing.T) {
	h := NewHandler(Dependencies{
		Env:          "test",
		Billing:      constructionBilling{plan: "starter"},
		Construction: &constructionStub{},
	})
	rec := httptest.NewRecorder()
	h.listConstructionHours(rec, authedConstructionReq(http.MethodGet, "/api/v1/construction/hours", "starter"))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
}

func TestListConstructionHours_EmptyOK(t *testing.T) {
	h := NewHandler(Dependencies{
		Env:          "test",
		Billing:      constructionBilling{plan: "professional"},
		Construction: &constructionStub{hours: []construction.HourEntry{}},
	})
	rec := httptest.NewRecorder()
	h.listConstructionHours(rec, authedConstructionReq(http.MethodGet, "/api/v1/construction/hours", "pro"))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var out struct {
		Items []construction.HourEntry `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Items) != 0 {
		t.Fatalf("want empty, got %+v", out.Items)
	}
}

func TestConstructionUtilization_Pro(t *testing.T) {
	h := NewHandler(Dependencies{
		Env:     "test",
		Billing: constructionBilling{plan: "professional"},
		Construction: &constructionStub{util: []construction.UtilizationRow{{
			VehicleID: "v1", DeltaHours: 3.5, WorkingHours: 3.5, Source: "can", DayCount: 2,
		}}},
	})
	rec := httptest.NewRecorder()
	h.constructionUtilization(rec, authedConstructionReq(http.MethodGet, "/api/v1/construction/reports/utilization", "pro"))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	var out struct {
		Items []construction.UtilizationRow `json:"items"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if len(out.Items) != 1 || out.Items[0].DeltaHours != 3.5 {
		t.Fatalf("got %+v", out.Items)
	}
}

func TestListConstructionWorksites_Starter403(t *testing.T) {
	h := NewHandler(Dependencies{
		Env:          "test",
		Billing:      constructionBilling{plan: "starter"},
		Construction: &constructionStub{},
	})
	rec := httptest.NewRecorder()
	h.listConstructionWorksites(rec, authedConstructionReq(http.MethodGet, "/api/v1/construction/worksites", "starter"))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status %d", rec.Code)
	}
}

func TestListConstructionWorksites_Pro(t *testing.T) {
	h := NewHandler(Dependencies{
		Env:     "test",
		Billing: constructionBilling{plan: "professional"},
		Construction: &constructionStub{worksites: []construction.Worksite{{
			ID: "cws_1", Name: "Site A", GeofenceID: "geo_1", Active: true,
		}}},
	})
	rec := httptest.NewRecorder()
	h.listConstructionWorksites(rec, authedConstructionReq(http.MethodGet, "/api/v1/construction/worksites", "pro"))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var out struct {
		Items []construction.Worksite `json:"items"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if len(out.Items) != 1 || out.Items[0].Name != "Site A" {
		t.Fatalf("got %+v", out.Items)
	}
}

func TestCreateConstructionAssignment_Pro(t *testing.T) {
	h := NewHandler(Dependencies{
		Env:          "test",
		Billing:      constructionBilling{plan: "professional"},
		Construction: &constructionStub{},
	})
	body := `{"worksiteId":"cws_1","vehicleId":"v1"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/construction/assignments", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	ctx := auth.WithPrincipal(req.Context(), auth.Principal{
		UserID: "u1", TenantID: "t1", Roles: []string{"Admin"},
	})
	req = req.WithContext(ctx)
	rec := httptest.NewRecorder()
	h.createConstructionAssignment(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
}

func TestListConstructionMovementEvents_Pro(t *testing.T) {
	h := NewHandler(Dependencies{
		Env:     "test",
		Billing: constructionBilling{plan: "professional"},
		Construction: &constructionStub{events: []construction.MovementEvent{{
			ID: "cme_1", Kind: construction.KindAfterHoursMovement, Status: construction.MovementStatusOpen,
		}}},
	})
	rec := httptest.NewRecorder()
	h.listConstructionMovementEvents(rec, authedConstructionReq(http.MethodGet, "/api/v1/construction/movement-events", "pro"))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	var out struct {
		Items []construction.MovementEvent `json:"items"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if len(out.Items) != 1 {
		t.Fatalf("got %+v", out.Items)
	}
}
