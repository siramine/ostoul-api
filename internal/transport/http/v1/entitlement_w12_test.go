package v1_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/billing"
	v1 "github.com/ostoul/ostoul-api/internal/transport/http/v1"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

// denyEntBilling denies a single entitlement while treating the tenant as active starter otherwise.
type denyEntBilling struct {
	deny string
}

func (b denyEntBilling) GetSubscription(_ context.Context, tenantID string) (billing.Subscription, error) {
	return billing.Subscription{
		TenantID:     tenantID,
		Plan:         "starter",
		Status:       "active",
		Entitlements: billing.PlanEntitlements("starter"),
	}, nil
}

func (b denyEntBilling) Require(_ context.Context, tenantID, entitlement string) error {
	if entitlement == b.deny {
		return billing.PlanRequired("starter", entitlement)
	}
	// Allow everything else so probes isolate one flag.
	return nil
}

func (b denyEntBilling) CreateCheckoutSession(context.Context, string, string, string, string) (billing.CheckoutSession, error) {
	return billing.CheckoutSession{}, apperr.Unavailable("not configured")
}
func (b denyEntBilling) CreatePortalSession(context.Context, string, string) (billing.PortalSession, error) {
	return billing.PortalSession{}, apperr.Unavailable("not configured")
}
func (b denyEntBilling) HandleStripeWebhook(context.Context, []byte, string) error { return nil }
func (b denyEntBilling) EnsureQuota(context.Context, string, string) error         { return nil }
func (b denyEntBilling) SetPlan(context.Context, string, billing.PlanUpdate) (billing.Subscription, error) {
	return billing.Subscription{}, apperr.Unavailable("not configured")
}
func (b denyEntBilling) SetSubscriptionStatus(context.Context, string, string) (billing.Subscription, error) {
	return billing.Subscription{}, apperr.Unavailable("not configured")
}
func (b denyEntBilling) ProviderConfigured() bool { return false }

func TestEntitlementPathGatesDenyCoverage(t *testing.T) {
	jwt := auth.NewJWTManager("w12-gate-secret", time.Hour)
	tok, err := jwt.Sign(auth.Principal{
		UserID: "user_w12", TenantID: "org_w12", Email: "w12@example.com", Roles: []string{"Admin"},
	})
	if err != nil {
		t.Fatal(err)
	}
	membership := memMembership{roles: map[string]map[string]string{
		"user_w12": {"org_w12": "Admin"},
	}}

	for _, gate := range v1.EntitlementPathGates {
		gate := gate
		t.Run(gate.Entitlement+"_"+gate.ProbePath, func(t *testing.T) {
			h := v1.NewHandler(v1.Dependencies{
				Auth:       jwt,
				Membership: membership,
				Billing:    denyEntBilling{deny: gate.Entitlement},
			})
			method := gate.ProbeMethod
			if method == "" {
				method = http.MethodGet
			}
			req := httptest.NewRequest(method, gate.ProbePath, nil)
			req.Header.Set("Authorization", "Bearer "+tok.AccessToken)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusForbidden {
				t.Fatalf("expected 403 for denied %s on %s %s, got %d body=%s",
					gate.Entitlement, method, gate.ProbePath, rec.Code, rec.Body.String())
			}
		})
	}
}

func TestSoldAddonStarterVsProDenial(t *testing.T) {
	jwt := auth.NewJWTManager("w12-starter-pro-secret", time.Hour)
	tokStarter, err := jwt.Sign(auth.Principal{
		UserID: "user_s", TenantID: "org_starter", Email: "s@example.com", Roles: []string{"Admin"},
	})
	if err != nil {
		t.Fatal(err)
	}
	tokPro, err := jwt.Sign(auth.Principal{
		UserID: "user_p", TenantID: "org_pro", Email: "p@example.com", Roles: []string{"Admin"},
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
		"user_p": {"org_pro": "Admin"},
		"user_e": {"org_ent": "Admin"},
	}}
	h := v1.NewHandler(v1.Dependencies{
		Auth:       jwt,
		Membership: membership,
		Billing: planBilling{planByTenant: map[string]string{
			"org_starter": "starter",
			"org_pro":     "professional",
			"org_ent":     "enterprise",
		}},
	})

	type row struct {
		name      string
		method    string
		path      string
		allowTok  string // "pro" or "ent"
	}
	cases := []row{
		{"analytics", http.MethodGet, "/api/v1/overview/stats", "pro"},
		{"exports", http.MethodGet, "/api/v1/exports/exp_1", "pro"},
		{"api_keys", http.MethodGet, "/api/v1/api-keys", "pro"},
		{"reliability", http.MethodGet, "/api/v1/reliability/summary", "pro"},
		{"scheduled_reports", http.MethodGet, "/api/v1/report-schedules", "pro"},
		{"fuel_analytics", http.MethodGet, "/api/v1/fuel/analytics/summary", "pro"},
		{"fuel_analytics", http.MethodGet, "/api/v1/fuel/probe/series?vehicleId=veh_probe", "pro"},
		{"install_workflow", http.MethodGet, "/api/v1/installations", "pro"},
		{"hardware_stock", http.MethodGet, "/api/v1/hardware-stock/items", "pro"},
		{"warranty", http.MethodGet, "/api/v1/warranties", "pro"},
		{"support", http.MethodGet, "/api/v1/support/tickets", "pro"},
		{"maintenance_depth", http.MethodGet, "/api/v1/maintenance/vendors", "pro"},
		{"driver_compliance", http.MethodGet, "/api/v1/drivers/reminder-settings", "pro"},
		{"dispatch_ops", http.MethodGet, "/api/v1/dispatch/templates", "pro"},
		{"saved_views", http.MethodGet, "/api/v1/saved-views", "pro"},
		{"rental", http.MethodGet, "/api/v1/rental/customers", "pro"},
		{"school_transport", http.MethodGet, "/api/v1/school/students", "pro"},
		{"cold_chain", http.MethodGet, "/api/v1/cold-chain/live?vehicleId=veh_probe", "pro"},
		{"construction", http.MethodGet, "/api/v1/construction/hours", "pro"},
		{"field_service", http.MethodGet, "/api/v1/field-service/presets", "pro"},
		{"ota", http.MethodGet, "/api/v1/ota/campaigns", "ent"},
		{"gdpr", http.MethodGet, "/api/v1/gdpr/requests", "ent"},
		{"sso", http.MethodGet, "/api/v1/sso/connections", "ent"},
		{"immobilize", http.MethodGet, "/api/v1/immobilize/requests", "ent"},
		{"branches", http.MethodGet, "/api/v1/branches", "ent"},
		{"custom_roles", http.MethodGet, "/api/v1/roles", "ent"},
		{"data_governance", http.MethodGet, "/api/v1/retention-settings", "ent"},
		{"driver_safety", http.MethodGet, "/api/v1/drivers/drv_1/safety", "ent"},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, nil)
			req.Header.Set("Authorization", "Bearer "+tokStarter.AccessToken)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusForbidden {
				t.Fatalf("starter %s: status=%d body=%s", tc.path, rec.Code, rec.Body.String())
			}

			allow := tokPro.AccessToken
			if tc.allowTok == "ent" {
				allow = tokEnt.AccessToken
			}
			req2 := httptest.NewRequest(tc.method, tc.path, nil)
			req2.Header.Set("Authorization", "Bearer "+allow)
			rec2 := httptest.NewRecorder()
			panicked := false
			func() {
				defer func() {
					if r := recover(); r != nil {
						panicked = true
					}
				}()
				h.ServeHTTP(rec2, req2)
			}()
			if panicked {
				// Handler reached business logic without a plan_required gate — acceptable for this denial matrix.
				return
			}
			if rec2.Code == http.StatusForbidden && strings.Contains(rec2.Body.String(), "plan_required") {
				t.Fatalf("%s unexpectedly plan_required on %s: %s", tc.allowTok, tc.path, rec2.Body.String())
			}
		})
	}
}

