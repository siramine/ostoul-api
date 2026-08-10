package v1_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/dispatch"
	"github.com/ostoul/ostoul-api/internal/dispatchops"
	"github.com/ostoul/ostoul-api/internal/drivercompliance"
	v1 "github.com/ostoul/ostoul-api/internal/transport/http/v1"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

type isolatingDriverCompliance struct {
	mu       sync.Mutex
	training map[string]map[string]drivercompliance.Training // tenant -> id
}

func (s *isolatingDriverCompliance) ensure(tid string) {
	if s.training == nil {
		s.training = map[string]map[string]drivercompliance.Training{}
	}
	if s.training[tid] == nil {
		s.training[tid] = map[string]drivercompliance.Training{}
	}
}

func (s *isolatingDriverCompliance) ListDocuments(context.Context, string, string) ([]drivercompliance.Document, error) {
	return nil, nil
}
func (s *isolatingDriverCompliance) GetDocument(context.Context, string, string, string) (drivercompliance.Document, error) {
	return drivercompliance.Document{}, apperr.NotFound("document")
}
func (s *isolatingDriverCompliance) CreateDocument(context.Context, string, string, drivercompliance.CreateDocumentInput) (drivercompliance.Document, error) {
	return drivercompliance.Document{}, nil
}
func (s *isolatingDriverCompliance) DeleteDocument(context.Context, string, string, string) error {
	return nil
}
func (s *isolatingDriverCompliance) ListTraining(_ context.Context, tenantID, _ string) ([]drivercompliance.Training, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensure(tenantID)
	out := make([]drivercompliance.Training, 0, len(s.training[tenantID]))
	for _, t := range s.training[tenantID] {
		out = append(out, t)
	}
	return out, nil
}
func (s *isolatingDriverCompliance) CreateTraining(_ context.Context, tenantID, driverID string, in drivercompliance.CreateTrainingInput) (drivercompliance.Training, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensure(tenantID)
	t := drivercompliance.Training{
		ID: ids.New("dtrn"), TenantID: tenantID, DriverID: driverID,
		CourseName: in.CourseName, Provider: in.Provider,
	}
	s.training[tenantID][t.ID] = t
	return t, nil
}
func (s *isolatingDriverCompliance) PatchTraining(context.Context, string, string, string, drivercompliance.PatchTrainingInput) (drivercompliance.Training, error) {
	return drivercompliance.Training{}, apperr.NotFound("training")
}
func (s *isolatingDriverCompliance) DeleteTraining(context.Context, string, string, string) error {
	return nil
}
func (s *isolatingDriverCompliance) ListIncidents(context.Context, string, string) ([]drivercompliance.Incident, error) {
	return nil, nil
}
func (s *isolatingDriverCompliance) CreateIncident(context.Context, string, string, drivercompliance.CreateIncidentInput) (drivercompliance.Incident, error) {
	return drivercompliance.Incident{}, nil
}
func (s *isolatingDriverCompliance) PatchIncident(context.Context, string, string, string, drivercompliance.PatchIncidentInput) (drivercompliance.Incident, error) {
	return drivercompliance.Incident{}, apperr.NotFound("incident")
}
func (s *isolatingDriverCompliance) DeleteIncident(context.Context, string, string, string) error {
	return nil
}
func (s *isolatingDriverCompliance) GetReminderSettings(_ context.Context, tenantID string) (drivercompliance.ReminderSettings, error) {
	return drivercompliance.ReminderSettings{TenantID: tenantID, DaysBefore: 30, Recipients: []string{}, Active: true}, nil
}
func (s *isolatingDriverCompliance) PatchReminderSettings(ctx context.Context, tenantID string, _ drivercompliance.PatchReminderInput) (drivercompliance.ReminderSettings, error) {
	return s.GetReminderSettings(ctx, tenantID)
}
func (s *isolatingDriverCompliance) RunDueReminders(context.Context) (int, error) { return 0, nil }

