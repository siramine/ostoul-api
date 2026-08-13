package v1_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/billing"
	"github.com/ostoul/ostoul-api/internal/reliability"
	v1 "github.com/ostoul/ostoul-api/internal/transport/http/v1"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/paging"
)

type planBilling struct {
	planByTenant map[string]string
}

func (b planBilling) GetSubscription(_ context.Context, tenantID string) (billing.Subscription, error) {
	plan := billing.NormalizePlan(b.planByTenant[tenantID])
	if plan == "" {
		plan = "starter"
	}
	return billing.Subscription{
		TenantID:     tenantID,
		Plan:         plan,
		Status:       "active",
		Entitlements: billing.PlanEntitlements(plan),
	}, nil
}

func (b planBilling) Require(ctx context.Context, tenantID, entitlement string) error {
	sub, err := b.GetSubscription(ctx, tenantID)
	if err != nil {
		return err
	}
	if !billing.HasEntitlement(sub.Plan, entitlement) {
		return billing.PlanRequired(sub.Plan, entitlement)
	}
	return nil
}

func (b planBilling) CreateCheckoutSession(context.Context, string, string, string, string) (billing.CheckoutSession, error) {
	return billing.CheckoutSession{}, apperr.Unavailable("not configured")
}
func (b planBilling) CreatePortalSession(context.Context, string, string) (billing.PortalSession, error) {
	return billing.PortalSession{}, apperr.Unavailable("not configured")
}
func (b planBilling) HandleStripeWebhook(context.Context, []byte, string) error { return nil }
func (b planBilling) EnsureQuota(context.Context, string, string) error         { return nil }
func (b planBilling) SetPlan(context.Context, string, billing.PlanUpdate) (billing.Subscription, error) {
	return billing.Subscription{}, apperr.Unavailable("not configured")
}
func (b planBilling) ProviderConfigured() bool { return false }

type isolatingReliability struct {
	byTenant map[string]reliability.Summary
	vehicles map[string][]reliability.VehicleHealth
	events   map[string]map[string][]reliability.DiagnosticEvent // tenant -> vehicle -> events
}

func (s *isolatingReliability) Summary(_ context.Context, tenantID string) (reliability.Summary, error) {
	return s.byTenant[tenantID], nil
}

func (s *isolatingReliability) ListVehicles(_ context.Context, tenantID string, f reliability.ListFilter) (paging.Result[reliability.VehicleHealth], error) {
	items := s.vehicles[tenantID]
	if items == nil {
		items = []reliability.VehicleHealth{}
	}
	filtered := items
	if f.VehicleID != "" {
		filtered = nil
		for _, v := range items {
			if v.VehicleID == f.VehicleID {
				filtered = append(filtered, v)
			}
		}
	}
	if f.Presence != "" {
		next := filtered[:0]
		for _, v := range filtered {
			if v.Presence == f.Presence {
				next = append(next, v)
			}
		}
		filtered = next
	}
	return paging.NewResult(filtered, len(filtered), f.Params), nil
}

func (s *isolatingReliability) VehicleTimeline(_ context.Context, tenantID, vehicleID string, f reliability.TimelineFilter) (reliability.VehicleTimeline, error) {
	items := s.vehicles[tenantID]
	var vehicle reliability.VehicleHealth
	found := false
	for _, v := range items {
		if v.VehicleID == vehicleID {
			vehicle = v
			found = true
			break
		}
	}
	if !found {
		return reliability.VehicleTimeline{}, apperr.NotFound("vehicle")
	}
	events := s.events[tenantID][vehicleID]
	if events == nil {
		events = []reliability.DiagnosticEvent{}
	}
	limit := f.Limit
	if limit <= 0 {
		limit = 50
	}
	if len(events) > limit {
		events = events[:limit]
	}
	return reliability.VehicleTimeline{Vehicle: vehicle, Events: events}, nil
}

