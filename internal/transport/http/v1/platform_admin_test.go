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

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/billing"
	"github.com/ostoul/ostoul-api/internal/catalog"
	"github.com/ostoul/ostoul-api/internal/platformcontrol"
	platformauth "github.com/ostoul/ostoul-api/internal/platformcontrol/auth"
	v1 "github.com/ostoul/ostoul-api/internal/transport/http/v1"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/paging"
)

type adminMemTenants struct {
	mu   sync.Mutex
	byID map[string]platformcontrol.TenantSummary
}

func (m *adminMemTenants) ensure() {
	if m.byID == nil {
		m.byID = map[string]platformcontrol.TenantSummary{}
	}
}

func (m *adminMemTenants) List(context.Context, platformcontrol.ListTenantsFilter) (paging.Result[platformcontrol.TenantSummary], error) {
	return paging.Result[platformcontrol.TenantSummary]{}, nil
}

func (m *adminMemTenants) Get(_ context.Context, id string) (platformcontrol.TenantSummary, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure()
	sum, ok := m.byID[id]
	if !ok {
		return platformcontrol.TenantSummary{}, apperr.NotFound("tenant")
	}
	return sum, nil
}

func (m *adminMemTenants) Patch(_ context.Context, id string, in platformcontrol.TenantPatch) (platformcontrol.TenantSummary, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure()
	sum, ok := m.byID[id]
	if !ok {
		return platformcontrol.TenantSummary{}, apperr.NotFound("tenant")
	}
	if in.Name != nil {
		sum.Name = strings.TrimSpace(*in.Name)
	}
	if in.CountryCode != nil {
		sum.CountryCode = strings.ToUpper(strings.TrimSpace(*in.CountryCode))
	}
	if in.Timezone != nil {
		sum.Timezone = strings.TrimSpace(*in.Timezone)
	}
	if in.DefaultLocale != nil {
		sum.DefaultLocale = strings.ToLower(strings.TrimSpace(*in.DefaultLocale))
	}
	if in.Currency != nil {
		sum.Currency = strings.ToUpper(strings.TrimSpace(*in.Currency))
	}
	if in.InternalNotes != nil {
		sum.InternalNotes = *in.InternalNotes
	}
	m.byID[id] = sum
	return sum, nil
}

func (m *adminMemTenants) ListAudit(context.Context, string, platformcontrol.AuditListFilter) (paging.Result[platformcontrol.TenantAuditEntry], error) {
	return paging.Result[platformcontrol.TenantAuditEntry]{}, nil
}
func (m *adminMemTenants) PendingDLQCount(context.Context, string) (int, error) { return 0, nil }
func (m *adminMemTenants) LastDeviceMessageAt(context.Context, string) (*time.Time, error) {
	return nil, nil
}

type adminMemBilling struct {
	mu   sync.Mutex
	subs map[string]billing.Subscription
}

func (b *adminMemBilling) ensure() {
	if b.subs == nil {
		b.subs = map[string]billing.Subscription{}
	}
}

func (b *adminMemBilling) GetSubscription(_ context.Context, tenantID string) (billing.Subscription, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.ensure()
	sub, ok := b.subs[tenantID]
	if !ok {
		return billing.Subscription{}, apperr.NotFound("subscription")
	}
	return sub, nil
}