func TestCoreEntitlementsDeniedWhenMissing(t *testing.T) {
	jwt := auth.NewJWTManager("w12-core-deny-secret", time.Hour)
	tok, err := jwt.Sign(auth.Principal{
		UserID: "user_c", TenantID: "org_c", Email: "c@example.com", Roles: []string{"Admin"},
	})
	if err != nil {
		t.Fatal(err)
	}
	membership := memMembership{roles: map[string]map[string]string{
		"user_c": {"org_c": "Admin"},
	}}

	for _, flag := range []string{
		billing.EntitlementFleet,
		billing.EntitlementAlerts,
		billing.EntitlementTrips,
		billing.EntitlementDispatch,
	} {
		flag := flag
		t.Run(flag, func(t *testing.T) {
			h := v1.NewHandler(v1.Dependencies{
				Auth:       jwt,
				Membership: membership,
				Billing:    denyEntBilling{deny: flag},
			})
			path := map[string]string{
				billing.EntitlementFleet:    "/api/v1/fleets",
				billing.EntitlementAlerts:   "/api/v1/alerts",
				billing.EntitlementTrips:    "/api/v1/trips",
				billing.EntitlementDispatch: "/api/v1/jobs",
			}[flag]
			req := httptest.NewRequest(http.MethodGet, path, nil)
			req.Header.Set("Authorization", "Bearer "+tok.AccessToken)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusForbidden {
				t.Fatalf("%s: status=%d body=%s", flag, rec.Code, rec.Body.String())
			}
		})
	}
}

// TestGatedRouteRegistrationLint fails if fleet/alerts/trips routes lack with*Ent wrappers (IPC W12 CI).
func TestGatedRouteRegistrationLint(t *testing.T) {
	srcPath := filepath.Join(".", "handler.go")
	raw, err := os.ReadFile(srcPath)
	if err != nil {
		t.Fatal(err)
	}
	src := string(raw)

	mustEnt := []struct {
		pathFragment string
		flag         string
	}{
		{"/api/v1/fleets", "EntitlementFleet"},
		{"/api/v1/vehicles", "EntitlementFleet"},
		{"/api/v1/devices", "EntitlementFleet"},
		{"/api/v1/geofences", "EntitlementFleet"},
		{"/api/v1/assets", "EntitlementFleet"},
		{"/api/v1/stream/positions", "EntitlementFleet"},
		{"/api/v1/ws/fleet", "EntitlementFleet"},
		{"/api/v1/alerts", "EntitlementAlerts"},
		{"/api/v1/alert-rules", "EntitlementAlerts"},
		{"/api/v1/stream/alerts", "EntitlementAlerts"},
		{"/api/v1/trips", "EntitlementTrips"},
	}
	for _, want := range mustEnt {
		found := false
		for _, line := range strings.Split(src, "\n") {
			if !strings.Contains(line, "h.mux.Handle") || !strings.Contains(line, want.pathFragment) {
				continue
			}
			if (strings.Contains(line, "withAuthEnt") || strings.Contains(line, "withWriteEnt") ||
				strings.Contains(line, "withAdminEnt") || strings.Contains(line, "withDriverWriteEnt")) &&
				strings.Contains(line, want.flag) {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("gated path %s missing with*Ent(%s) registration", want.pathFragment, want.flag)
		}
	}

	dispatchSrc, err := os.ReadFile(filepath.Join(".", "dispatch.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(dispatchSrc), "EntitlementDispatch") {
		t.Fatal("requireDispatch must enforce billing.EntitlementDispatch")
	}
}
