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
	"github.com/ostoul/ostoul-api/internal/hardwarelifecycle"
	v1 "github.com/ostoul/ostoul-api/internal/transport/http/v1"
)

type memHardwareLifecycle struct {
	lastTenant string
	lastDays   int
}

func (m *memHardwareLifecycle) Summary(_ context.Context, tenantID string, opts hardwarelifecycle.SummaryOpts) (hardwarelifecycle.Summary, error) {
	m.lastTenant = tenantID
	m.lastDays = opts.Days
	return hardwarelifecycle.Summary{
		Days:    opts.Days,
		AsOf:    time.Now().UTC(),
		Honesty: hardwarelifecycle.SummaryHonesty,
		SIMAlerts: hardwarelifecycle.SIMAlertCounts{ByKind: map[string]int{}},
	}, nil
}

func (m *memHardwareLifecycle) DeviceLifecycle(_ context.Context, _, deviceID string, _ bool) (hardwarelifecycle.DeviceLifecycle, error) {
	return hardwarelifecycle.DeviceLifecycle{DeviceID: deviceID, Stage: hardwarelifecycle.StageActive}, nil
}

func (m *memHardwareLifecycle) SIMAlerts(context.Context, string, string, int) ([]hardwarelifecycle.SIMAlert, error) {
	return nil, nil
}

func (m *memHardwareLifecycle) ListAccessories(context.Context, string, string, string) ([]hardwarelifecycle.Accessory, error) {
	return nil, nil
}

func (m *memHardwareLifecycle) CreateAccessory(_ context.Context, tenantID string, in hardwarelifecycle.CreateAccessoryInput) (hardwarelifecycle.Accessory, error) {
	now := time.Now().UTC()
	return hardwarelifecycle.Accessory{
		ID:            "dac_test",
		TenantID:      tenantID,
		DeviceID:      in.DeviceID,
		AccessoryType: in.AccessoryType,
		InstalledAt:   now,
		CreatedAt:     now,
		UpdatedAt:     now,
	}, nil
}

func (m *memHardwareLifecycle) PatchAccessory(context.Context, string, string, hardwarelifecycle.PatchAccessoryInput) (hardwarelifecycle.Accessory, error) {
	return hardwarelifecycle.Accessory{ID: "dac_test"}, nil
}

func (m *memHardwareLifecycle) DeleteAccessory(context.Context, string, string) error {
	return nil
}

func TestHardwareLifecycleEntitlementAndSummary(t *testing.T) {
	jwt := auth.NewJWTManager("hlc-test-secret", time.Hour)
	tokPro, err := jwt.Sign(auth.Principal{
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
		"user_a":     {"org_a": "Admin"},
		"user_s":     {"org_starter": "Admin"},
	}}
	lc := &memHardwareLifecycle{}
	h := v1.NewHandler(v1.Dependencies{
		Auth:              jwt,
		Membership:        membership,
		Billing:           planBilling{planByTenant: map[string]string{"org_a": "professional", "org_starter": "starter"}},
		HardwareLifecycle: lc,
	})

	t.Run("starter forbidden", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/hardware-lifecycle/summary", nil)
		req.Header.Set("Authorization", "Bearer "+tokStarter.AccessToken)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d body %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("pro summary", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/hardware-lifecycle/summary?days=30", nil)
		req.Header.Set("Authorization", "Bearer "+tokPro.AccessToken)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d body %s", rec.Code, rec.Body.String())
		}
		if lc.lastTenant != "org_a" || lc.lastDays != 30 {
			t.Fatalf("unexpected opts tenant=%s days=%d", lc.lastTenant, lc.lastDays)
		}
		var body hardwarelifecycle.Summary
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if body.Days != 30 || body.Honesty == "" {
			t.Fatalf("unexpected body %+v", body)
		}
	})

	t.Run("create accessory", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/hardware-lifecycle/accessories",
			strings.NewReader(`{"deviceId":"dev_a","accessoryType":"fuel_probe","label":"Probe 1"}`))
		req.Header.Set("Authorization", "Bearer "+tokPro.AccessToken)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d body %s", rec.Code, rec.Body.String())
		}
	})
}
