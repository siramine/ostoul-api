package v1_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/reliability"
	"github.com/ostoul/ostoul-api/internal/reports"
	v1 "github.com/ostoul/ostoul-api/internal/transport/http/v1"
	"github.com/ostoul/ostoul-api/pkg/paging"
)

type hubReliability struct {
	summary reliability.Summary
}

func (h hubReliability) Summary(_ context.Context, _ string) (reliability.Summary, error) {
	return h.summary, nil
}
func (hubReliability) ListVehicles(_ context.Context, _ string, _ reliability.ListFilter) (paging.Result[reliability.VehicleHealth], error) {
	return paging.NewResult([]reliability.VehicleHealth{}, 0, paging.Params{}), nil
}
func (hubReliability) VehicleTimeline(_ context.Context, _, _ string, _ reliability.TimelineFilter) (reliability.VehicleTimeline, error) {
	return reliability.VehicleTimeline{}, nil
}

func TestAnalyticsHubCatalogRequiresAnalytics(t *testing.T) {
	jwt := auth.NewJWTManager("hub-test-secret", time.Hour)
	tokStarter, _ := jwt.Sign(auth.Principal{
		UserID: "user_s", TenantID: "org_starter", Email: "s@example.com", Roles: []string{"Admin"},
	})
	tokPro, _ := jwt.Sign(auth.Principal{
		UserID: "user_p", TenantID: "org_pro", Email: "p@example.com", Roles: []string{"Admin"},
	})
	membership := memMembership{roles: map[string]map[string]string{
		"user_s": {"org_starter": "Admin"},
		"user_p": {"org_pro": "Admin"},
	}}
	h := v1.NewHandler(v1.Dependencies{
		Auth:       jwt,
		Membership: membership,
		Billing: planBilling{planByTenant: map[string]string{
			"org_starter": "starter",
			"org_pro":     "professional",
		}},
		Reports: &fakeReports{},
	})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/analytics/hub/catalog", nil)
	req.Header.Set("Authorization", "Bearer "+tokStarter.AccessToken)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("starter status=%d body=%s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/api/v1/analytics/hub/catalog", nil)
	req.Header.Set("Authorization", "Bearer "+tokPro.AccessToken)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("pro status=%d body=%s", rec.Code, rec.Body.String())
	}
	var cat reports.HubCatalog
	if err := json.Unmarshal(rec.Body.Bytes(), &cat); err != nil {
		t.Fatal(err)
	}
	if len(cat.Templates) == 0 {
		t.Fatal("expected templates")
	}
	foundExec := false
	for _, tpl := range cat.Templates {
		if tpl.ID == reports.TemplateExecutive && tpl.Entitled {
			foundExec = true
		}
	}
	if !foundExec {
		t.Fatal("expected entitled executive template for pro tenant")
	}
}

func TestAnalyticsHubSummaryCrossDomain(t *testing.T) {
	jwt := auth.NewJWTManager("hub-test-secret", time.Hour)
	tokPro, _ := jwt.Sign(auth.Principal{
		UserID: "user_p", TenantID: "org_pro", Email: "p@example.com", Roles: []string{"Viewer"},
	})
	membership := memMembership{roles: map[string]map[string]string{
		"user_p": {"org_pro": "Viewer"},
	}}
	h := v1.NewHandler(v1.Dependencies{
		Auth:       jwt,
		Membership: membership,
		Billing: planBilling{planByTenant: map[string]string{
			"org_pro": "professional",
		}},
		Reports: &fakeReports{},
		Reliability: hubReliability{summary: reliability.Summary{
			TotalVehicles: 10, StaleOrOffline: 2, OpenSupportTickets: 1,
		}},
	})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/analytics/hub/summary", nil)
	req.Header.Set("Authorization", "Bearer "+tokPro.AccessToken)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var sum reports.HubSummary
	if err := json.Unmarshal(rec.Body.Bytes(), &sum); err != nil {
		t.Fatal(err)
	}
	if sum.Source != reports.HubSummarySourceExecutive {
		t.Fatalf("source=%q", sum.Source)
	}
	if sum.TotalCostMad != 700 {
		t.Fatalf("totalCostMad=%v want 700", sum.TotalCostMad)
	}
	if sum.Maintenance == nil {
		t.Fatal("expected maintenance section")
	}
	if sum.Reliability == nil || sum.Reliability.OpenSupportTickets != 1 {
		t.Fatalf("reliability=%+v", sum.Reliability)
	}
}

func TestAnalyticsHubSummaryDefaultCalendarMonth(t *testing.T) {
	jwt := auth.NewJWTManager("hub-test-secret", time.Hour)
	tokPro, _ := jwt.Sign(auth.Principal{
		UserID: "user_p", TenantID: "org_pro", Email: "p@example.com", Roles: []string{"Viewer"},
	})
	membership := memMembership{roles: map[string]map[string]string{
		"user_p": {"org_pro": "Viewer"},
	}}
	h := v1.NewHandler(v1.Dependencies{
		Auth:       jwt,
		Membership: membership,
		Billing: planBilling{planByTenant: map[string]string{
			"org_pro": "professional",
		}},
		Reports: &fakeReports{},
	})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/analytics/hub/summary", nil)
	req.Header.Set("Authorization", "Bearer "+tokPro.AccessToken)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var sum reports.HubSummary
	if err := json.Unmarshal(rec.Body.Bytes(), &sum); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	wantFrom := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	wantTo := wantFrom.AddDate(0, 1, 0)
	if !sum.PeriodStart.Equal(wantFrom) {
		t.Fatalf("periodStart=%v want %v", sum.PeriodStart, wantFrom)
	}
	if !sum.PeriodEnd.Equal(wantTo) {
		t.Fatalf("periodEnd=%v want %v", sum.PeriodEnd, wantTo)
	}
}