func TestWave3DriverComplianceEntitlementAndIsolation(t *testing.T) {
	jwt := auth.NewJWTManager("wave3-secret", time.Hour)
	tokPro, err := jwt.Sign(auth.Principal{UserID: "user_p", TenantID: "org_pro", Email: "p@example.com", Roles: []string{"Admin"}})
	if err != nil {
		t.Fatal(err)
	}
	tokStarter, err := jwt.Sign(auth.Principal{UserID: "user_s", TenantID: "org_starter", Email: "s@example.com", Roles: []string{"Admin"}})
	if err != nil {
		t.Fatal(err)
	}

	dc := &isolatingDriverCompliance{}
	dc.ensure("org_foreign")
	dc.training["org_foreign"]["dtrn_secret"] = drivercompliance.Training{ID: "dtrn_secret", TenantID: "org_foreign", CourseName: "Secret"}

	h := v1.NewHandler(v1.Dependencies{
		Auth: jwt,
		Membership: memMembership{roles: map[string]map[string]string{
			"user_p": {"org_pro": "Admin"},
			"user_s": {"org_starter": "Admin"},
		}},
		Billing: planBilling{planByTenant: map[string]string{
			"org_pro":     "professional",
			"org_starter": "starter",
		}},
		DriverCompliance: dc,
	})

	t.Run("starter forbidden", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/drivers/reminder-settings", nil)
		req.Header.Set("Authorization", "Bearer "+tokStarter.AccessToken)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("starter reminders: %d", rec.Code)
		}
	})

	t.Run("pro create training isolate", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/drivers/seed_drv_1/training", strings.NewReader(`{"courseName":"Defensive driving"}`))
		req.Header.Set("Authorization", "Bearer "+tokPro.AccessToken)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("create training: %d %s", rec.Code, rec.Body.String())
		}
		var created drivercompliance.Training
		_ = json.Unmarshal(rec.Body.Bytes(), &created)
		if created.TenantID != "org_pro" {
			t.Fatalf("tenant: %s", created.TenantID)
		}

		req = httptest.NewRequest(http.MethodGet, "/api/v1/drivers/seed_drv_1/training", nil)
		req.Header.Set("Authorization", "Bearer "+tokPro.AccessToken)
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("list: %d", rec.Code)
		}
		var list struct {
			Items []drivercompliance.Training `json:"items"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &list)
		for _, it := range list.Items {
			if it.ID == "dtrn_secret" {
				t.Fatal("leaked foreign training")
			}
		}
	})
}

type isolatingDispatchOps struct {
	mu        sync.Mutex
	templates map[string]map[string]dispatchops.Template
}

func (s *isolatingDispatchOps) ensure(tid string) {
	if s.templates == nil {
		s.templates = map[string]map[string]dispatchops.Template{}
	}
	if s.templates[tid] == nil {
		s.templates[tid] = map[string]dispatchops.Template{}
	}
}
func (s *isolatingDispatchOps) CreateTemplate(_ context.Context, tenantID string, in dispatchops.CreateTemplateInput) (dispatchops.Template, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensure(tenantID)
	t := dispatchops.Template{ID: ids.New("jtpl"), TenantID: tenantID, Name: in.Name, Priority: "Medium", Active: true}
	s.templates[tenantID][t.ID] = t
	return t, nil
}
func (s *isolatingDispatchOps) GetTemplate(_ context.Context, tenantID, id string) (dispatchops.Template, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensure(tenantID)
	t, ok := s.templates[tenantID][id]
	if !ok {
		return dispatchops.Template{}, apperr.NotFound("template")
	}
	return t, nil
}
func (s *isolatingDispatchOps) ListTemplates(_ context.Context, tenantID string) ([]dispatchops.Template, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensure(tenantID)
	out := make([]dispatchops.Template, 0, len(s.templates[tenantID]))
	for _, t := range s.templates[tenantID] {
		out = append(out, t)
	}
	return out, nil
}
func (s *isolatingDispatchOps) PatchTemplate(context.Context, string, string, dispatchops.PatchTemplateInput) (dispatchops.Template, error) {
	return dispatchops.Template{}, apperr.NotFound("template")
}
func (s *isolatingDispatchOps) DeleteTemplate(context.Context, string, string) error { return nil }
func (s *isolatingDispatchOps) MaterializeTemplate(context.Context, string, string, dispatchops.MaterializeInput) (dispatch.Job, error) {
	return dispatch.Job{}, nil
}
func (s *isolatingDispatchOps) CreateSchedule(context.Context, string, dispatchops.CreateScheduleInput) (dispatchops.Schedule, error) {
	return dispatchops.Schedule{}, nil
}
func (s *isolatingDispatchOps) ListSchedules(context.Context, string) ([]dispatchops.Schedule, error) {
	return nil, nil
}
func (s *isolatingDispatchOps) PatchSchedule(context.Context, string, string, dispatchops.PatchScheduleInput) (dispatchops.Schedule, error) {
	return dispatchops.Schedule{}, apperr.NotFound("schedule")
}
func (s *isolatingDispatchOps) DeleteSchedule(context.Context, string, string) error { return nil }
func (s *isolatingDispatchOps) RunDueSchedules(context.Context) (int, error)        { return 0, nil }
func (s *isolatingDispatchOps) CreateFailureReason(context.Context, string, dispatchops.CreateFailureReasonInput) (dispatchops.FailureReason, error) {
	return dispatchops.FailureReason{}, nil
}
func (s *isolatingDispatchOps) ListFailureReasons(context.Context, string) ([]dispatchops.FailureReason, error) {
	return nil, nil
}
func (s *isolatingDispatchOps) PatchFailureReason(context.Context, string, string, dispatchops.PatchFailureReasonInput) (dispatchops.FailureReason, error) {
	return dispatchops.FailureReason{}, apperr.NotFound("failure reason")
}
func (s *isolatingDispatchOps) DeleteFailureReason(context.Context, string, string) error { return nil }
func (s *isolatingDispatchOps) ValidateFailureReason(context.Context, string, string) error {
	return nil
}
func (s *isolatingDispatchOps) ImportJobsCSV(context.Context, string, string, []map[string]string) (dispatchops.ImportResult, error) {
	return dispatchops.ImportResult{}, nil
}

func TestWave3DispatchOpsEntitlement(t *testing.T) {
	jwt := auth.NewJWTManager("wave3-ops-secret", time.Hour)
	tokPro, err := jwt.Sign(auth.Principal{UserID: "user_p", TenantID: "org_pro", Email: "p@example.com", Roles: []string{"Admin"}})
	if err != nil {
		t.Fatal(err)
	}
	tokStarter, err := jwt.Sign(auth.Principal{UserID: "user_s", TenantID: "org_starter", Email: "s@example.com", Roles: []string{"Admin"}})
	if err != nil {
		t.Fatal(err)
	}
	ops := &isolatingDispatchOps{}
	ops.ensure("org_foreign")
	ops.templates["org_foreign"]["jtpl_secret"] = dispatchops.Template{ID: "jtpl_secret", TenantID: "org_foreign", Name: "Secret"}

	h := v1.NewHandler(v1.Dependencies{
		Auth: jwt,
		Membership: memMembership{roles: map[string]map[string]string{
			"user_p": {"org_pro": "Admin"},
			"user_s": {"org_starter": "Admin"},
		}},
		Billing: planBilling{planByTenant: map[string]string{
			"org_pro":     "professional",
			"org_starter": "starter",
		}},
		DispatchOps: ops,
	})

	t.Run("starter forbidden", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/dispatch/templates", nil)
		req.Header.Set("Authorization", "Bearer "+tokStarter.AccessToken)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("starter templates: %d", rec.Code)
		}
	})

	t.Run("pro create isolate", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/dispatch/templates", strings.NewReader(`{"name":"Casa retail"}`))
		req.Header.Set("Authorization", "Bearer "+tokPro.AccessToken)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
		}
		req = httptest.NewRequest(http.MethodGet, "/api/v1/dispatch/templates", nil)
		req.Header.Set("Authorization", "Bearer "+tokPro.AccessToken)
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("list: %d", rec.Code)
		}
		var list struct {
			Items []dispatchops.Template `json:"items"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &list)
		for _, it := range list.Items {
			if it.ID == "jtpl_secret" {
				t.Fatal("leaked foreign template")
			}
		}
	})
}