func (b *adminMemBilling) Require(ctx context.Context, tenantID, entitlement string) error {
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

func (b *adminMemBilling) EnsureQuota(context.Context, string, string) error { return nil }
func (b *adminMemBilling) CreateCheckoutSession(context.Context, string, string, string, string) (billing.CheckoutSession, error) {
	return billing.CheckoutSession{}, apperr.Unavailable("n/a")
}
func (b *adminMemBilling) CreatePortalSession(context.Context, string, string) (billing.PortalSession, error) {
	return billing.PortalSession{}, apperr.Unavailable("n/a")
}
func (b *adminMemBilling) HandleStripeWebhook(context.Context, []byte, string) error { return nil }
func (b *adminMemBilling) ProviderConfigured() bool                                  { return false }

func (b *adminMemBilling) SetPlan(_ context.Context, tenantID string, in billing.PlanUpdate) (billing.Subscription, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.ensure()
	sub, ok := b.subs[tenantID]
	if !ok {
		return billing.Subscription{}, apperr.NotFound("subscription")
	}
	plan := billing.NormalizePlan(in.Plan)
	if !billing.ValidPlan(plan) {
		return billing.Subscription{}, apperr.Validation("invalid plan", apperr.FieldIssue{Field: "plan", Issue: "invalid"})
	}
	sub.Plan = plan
	if !in.KeepStatus {
		status := strings.ToLower(strings.TrimSpace(in.Status))
		if status == "" {
			status = "active"
		}
		sub.Status = status
	}
	sub.Entitlements = billing.PlanEntitlements(plan)
	b.subs[tenantID] = sub
	return sub, nil
}

func (b *adminMemBilling) SetSubscriptionStatus(_ context.Context, tenantID, status string) (billing.Subscription, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.ensure()
	sub, ok := b.subs[tenantID]
	if !ok {
		return billing.Subscription{}, apperr.NotFound("subscription")
	}
	status = strings.ToLower(strings.TrimSpace(status))
	switch status {
	case "active", "suspended":
	default:
		return billing.Subscription{}, apperr.Validation("invalid status", apperr.FieldIssue{Field: "status", Issue: "invalid"})
	}
	sub.Status = status
	b.subs[tenantID] = sub
	return sub, nil
}

func adminHandler(t *testing.T, tenants *adminMemTenants, bill *adminMemBilling, cat catalog.Service, invite func(context.Context, string, string, string, string) error, auditor platformcontrol.Auditor) (*v1.Handler, *platformauth.JWTManager, *auth.JWTManager, platformcontrol.Principal) {
	t.Helper()
	jwt := platformauth.NewJWTManager("admin-test-secret", platformcontrol.DefaultAccessTTL)
	tenantJWT := auth.NewJWTManager("tenant-test-secret", time.Hour)
	p := platformcontrol.Principal{
		OperatorID: "pop_owner", Email: "ops@ostoul.com", Name: "Ops",
		Roles: []string{platformcontrol.RoleOwner}, MFAVerified: true,
	}
	authSvc := &platformauth.AppService{JWT: jwt}
	h := v1.NewHandler(v1.Dependencies{
		PlatformEnabled:       true,
		PlatformAuth:          authSvc,
		PlatformAuthenticator: jwt,
		PlatformAuditor:       auditor,
		PlatformTenants:       tenants,
		PlatformIssueInvite:   invite,
		Billing:               bill,
		Catalog:               cat,
		Auth:                  tenantJWT,
		Membership: memMembership{roles: map[string]map[string]string{
			"user_a": {"org_acme": "Admin"},
		}},
	})
	return h, jwt, tenantJWT, p
}

func TestPlatformPatchTenantMetadata(t *testing.T) {
	tenants := &adminMemTenants{byID: map[string]platformcontrol.TenantSummary{
		"org_acme": {
			ID: "org_acme", Name: "Acme Fleet", Plan: "professional", Status: "active",
			CreatedAt: time.Now().UTC(), CountryCode: "MA", Timezone: "UTC", DefaultLocale: "en",
		},
	}}
	auditor := &memAuditor{}
	h, jwt, _, p := adminHandler(t, tenants, &adminMemBilling{}, nil, nil, auditor)
	access, _ := jwt.Sign(p)

	notes := "VIP account"
	raw, _ := json.Marshal(map[string]any{"internalNotes": notes, "defaultLocale": "fr"})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPatch, "/api/v1/platform/tenants/org_acme", bytes.NewReader(raw))
	req.Header.Set("Authorization", "Bearer "+access.AccessToken)
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var out platformcontrol.TenantSummary
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.InternalNotes != notes || out.DefaultLocale != "fr" {
		t.Fatalf("patch result %+v", out)
	}
	auditor.mu.Lock()
	defer auditor.mu.Unlock()
	if len(auditor.entries) != 1 || auditor.entries[0].Action != "platform.tenant.update" {
		t.Fatalf("audit %+v", auditor.entries)
	}
}

