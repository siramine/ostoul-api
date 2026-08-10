package v1_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/billing"
	"github.com/ostoul/ostoul-api/internal/fleets"
	"github.com/ostoul/ostoul-api/internal/platform/ratelimit"
	v1 "github.com/ostoul/ostoul-api/internal/transport/http/v1"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"golang.org/x/crypto/bcrypt"
)

func TestReadyChecksDatabase(t *testing.T) {
	h := v1.NewHandler(v1.Dependencies{
		ReadyCheck: func(context.Context) error {
			return errors.New("db down")
		},
	})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ready", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status %d", rec.Code)
	}

	hOK := v1.NewHandler(v1.Dependencies{
		ReadyCheck: func(context.Context) error { return nil },
	})
	recOK := httptest.NewRecorder()
	hOK.ServeHTTP(recOK, httptest.NewRequest(http.MethodGet, "/api/v1/ready", nil))
	if recOK.Code != http.StatusOK {
		t.Fatalf("status %d", recOK.Code)
	}
}

func TestMetricsNotOnPublicMux(t *testing.T) {
	h := v1.NewHandler(v1.Dependencies{})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rec.Code == http.StatusOK {
		t.Fatal("/metrics must not be registered on the public API mux")
	}
}

func TestLoginRateLimit(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("password"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	users := &stubUsers{
		byEmail: map[string]auth.UserRecord{
			"u@example.com": {
				ID: "user_1", Email: "u@example.com", PasswordHash: string(hash), Status: "active",
			},
		},
		primary: map[string]struct{ tenant, role string }{
			"user_1": {tenant: "org_1", role: "Admin"},
		},
	}
	svc := &auth.AppService{
		Users: users,
		JWT:   auth.NewJWTManager("test-secret-for-rate-limit-tests", time.Hour),
	}
	h := v1.NewHandler(v1.Dependencies{
		AuthSvc:          svc,
		AuthLoginLimiter: ratelimit.New(time.Minute, 3),
	})
	body := `{"email":"u@example.com","password":"wrong"}`
	for i := 0; i < 3; i++ {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.RemoteAddr = "203.0.113.10:1234"
		h.ServeHTTP(rec, req)
		if rec.Code == http.StatusTooManyRequests {
			t.Fatalf("hit %d should not be rate limited yet", i)
		}
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "203.0.113.10:1234"
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429, got %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestLoginRejectsDisabledViaHTTP(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("password"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	users := &stubUsers{
		byEmail: map[string]auth.UserRecord{
			"u@example.com": {
				ID: "user_1", Email: "u@example.com", PasswordHash: string(hash), Status: "disabled",
			},
		},
		primary: map[string]struct{ tenant, role string }{
			"user_1": {tenant: "org_1", role: "Admin"},
		},
	}
	svc := &auth.AppService{
		Users: users,
		JWT:   auth.NewJWTManager("test-secret-for-status-tests", time.Hour),
	}
	h := v1.NewHandler(v1.Dependencies{AuthSvc: svc})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{"email":"u@example.com","password":"password"}`))
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
	var env apperr.Envelope
	_ = json.Unmarshal(rec.Body.Bytes(), &env)
	if env.Error == nil || env.Error.Code != apperr.CodeUnauthorized {
		t.Fatalf("unexpected body %s", rec.Body.String())
	}
}

type stubUsers struct {
	byEmail map[string]auth.UserRecord
	primary map[string]struct{ tenant, role string }
}

func (s *stubUsers) FindByEmail(_ context.Context, email string) (auth.UserRecord, error) {
	u, ok := s.byEmail[email]
	if !ok {
		return auth.UserRecord{}, errors.New("not found")
	}
	return u, nil
}

func (s *stubUsers) PrimaryMembership(_ context.Context, userID string) (string, string, error) {
	m, ok := s.primary[userID]
	if !ok {
		return "", "", errors.New("none")
	}
	return m.tenant, m.role, nil
}

func (s *stubUsers) ListOrgs(context.Context, string) ([]auth.Org, error) { return nil, nil }
func (s *stubUsers) HasMembership(context.Context, string, string) (string, bool, error) {
	return "", false, nil
}

type statusBilling struct {
	status string
	plan   string
}

func (b statusBilling) GetSubscription(_ context.Context, tenantID string) (billing.Subscription, error) {
	plan := b.plan
	if plan == "" {
		plan = "enterprise"
	}
	status := b.status
	if status == "" {
		status = "active"
	}
	return billing.Subscription{
		TenantID:     tenantID,
		Plan:         plan,
		Status:       status,
		Entitlements: billing.PlanEntitlements(plan),
	}, nil
}

func (b statusBilling) Require(ctx context.Context, tenantID, entitlement string) error {
	sub, err := b.GetSubscription(ctx, tenantID)
	if err != nil {
		return err
	}
	if billing.InactiveSubscription(sub.Status) {
		return billing.SubscriptionInactive(sub.Plan, sub.Status)
	}
	if !billing.HasEntitlement(sub.Plan, entitlement) {
		return billing.PlanRequired(sub.Plan, entitlement)
	}
	return nil
}

func (b statusBilling) CreateCheckoutSession(context.Context, string, string, string, string) (billing.CheckoutSession, error) {
	return billing.CheckoutSession{}, apperr.Unavailable("not configured")
}
func (b statusBilling) CreatePortalSession(context.Context, string, string) (billing.PortalSession, error) {
	return billing.PortalSession{}, apperr.Unavailable("not configured")
}
func (b statusBilling) HandleStripeWebhook(context.Context, []byte, string) error { return nil }
func (b statusBilling) EnsureQuota(context.Context, string, string) error         { return nil }
func (b statusBilling) SetPlan(context.Context, string, string) (billing.Subscription, error) {
	return billing.Subscription{}, apperr.Unavailable("not configured")
}
func (b statusBilling) ProviderConfigured() bool { return false }

func TestQueryAccessTokenRestrictedToStreams(t *testing.T) {
	if !v1.AllowsQueryAccessTokenForTest("/api/v1/stream/positions") {
		t.Fatal("stream/positions should allow query token")
	}
	if !v1.AllowsQueryAccessTokenForTest("/api/v1/stream/alerts") {
		t.Fatal("stream/alerts should allow query token")
	}
	if !v1.AllowsQueryAccessTokenForTest("/api/v1/ws/fleet") {
		t.Fatal("ws/fleet should allow query token")
	}
	if v1.AllowsQueryAccessTokenForTest("/api/v1/fleets") {
		t.Fatal("fleets must not allow query token")
	}
	if v1.AllowsQueryAccessTokenForTest("/api/v1/vehicles") {
		t.Fatal("vehicles must not allow query token")
	}

	jwt := auth.NewJWTManager("query-token-test-secret", time.Hour)
	tok, err := jwt.Sign(auth.Principal{
		UserID: "user_1", Email: "u@example.com", TenantID: "org_1", Roles: []string{"Admin"},
	})
	if err != nil {
		t.Fatal(err)
	}

	got := v1.BearerFromWSProtocolsForTest("ostoul, bearer." + tok.AccessToken)
	if got != tok.AccessToken {
		t.Fatalf("ws protocol bearer: got %q", got)
	}
	if v1.BearerFromWSProtocolsForTest("ostoul") != "" {
		t.Fatal("expected empty without bearer protocol")
	}

	h := v1.NewHandler(v1.Dependencies{
		Auth:    jwt,
		Fleets:  stubFleets{},
		Env:     "development",
		Billing: statusBilling{status: "active", plan: "enterprise"},
	})

	recDenied := httptest.NewRecorder()
	reqDenied := httptest.NewRequest(http.MethodGet, "/api/v1/fleets?access_token="+tok.AccessToken, nil)
	h.ServeHTTP(recDenied, reqDenied)
	if recDenied.Code != http.StatusUnauthorized {
		t.Fatalf("fleets with query token: expected 401, got %d", recDenied.Code)
	}

	recBearer := httptest.NewRecorder()
	reqBearer := httptest.NewRequest(http.MethodGet, "/api/v1/fleets", nil)
	reqBearer.Header.Set("Authorization", "Bearer "+tok.AccessToken)
	h.ServeHTTP(recBearer, reqBearer)
	if recBearer.Code != http.StatusOK {
		t.Fatalf("fleets with bearer: expected 200, got %d body=%s", recBearer.Code, recBearer.Body.String())
	}
}

func TestPastDueBlocksCoreAPIsButBillingReadable(t *testing.T) {
	jwt := auth.NewJWTManager("past-due-test-secret", time.Hour)
	tok, err := jwt.Sign(auth.Principal{
		UserID: "user_1", Email: "u@example.com", TenantID: "org_1", Roles: []string{"Admin"},
	})
	if err != nil {
		t.Fatal(err)
	}
	bill := statusBilling{status: "past_due", plan: "professional"}
	h := v1.NewHandler(v1.Dependencies{
		Auth:    jwt,
		Fleets:  stubFleets{},
		Billing: bill,
		Env:     "production",
	})

	recCore := httptest.NewRecorder()
	reqCore := httptest.NewRequest(http.MethodGet, "/api/v1/fleets", nil)
	reqCore.Header.Set("Authorization", "Bearer "+tok.AccessToken)
	h.ServeHTTP(recCore, reqCore)
	if recCore.Code != http.StatusForbidden {
		t.Fatalf("past_due fleets: expected 403, got %d body=%s", recCore.Code, recCore.Body.String())
	}

	recBill := httptest.NewRecorder()
	reqBill := httptest.NewRequest(http.MethodGet, "/api/v1/billing/subscription", nil)
	reqBill.Header.Set("Authorization", "Bearer "+tok.AccessToken)
	h.ServeHTTP(recBill, reqBill)
	if recBill.Code != http.StatusOK {
		t.Fatalf("past_due billing: expected 200, got %d body=%s", recBill.Code, recBill.Body.String())
	}
	var sub billing.Subscription
	if err := json.Unmarshal(recBill.Body.Bytes(), &sub); err != nil {
		t.Fatal(err)
	}
	if !strings.EqualFold(sub.Status, "past_due") {
		t.Fatalf("status %q", sub.Status)
	}
}

func TestNilBillingFailClosedInProduction(t *testing.T) {
	jwt := auth.NewJWTManager("nil-billing-test-secret", time.Hour)
	tok, err := jwt.Sign(auth.Principal{
		UserID: "user_1", Email: "u@example.com", TenantID: "org_1", Roles: []string{"Admin"},
	})
	if err != nil {
		t.Fatal(err)
	}
	h := v1.NewHandler(v1.Dependencies{
		Auth:   jwt,
		Fleets: stubFleets{},
		Env:    "production",
	})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/fleets", nil)
	req.Header.Set("Authorization", "Bearer "+tok.AccessToken)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d body=%s", rec.Code, rec.Body.String())
	}
}

type stubFleets struct{}

func (stubFleets) List(context.Context, string) ([]fleets.Fleet, error) {
	return []fleets.Fleet{{ID: "fl_1", Name: "Fleet"}}, nil
}
func (stubFleets) Get(context.Context, string, string) (fleets.Fleet, error) {
	return fleets.Fleet{}, apperr.NotFound("fleet")
}
func (stubFleets) Create(context.Context, string, fleets.CreateInput) (fleets.Fleet, error) {
	return fleets.Fleet{}, apperr.Unavailable("not implemented")
}
func (stubFleets) Delete(context.Context, string, string) error {
	return apperr.Unavailable("not implemented")
}
func (stubFleets) Restore(context.Context, string, string) error {
	return apperr.Unavailable("not implemented")
}
