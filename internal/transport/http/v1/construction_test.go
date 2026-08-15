package v1

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/billing"
	"github.com/ostoul/ostoul-api/internal/construction"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

type constructionStub struct {
	hours []construction.HourEntry
	util  []construction.UtilizationRow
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