func TestPlatformPatchSubscriptionRequiresStepUpAndReason(t *testing.T) {
	tenants := &adminMemTenants{byID: map[string]platformcontrol.TenantSummary{
		"org_acme": {ID: "org_acme", Name: "Acme", Plan: "starter", Status: "active", CreatedAt: time.Now().UTC()},
	}}
	bill := &adminMemBilling{subs: map[string]billing.Subscription{
		"org_acme": {TenantID: "org_acme", Plan: "starter", Status: "active", Entitlements: billing.PlanEntitlements("starter")},
	}}
	auditor := &memAuditor{}
	h, jwt, _, p := adminHandler(t, tenants, bill, nil, nil, auditor)
	access, _ := jwt.Sign(p)

	raw, _ := json.Marshal(map[string]any{"plan": "professional", "reason": "upgrade"})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPatch, "/api/v1/platform/tenants/org_acme/subscription", bytes.NewReader(raw))
	req.Header.Set("Authorization", "Bearer "+access.AccessToken)
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 without step-up, got %d", rec.Code)
	}

	rec2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodPatch, "/api/v1/platform/tenants/org_acme/subscription", bytes.NewReader(raw))
	req2.Header.Set("Authorization", "Bearer "+access.AccessToken)
	req2.Header.Set("Content-Type", "application/json")
	req2.Header.Set(platformauth.HeaderMFAStepUp, stepUpHeader(t, jwt, p))
	h.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec2.Code, rec2.Body.String())
	}
	sub, _ := bill.GetSubscription(context.Background(), "org_acme")
	if sub.Plan != "professional" || sub.Status != "active" {
		t.Fatalf("sub %+v", sub)
	}
	auditor.mu.Lock()
	defer auditor.mu.Unlock()
	if len(auditor.entries) != 1 || auditor.entries[0].Action != "platform.tenant.subscription.update" {
		t.Fatalf("audit %+v", auditor.entries)
	}
}

func TestPlatformSuspendAndReactivate(t *testing.T) {
	tenants := &adminMemTenants{byID: map[string]platformcontrol.TenantSummary{
		"org_acme": {ID: "org_acme", Name: "Acme Fleet", Plan: "professional", Status: "active", CreatedAt: time.Now().UTC()},
	}}
	bill := &adminMemBilling{subs: map[string]billing.Subscription{
		"org_acme": {TenantID: "org_acme", Plan: "professional", Status: "active", Entitlements: billing.PlanEntitlements("professional")},
	}}
	auditor := &memAuditor{}
	h, jwt, tenantJWT, p := adminHandler(t, tenants, bill, nil, nil, auditor)
	access, _ := jwt.Sign(p)

	raw, _ := json.Marshal(map[string]any{"reason": "Non-payment — invoice #4521"})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/platform/tenants/org_acme/suspend", bytes.NewReader(raw))
	req.Header.Set("Authorization", "Bearer "+access.AccessToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(platformauth.HeaderMFAStepUp, stepUpHeader(t, jwt, p))
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("suspend status %d body %s", rec.Code, rec.Body.String())
	}
	sub, _ := bill.GetSubscription(context.Background(), "org_acme")
	if sub.Status != "suspended" {
		t.Fatalf("expected suspended, got %s", sub.Status)
	}

	// Suspended tenant fleet API blocked via subscription_inactive.
	tok, err := tenantJWT.Sign(auth.Principal{
		UserID: "user_a", TenantID: "org_acme", Email: "a@acme.ma", Roles: []string{"Admin"},
	})
	if err != nil {
		t.Fatal(err)
	}
	recFleet := httptest.NewRecorder()
	reqFleet := httptest.NewRequest(http.MethodGet, "/api/v1/vehicles", nil)
	reqFleet.Header.Set("Authorization", "Bearer "+tok.AccessToken)
	h.ServeHTTP(recFleet, reqFleet)
	if recFleet.Code != http.StatusForbidden {
		t.Fatalf("expected fleet 403, got %d %s", recFleet.Code, recFleet.Body.String())
	}
	if !strings.Contains(recFleet.Body.String(), "subscription_inactive") {
		t.Fatalf("expected subscription_inactive, body %s", recFleet.Body.String())
	}

	raw2, _ := json.Marshal(map[string]any{"reason": "Payment received"})
	rec2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/platform/tenants/org_acme/reactivate", bytes.NewReader(raw2))
	req2.Header.Set("Authorization", "Bearer "+access.AccessToken)
	req2.Header.Set("Content-Type", "application/json")
	req2.Header.Set(platformauth.HeaderMFAStepUp, stepUpHeader(t, jwt, p))
	h.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("reactivate %d %s", rec2.Code, rec2.Body.String())
	}
	sub, _ = bill.GetSubscription(context.Background(), "org_acme")
	if sub.Status != "active" {
		t.Fatalf("expected active, got %s", sub.Status)
	}

	auditor.mu.Lock()
	defer auditor.mu.Unlock()
	if len(auditor.entries) != 2 {
		t.Fatalf("audit count %d", len(auditor.entries))
	}
	if auditor.entries[0].Action != "platform.tenant.suspend" || auditor.entries[1].Action != "platform.tenant.reactivate" {
		t.Fatalf("actions %+v %+v", auditor.entries[0].Action, auditor.entries[1].Action)
	}
	if auditor.entries[0].BeforeData["status"] != "active" || auditor.entries[0].AfterData["status"] != "suspended" {
		t.Fatalf("suspend before/after %+v %+v", auditor.entries[0].BeforeData, auditor.entries[0].AfterData)
	}
}

