package v1_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/billing"
	v1 "github.com/ostoul/ostoul-api/internal/transport/http/v1"
)

func TestPremiumEntitlementsGateOTAAndExports(t *testing.T) {
	jwt := auth.NewJWTManager("entitlement-gate-secret", time.Hour)
	tokStarter, err := jwt.Sign(auth.Principal{
		UserID: "user_s", TenantID: "org_starter", Email: "s@example.com", Roles: []string{"Admin"},
	})
	if err != nil {
		t.Fatal(err)
	}
	tokEnt, err := jwt.Sign(auth.Principal{
		UserID: "user_e", TenantID: "org_ent", Email: "e@example.com", Roles: []string{"Admin"},
	})
	if err != nil {
		t.Fatal(err)
	}
	membership := memMembership{roles: map[string]map[string]string{
		"user_s": {"org_starter": "Admin"},
		"user_e": {"org_ent": "Admin"},
	}}
	h := v1.NewHandler(v1.Dependencies{
		Auth:       jwt,
		Membership: membership,
		Billing: planBilling{planByTenant: map[string]string{
			"org_starter": "starter",
			"org_ent":     "enterprise",
		}},
	})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/ota/campaigns", nil)
	req.Header.Set("Authorization", "Bearer "+tokStarter.AccessToken)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("starter ota list: status=%d body=%s", rec.Code, rec.Body.String())
	}

	req2 := httptest.NewRequest(http.MethodGet, "/api/v1/ota/campaigns", nil)
	req2.Header.Set("Authorization", "Bearer "+tokEnt.AccessToken)
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("enterprise ota list: status=%d body=%s", rec2.Code, rec2.Body.String())
	}

	req3 := httptest.NewRequest(http.MethodGet, "/api/v1/exports/exp_1", nil)
	req3.Header.Set("Authorization", "Bearer "+tokStarter.AccessToken)
	rec3 := httptest.NewRecorder()
	h.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusForbidden {
		t.Fatalf("starter export get: status=%d body=%s", rec3.Code, rec3.Body.String())
	}

	req4 := httptest.NewRequest(http.MethodGet, "/api/v1/overview/stats", nil)
	req4.Header.Set("Authorization", "Bearer "+tokStarter.AccessToken)
	rec4 := httptest.NewRecorder()
	h.ServeHTTP(rec4, req4)
	if rec4.Code != http.StatusForbidden {
		t.Fatalf("starter overview stats: status=%d body=%s", rec4.Code, rec4.Body.String())
	}

	req5 := httptest.NewRequest(http.MethodGet, "/api/v1/overview/stats", nil)
	req5.Header.Set("Authorization", "Bearer "+tokEnt.AccessToken)
	rec5 := httptest.NewRecorder()
	h.ServeHTTP(rec5, req5)
	if rec5.Code != http.StatusOK {
		t.Fatalf("enterprise overview stats: status=%d body=%s", rec5.Code, rec5.Body.String())
	}
}

type stripePlanBilling struct {
	planBilling
	configured bool
	setCalls   int
}

func (b *stripePlanBilling) ProviderConfigured() bool { return b.configured }

func (b *stripePlanBilling) SetPlan(_ context.Context, tenantID string, in billing.PlanUpdate) (billing.Subscription, error) {
	b.setCalls++
	b.planByTenant[tenantID] = billing.NormalizePlan(in.Plan)
	return b.GetSubscription(context.Background(), tenantID)
}

func TestBillingPlanPatchBreakGlassWhenStripeConfigured(t *testing.T) {
	jwt := auth.NewJWTManager("billing-plan-secret", time.Hour)
	tok, err := jwt.Sign(auth.Principal{
		UserID: "user_a", TenantID: "org_a", Email: "a@example.com", Roles: []string{"Admin"},
	})
	if err != nil {
		t.Fatal(err)
	}
	membership := memMembership{roles: map[string]map[string]string{
		"user_a": {"org_a": "Admin"},
	}}
	bill := &stripePlanBilling{
		planBilling: planBilling{planByTenant: map[string]string{"org_a": "starter"}},
		configured:  true,
	}

	h := v1.NewHandler(v1.Dependencies{
		Auth:       jwt,
		Membership: membership,
		Billing:    bill,
	})
	req := httptest.NewRequest(http.MethodPatch, "/api/v1/billing/plan", strings.NewReader(`{"plan":"professional"}`))
	req.Header.Set("Authorization", "Bearer "+tok.AccessToken)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 without break-glass, got %d %s", rec.Code, rec.Body.String())
	}
	if bill.setCalls != 0 {
		t.Fatalf("SetPlan should not run, calls=%d", bill.setCalls)
	}

	h2 := v1.NewHandler(v1.Dependencies{
		Auth:                  jwt,
		Membership:            membership,
		Billing:               bill,
		AllowBillingPlanPatch: true,
	})
	req2 := httptest.NewRequest(http.MethodPatch, "/api/v1/billing/plan", strings.NewReader(`{"plan":"professional"}`))
	req2.Header.Set("Authorization", "Bearer "+tok.AccessToken)
	req2.Header.Set("Content-Type", "application/json")
	req2.Header.Set("X-Ostoul-Break-Glass", "billing-plan")
	rec2 := httptest.NewRecorder()
	h2.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("break-glass expected 200, got %d %s", rec2.Code, rec2.Body.String())
	}
	if bill.setCalls != 1 {
		t.Fatalf("SetPlan calls=%d", bill.setCalls)
	}
}

func TestDriverDeniedBroadWrite(t *testing.T) {
	jwt := auth.NewJWTManager("driver-rbac-secret", time.Hour)
	tok, err := jwt.Sign(auth.Principal{
		UserID: "user_d", TenantID: "org_a", Email: "d@example.com", Roles: []string{auth.RoleDriver},
	})
	if err != nil {
		t.Fatal(err)
	}
	membership := memMembership{roles: map[string]map[string]string{
		"user_d": {"org_a": auth.RoleDriver},
	}}
	h := v1.NewHandler(v1.Dependencies{
		Auth:       jwt,
		Membership: membership,
		Billing:    planBilling{planByTenant: map[string]string{"org_a": "enterprise"}},
	})

	req := httptest.NewRequest(http.MethodPost, "/api/v1/fleets", strings.NewReader(`{"name":"x"}`))
	req.Header.Set("Authorization", "Bearer "+tok.AccessToken)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("driver create fleet: status=%d body=%s", rec.Code, rec.Body.String())
	}
}
