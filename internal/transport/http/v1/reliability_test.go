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
	"github.com/ostoul/ostoul-api/internal/billing"
	"github.com/ostoul/ostoul-api/internal/installations"
	"github.com/ostoul/ostoul-api/internal/reliability"
	"github.com/ostoul/ostoul-api/internal/support"
	"github.com/ostoul/ostoul-api/internal/warranty"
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
func (b planBilling) SetSubscriptionStatus(context.Context, string, string) (billing.Subscription, error) {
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

type isolatingInstallOps struct {
	byTenant map[string][]installations.Session
}

func (s *isolatingInstallOps) Create(context.Context, string, string, installations.CreateInput) (installations.Session, error) {
	return installations.Session{}, apperr.Unavailable("not configured")
}
func (s *isolatingInstallOps) Get(context.Context, string, string) (installations.Session, error) {
	return installations.Session{}, apperr.NotFound("installation")
}
func (s *isolatingInstallOps) List(_ context.Context, tenantID string, f installations.ListFilter) ([]installations.Session, error) {
	items := s.byTenant[tenantID]
	if items == nil {
		return nil, nil
	}
	out := make([]installations.Session, 0, len(items))
	for _, sess := range items {
		if f.VehicleID != "" && sess.VehicleID != f.VehicleID {
			continue
		}
		if f.DeviceID != "" && sess.DeviceID != f.DeviceID {
			continue
		}
		if f.ActiveOnly && sess.Status != installations.StatusDraft && sess.Status != installations.StatusInProgress {
			continue
		}
		out = append(out, sess)
	}
	return out, nil
}
func (s *isolatingInstallOps) Start(context.Context, string, string, string) (installations.Session, error) {
	return installations.Session{}, apperr.Unavailable("not configured")
}
func (s *isolatingInstallOps) UpdateStep(context.Context, string, string, string, string, installations.UpdateStepInput) (installations.Session, error) {
	return installations.Session{}, apperr.Unavailable("not configured")
}
func (s *isolatingInstallOps) AddPhoto(context.Context, string, string, string) (installations.Session, error) {
	return installations.Session{}, apperr.Unavailable("not configured")
}
func (s *isolatingInstallOps) RefreshSignals(context.Context, string, string) (installations.Session, error) {
	return installations.Session{}, apperr.Unavailable("not configured")
}
func (s *isolatingInstallOps) Complete(context.Context, string, string, string, installations.CompleteInput) (installations.Session, error) {
	return installations.Session{}, apperr.Unavailable("not configured")
}
func (s *isolatingInstallOps) ReportKey(context.Context, string, string) (string, error) {
	return "", apperr.Unavailable("not configured")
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

	t.Run("summary includes open vehicle tickets when support entitled", func(t *testing.T) {
		supportSvc := &isolatingSupport{
			byTenant: map[string]map[string]support.Ticket{
				"org_a": {
					"tkt_open": {
						ID: "tkt_open", TenantID: "org_a", Subject: "GPS", Status: support.StatusOpen,
						VehicleID: "veh_a1", CreatedAt: time.Now().UTC(),
					},
					"tkt_no_vehicle": {
						ID: "tkt_no_vehicle", TenantID: "org_a", Subject: "General", Status: support.StatusOpen,
						CreatedAt: time.Now().UTC(),
					},
					"tkt_closed": {
						ID: "tkt_closed", TenantID: "org_a", Subject: "Done", Status: support.StatusClosed,
						VehicleID: "veh_a2", CreatedAt: time.Now().UTC(),
					},
				},
			},
		}
		hSupport := v1.NewHandler(v1.Dependencies{
			Auth:        jwt,
			Membership:  membership,
			Billing:     planBilling{planByTenant: map[string]string{"org_a": "enterprise"}},
			Reliability: rel,
			Support:     supportSvc,
		})
		req := httptest.NewRequest(http.MethodGet, "/api/v1/reliability/summary", nil)
		req.Header.Set("Authorization", "Bearer "+tokA.AccessToken)
		rec := httptest.NewRecorder()
		hSupport.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
		}
		var body reliability.Summary
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if body.OpenSupportTickets != 1 {
			t.Fatalf("openSupportTickets = %d want 1", body.OpenSupportTickets)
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

func TestReliabilityVehicleOpsContext(t *testing.T) {
	jwt := auth.NewJWTManager("reliability-ops-secret", time.Hour)
	tok, err := jwt.Sign(auth.Principal{
		UserID: "user_a", TenantID: "org_a", Email: "a@example.com", Roles: []string{"Admin"},
	})
	if err != nil {
		t.Fatal(err)
	}
	membership := memMembership{roles: map[string]map[string]string{"user_a": {"org_a": "Admin"}}}
	rel := &isolatingReliability{
		vehicles: map[string][]reliability.VehicleHealth{
			"org_a": {{
				VehicleID: "veh_a1", Plate: "A-1", Presence: "stale", DeviceID: "dev_a1",
				Recommendations: []string{"stale_device"},
			}},
		},
	}
	supportSvc := &isolatingSupport{
		byTenant: map[string]map[string]support.Ticket{
			"org_a": {
				"tkt_a1": {
					ID: "tkt_a1", TenantID: "org_a", Subject: "GPS stale", Severity: support.SeverityHigh,
					Status: support.StatusOpen, VehicleID: "veh_a1", CreatedAt: time.Date(2026, 8, 19, 9, 0, 0, 0, time.UTC),
				},
			},
		},
	}
	installSvc := &isolatingInstallOps{
		byTenant: map[string][]installations.Session{
			"org_a": {{
				ID: "ins_a1", TenantID: "org_a", DeviceID: "dev_a1", VehicleID: "veh_a1",
				Status: installations.StatusInProgress, CreatedAt: time.Date(2026, 8, 19, 8, 0, 0, 0, time.UTC),
			}},
		},
	}
	warrantySvc := &isolatingWarrantyOps{
		warranties: map[string][]warranty.Warranty{
			"org_a": {{
				ID: "war_a1", TenantID: "org_a", DeviceID: "dev_a1", Status: warranty.StatusActive,
				Provider: "Teltonika", EndsAt: time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC),
			}},
		},
		rma: map[string][]warranty.Case{
			"org_a": {{
				ID: "rma_a1", TenantID: "org_a", DeviceID: "dev_a1", Status: warranty.RMAOpen,
				Reason: "Battery fault", CreatedAt: time.Date(2026, 8, 19, 7, 0, 0, 0, time.UTC),
			}, {
				ID: "rma_closed", TenantID: "org_a", DeviceID: "dev_a1", Status: warranty.RMAClosed,
				CreatedAt: time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC),
			}},
		},
	}
	h := v1.NewHandler(v1.Dependencies{
		Auth:          jwt,
		Membership:    membership,
		Billing:       planBilling{planByTenant: map[string]string{"org_a": "enterprise"}},
		Reliability:   rel,
		Support:       supportSvc,
		Installations: installSvc,
		Warranty:      warrantySvc,
	})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/reliability/vehicles/veh_a1/ops-context", nil)
	req.Header.Set("Authorization", "Bearer "+tok.AccessToken)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var body reliability.VehicleOpsContext
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Vehicle.VehicleID != "veh_a1" {
		t.Fatalf("vehicle %+v", body.Vehicle)
	}
	if len(body.OpenTickets) != 1 || body.OpenTickets[0].ID != "tkt_a1" {
		t.Fatalf("tickets %+v", body.OpenTickets)
	}
	if len(body.ActiveInstallSessions) != 1 || body.ActiveInstallSessions[0].ID != "ins_a1" {
		t.Fatalf("installs %+v", body.ActiveInstallSessions)
	}
	if body.Warranty == nil || body.Warranty.ID != "war_a1" {
		t.Fatalf("warranty %+v", body.Warranty)
	}
	if len(body.OpenRMACases) != 1 || body.OpenRMACases[0].ID != "rma_a1" {
		t.Fatalf("rma %+v", body.OpenRMACases)
	}
	wantActions := []reliability.OpsAction{
		{Code: reliability.ActionViewSupportTicket, Target: "tkt_a1"},
		{Code: reliability.ActionViewInstallSession, Target: "ins_a1"},
	}
	if len(body.Actions) != len(wantActions) {
		t.Fatalf("actions %+v", body.Actions)
	}
	for i, want := range wantActions {
		if body.Actions[i] != want {
			t.Fatalf("action[%d] = %+v want %+v", i, body.Actions[i], want)
		}
	}
}

type isolatingWarrantyOps struct {
	warranties map[string][]warranty.Warranty
	rma        map[string][]warranty.Case
}

func (s *isolatingWarrantyOps) CreateWarranty(context.Context, string, warranty.CreateWarrantyInput) (warranty.Warranty, error) {
	return warranty.Warranty{}, apperr.Unavailable("not configured")
}
func (s *isolatingWarrantyOps) GetWarranty(context.Context, string, string) (warranty.Warranty, error) {
	return warranty.Warranty{}, apperr.NotFound("warranty")
}
func (s *isolatingWarrantyOps) ListWarranties(_ context.Context, tenantID string, f warranty.ListFilter) ([]warranty.Warranty, error) {
	items := s.warranties[tenantID]
	out := make([]warranty.Warranty, 0, len(items))
	for _, w := range items {
		if f.DeviceID != "" && w.DeviceID != f.DeviceID {
			continue
		}
		if f.Status != "" && w.Status != f.Status {
			continue
		}
		out = append(out, w)
	}
	return out, nil
}
func (s *isolatingWarrantyOps) PatchWarranty(context.Context, string, string, warranty.PatchWarrantyInput) (warranty.Warranty, error) {
	return warranty.Warranty{}, apperr.NotFound("warranty")
}
func (s *isolatingWarrantyOps) CreateRMA(context.Context, string, string, warranty.CreateRMAInput) (warranty.Case, error) {
	return warranty.Case{}, apperr.Unavailable("not configured")
}
func (s *isolatingWarrantyOps) GetRMA(context.Context, string, string) (warranty.Case, error) {
	return warranty.Case{}, apperr.NotFound("rma")
}
func (s *isolatingWarrantyOps) ListRMA(_ context.Context, tenantID string, f warranty.ListFilter) ([]warranty.Case, error) {
	items := s.rma[tenantID]
	out := make([]warranty.Case, 0, len(items))
	for _, c := range items {
		if f.DeviceID != "" && c.DeviceID != f.DeviceID {
			continue
		}
		if f.Status != "" && c.Status != f.Status {
			continue
		}
		out = append(out, c)
	}
	return out, nil
}
func (s *isolatingWarrantyOps) PatchRMA(context.Context, string, string, warranty.PatchRMAInput) (warranty.Case, error) {
	return warranty.Case{}, apperr.NotFound("rma")
}
func (s *isolatingWarrantyOps) ApproveRMA(context.Context, string, string) (warranty.Case, error) {
	return warranty.Case{}, apperr.NotFound("rma")
}
func (s *isolatingWarrantyOps) RejectRMA(context.Context, string, string) (warranty.Case, error) {
	return warranty.Case{}, apperr.NotFound("rma")
}
func (s *isolatingWarrantyOps) ReplaceRMA(context.Context, string, string, string, warranty.ReplaceInput) (warranty.Case, error) {
	return warranty.Case{}, apperr.NotFound("rma")
}
func (s *isolatingWarrantyOps) CloseRMA(context.Context, string, string) (warranty.Case, error) {
	return warranty.Case{}, apperr.NotFound("rma")
}

func TestReliabilityCreateSupportTicket(t *testing.T) {
	jwt := auth.NewJWTManager("reliability-ticket-secret", time.Hour)
	tokAdmin, err := jwt.Sign(auth.Principal{
		UserID: "user_a", TenantID: "org_a", Email: "a@example.com", Roles: []string{"Admin"},
	})
	if err != nil {
		t.Fatal(err)
	}
	tokViewer, err := jwt.Sign(auth.Principal{
		UserID: "user_v", TenantID: "org_a", Email: "v@example.com", Roles: []string{"Viewer"},
	})
	if err != nil {
		t.Fatal(err)
	}
	membership := memMembership{roles: map[string]map[string]string{
		"user_a": {"org_a": "Admin"},
		"user_v": {"org_a": "Viewer"},
	}}
	noPower := false
	rel := &isolatingReliability{
		vehicles: map[string][]reliability.VehicleHealth{
			"org_a": {{
				VehicleID: "veh_a1", Plate: "A-1", Presence: "offline", DeviceID: "dev_a1",
				Recommendations: []string{"stale_device", "check_power"}, ExtPower: &noPower,
			}},
		},
	}
	supportSvc := &isolatingSupport{byTenant: map[string]map[string]support.Ticket{}}
	h := v1.NewHandler(v1.Dependencies{
		Auth:        jwt,
		Membership:  membership,
		Billing:     planBilling{planByTenant: map[string]string{"org_a": "enterprise"}},
		Reliability: rel,
		Support:     supportSvc,
	})

	t.Run("creates prefilled ticket", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/reliability/vehicles/veh_a1/support-ticket",
			strings.NewReader(`{"note":"Fuse checked"}`))
		req.Header.Set("Authorization", "Bearer "+tokAdmin.AccessToken)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
		}
		var body support.Ticket
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if body.Subject != "A-1 — stale_device" {
			t.Fatalf("subject = %q", body.Subject)
		}
		if body.Severity != support.SeverityHigh {
			t.Fatalf("severity = %q", body.Severity)
		}
		if body.VehicleID != "veh_a1" || body.DeviceID != "dev_a1" {
			t.Fatalf("links %+v", body)
		}
		if !strings.Contains(body.Description, "Presence: offline") || !strings.Contains(body.Description, "Fuse checked") {
			t.Fatalf("description = %q", body.Description)
		}
	})

	t.Run("viewer forbidden", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/reliability/vehicles/veh_a1/support-ticket", nil)
		req.Header.Set("Authorization", "Bearer "+tokViewer.AccessToken)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d", rec.Code)
		}
	})

	t.Run("vehicle not found", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/reliability/vehicles/veh_missing/support-ticket", nil)
		req.Header.Set("Authorization", "Bearer "+tokAdmin.AccessToken)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("expected 404, got %d body %s", rec.Code, rec.Body.String())
		}
	})
}
