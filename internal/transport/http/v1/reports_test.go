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
	"github.com/ostoul/ostoul-api/internal/reports"
	v1 "github.com/ostoul/ostoul-api/internal/transport/http/v1"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

type fakeReports struct {
	lastCreate reports.CreateScheduleInput
	schedules  map[string][]reports.Schedule
}

func (f *fakeReports) CreateSchedule(_ context.Context, tenantID, actor string, in reports.CreateScheduleInput) (reports.Schedule, error) {
	f.lastCreate = in
	if len(in.Recipients) == 0 {
		return reports.Schedule{}, apperr.Validation("recipients required", apperr.FieldIssue{Field: "recipients", Issue: "required"})
	}
	sch := reports.Schedule{
		ID:         "rsch_test",
		TenantID:   tenantID,
		Name:       in.Name,
		Cadence:    in.Cadence,
		Locale:     in.Locale,
		Recipients: in.Recipients,
		IncludePDF: in.IncludePDF,
		Active:     true,
		CreatedBy:  actor,
		CreatedAt:  time.Now().UTC(),
		NextRunAt:  time.Now().UTC().Add(24 * time.Hour),
	}
	if f.schedules == nil {
		f.schedules = map[string][]reports.Schedule{}
	}
	f.schedules[tenantID] = append(f.schedules[tenantID], sch)
	return sch, nil
}

func (f *fakeReports) ListSchedules(_ context.Context, tenantID string) ([]reports.Schedule, error) {
	return f.schedules[tenantID], nil
}
func (f *fakeReports) DeleteSchedule(context.Context, string, string) error { return nil }
func (f *fakeReports) ListRuns(context.Context, string, int) ([]reports.Run, error) {
	return nil, nil
}
func (f *fakeReports) GetRunHTML(context.Context, string, string) (string, string, error) {
	return "", "", apperr.NotFound("report run")
}
func (f *fakeReports) Preview(_ context.Context, _, locale, cadence string) (string, string, error) {
	return "subj-" + locale + "-" + cadence, "<html/>", nil
}
func (f *fakeReports) RunDue(context.Context, time.Time) (int, error) { return 0, nil }
func (f *fakeReports) RunNow(context.Context, string, string) (reports.Run, error) {
	return reports.Run{}, apperr.NotFound("report schedule")
}

func TestReportSchedulesEntitlementAndRecipients(t *testing.T) {
	jwt := auth.NewJWTManager("reports-test-secret", time.Hour)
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
		"user_a": {"org_a": "Admin"},
		"user_s": {"org_starter": "Admin"},
	}}
	svc := &fakeReports{}
	h := v1.NewHandler(v1.Dependencies{
		Auth:       jwt,
		Membership: membership,
		Billing: planBilling{planByTenant: map[string]string{
			"org_a":       "professional",
			"org_starter": "starter",
		}},
		Reports: svc,
	})

	t.Run("starter forbidden", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/report-schedules", nil)
		req.Header.Set("Authorization", "Bearer "+tokStarter.AccessToken)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d body %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("create with recipient objects", func(t *testing.T) {
		body := `{
			"name":"Daily ops",
			"cadence":"daily",
			"locale":"en",
			"hourLocal":8,
			"recipients":[
				{"email":"ops@example.com","locale":"fr","includePdf":true},
				"mgr@example.com"
			]
		}`
		req := httptest.NewRequest(http.MethodPost, "/api/v1/report-schedules", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+tokPro.AccessToken)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("create status %d body %s", rec.Code, rec.Body.String())
		}
		if len(svc.lastCreate.Recipients) != 2 {
			t.Fatalf("recipients %+v", svc.lastCreate.Recipients)
		}
		if svc.lastCreate.Recipients[0].Email != "ops@example.com" || svc.lastCreate.Recipients[0].Locale != "fr" {
			t.Fatalf("first %+v", svc.lastCreate.Recipients[0])
		}
		if svc.lastCreate.Cadence != "daily" {
			t.Fatalf("cadence %q", svc.lastCreate.Cadence)
		}
		var out reports.Schedule
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		if out.ID == "" || len(out.Recipients) != 2 {
			t.Fatalf("response %+v", out)
		}
	})

	t.Run("preview accepts cadence", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/report-schedules/preview",
			strings.NewReader(`{"locale":"fr","cadence":"daily"}`))
		req.Header.Set("Authorization", "Bearer "+tokPro.AccessToken)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), "subj-fr-daily") {
			t.Fatalf("body %s", rec.Body.String())
		}
	})
}