func TestReliabilityEntitlementAndIsolation(t *testing.T) {
	jwt := auth.NewJWTManager("reliability-test-secret", time.Hour)
	tokA, err := jwt.Sign(auth.Principal{
		UserID: "user_a", TenantID: "org_a", Email: "a@example.com", Roles: []string{"Admin"},
	})
	if err != nil {
		t.Fatal(err)
	}
	tokStarter, err := jwt.Sign(auth.Principal{
		UserID: "user_s", TenantID: "org_starter", Email: "s@example.com", Roles: []string{"Admin"},
	})
	if err != nil {
		t.Fatal(err)
	}

	membership := memMembership{roles: map[string]map[string]string{
		"user_a": {"org_a": "Admin", "org_b": "Viewer"},
		"user_s": {"org_starter": "Admin"},
	}}
	at := time.Date(2026, 8, 4, 10, 0, 0, 0, time.UTC)
	rel := &isolatingReliability{
		byTenant: map[string]reliability.Summary{
			"org_a": {TotalVehicles: 2, Online: 1, Stale: 1, Offline: 0, StaleOrOffline: 1},
			"org_b": {TotalVehicles: 9, Online: 9, Stale: 0, Offline: 0, StaleOrOffline: 0},
		},
		vehicles: map[string][]reliability.VehicleHealth{
			"org_a": {
				{VehicleID: "veh_a1", Plate: "A-1", Presence: "stale"},
				{VehicleID: "veh_a2", Plate: "A-2", Presence: "online"},
			},
			"org_b": {
				{VehicleID: "veh_b1", Plate: "B-1", Presence: "online"},
			},
		},
		events: map[string]map[string][]reliability.DiagnosticEvent{
			"org_a": {
				"veh_a1": {
					{ID: "dde_a1", At: at, Kind: "presence_stale", Summary: "Vehicle became stale (no recent telemetry)"},
				},
			},
			"org_b": {
				"veh_b1": {
					{ID: "dde_b1", At: at, Kind: "presence_online", Summary: "Device reported online"},
				},
			},
		},
	}
	h := v1.NewHandler(v1.Dependencies{
		Auth:        jwt,
		Membership:  membership,
		Billing:     planBilling{planByTenant: map[string]string{"org_a": "professional", "org_b": "enterprise", "org_starter": "starter"}},
		Reliability: rel,
	})

	t.Run("starter forbidden", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/reliability/summary", nil)
		req.Header.Set("Authorization", "Bearer "+tokStarter.AccessToken)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d body %s", rec.Code, rec.Body.String())
		}
		var env struct {
			Error struct {
				Meta map[string]string `json:"meta"`
			} `json:"error"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &env)
		if env.Error.Meta["reason"] != "plan_required" {
			t.Fatalf("meta %+v", env.Error.Meta)
		}
	})

	t.Run("professional summary ok", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/reliability/summary", nil)
		req.Header.Set("Authorization", "Bearer "+tokA.AccessToken)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
		}
		var body reliability.Summary
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if body.TotalVehicles != 2 || body.Stale != 1 {
			t.Fatalf("summary %+v", body)
		}
	})

	t.Run("tenant override isolation", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/reliability/vehicles?presence=online", nil)
		req.Header.Set("Authorization", "Bearer "+tokA.AccessToken)
		req.Header.Set("X-Org-Id", "org_b")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
		}
		var body paging.Result[reliability.VehicleHealth]
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if len(body.Items) != 1 || body.Items[0].VehicleID != "veh_b1" {
			t.Fatalf("items %+v", body.Items)
		}
		for _, item := range body.Items {
			if item.VehicleID == "veh_a1" || item.VehicleID == "veh_a2" {
				t.Fatalf("cross-tenant leak %+v", item)
			}
		}
	})

	t.Run("invalid presence", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/reliability/vehicles?presence=broken", nil)
		req.Header.Set("Authorization", "Bearer "+tokA.AccessToken)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("expected 422, got %d", rec.Code)
		}
	})

	t.Run("timeline ok", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/reliability/vehicles/veh_a1/timeline", nil)
		req.Header.Set("Authorization", "Bearer "+tokA.AccessToken)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
		}
		var body reliability.VehicleTimeline
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if body.Vehicle.VehicleID != "veh_a1" || len(body.Events) != 1 || body.Events[0].Kind != "presence_stale" {
			t.Fatalf("timeline %+v", body)
		}
	})

	t.Run("timeline tenant isolation", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/reliability/vehicles/veh_b1/timeline", nil)
		req.Header.Set("Authorization", "Bearer "+tokA.AccessToken)
		req.Header.Set("X-Org-Id", "org_b")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
		}
		var body reliability.VehicleTimeline
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if body.Vehicle.VehicleID != "veh_b1" {
			t.Fatalf("vehicle %+v", body.Vehicle)
		}
		for _, e := range body.Events {
			if e.ID == "dde_a1" {
				t.Fatalf("cross-tenant event leak %+v", e)
			}
		}
	})

	t.Run("timeline not found other tenant vehicle", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/reliability/vehicles/veh_b1/timeline", nil)
		req.Header.Set("Authorization", "Bearer "+tokA.AccessToken)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("expected 404, got %d body %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("timeline starter forbidden", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/reliability/vehicles/veh_a1/timeline", nil)
		req.Header.Set("Authorization", "Bearer "+tokStarter.AccessToken)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d", rec.Code)
		}
	})

	t.Run("vehicle detail ok", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/reliability/vehicles/veh_a1", nil)
		req.Header.Set("Authorization", "Bearer "+tokA.AccessToken)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
		}
		var body reliability.VehicleHealth
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if body.VehicleID != "veh_a1" || body.Presence != "stale" {
			t.Fatalf("detail %+v", body)
		}
	})
}