func TestPlatformResendAdminInvite(t *testing.T) {
	tenants := &adminMemTenants{byID: map[string]platformcontrol.TenantSummary{
		"org_acme": {ID: "org_acme", Name: "Acme Fleet", Plan: "starter", Status: "active", CreatedAt: time.Now().UTC()},
	}}
	cat := &stubCatalog{users: map[string][]catalog.OrgUser{
		"org_acme": {{
			ID: "ou_1", TenantID: "org_acme", UserID: "usr_admin",
			Name: "Fleet Admin", Email: "admin@acme.ma", Role: "Admin", Status: "invited",
		}},
	}}
	var invited []string
	auditor := &memAuditor{}
	h, jwt, _, p := adminHandler(t, tenants, &adminMemBilling{subs: map[string]billing.Subscription{
		"org_acme": {TenantID: "org_acme", Plan: "starter", Status: "active"},
	}}, cat, func(_ context.Context, userID, email, orgName, inviter string) error {
		invited = append(invited, userID+"|"+email+"|"+orgName+"|"+inviter)
		return nil
	}, auditor)
	access, _ := jwt.Sign(p)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/platform/tenants/org_acme/admins/ou_1/resend-invite", bytes.NewReader([]byte(`{"reason":"lost email"}`)))
	req.Header.Set("Authorization", "Bearer "+access.AccessToken)
	req.Header.Set("Content-Type", "application/json")
	// Medium risk — no MFA step-up.
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	if len(invited) != 1 || !strings.HasPrefix(invited[0], "usr_admin|admin@acme.ma|Acme Fleet|") {
		t.Fatalf("invite call %+v", invited)
	}
	auditor.mu.Lock()
	defer auditor.mu.Unlock()
	if len(auditor.entries) != 1 || auditor.entries[0].Action != "platform.tenant.invite.resend" {
		t.Fatalf("audit %+v", auditor.entries)
	}
}

// stubCatalog implements only the OrgUser methods used by platform admin handlers.
type stubCatalog struct {
	catalog.Service
	users map[string][]catalog.OrgUser
}

func (c *stubCatalog) ListOrgUsers(_ context.Context, tenantID string) ([]catalog.OrgUser, error) {
	return c.users[tenantID], nil
}
func (c *stubCatalog) GetOrgUser(_ context.Context, tenantID, id string) (catalog.OrgUser, error) {
	for _, u := range c.users[tenantID] {
		if u.ID == id {
			return u, nil
		}
	}
	return catalog.OrgUser{}, apperr.NotFound("user")
}
