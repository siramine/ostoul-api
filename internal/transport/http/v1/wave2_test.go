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
	"github.com/ostoul/ostoul-api/internal/branches"
	"github.com/ostoul/ostoul-api/internal/maintenance"
	"github.com/ostoul/ostoul-api/internal/roles"
	v1 "github.com/ostoul/ostoul-api/internal/transport/http/v1"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

type isolatingBranches struct {
	byTenant map[string]map[string]branches.Branch
	members  map[string]map[string][]string // tenant -> user -> branchIDs
}

func (s *isolatingBranches) ensure(tid string) {
	if s.byTenant == nil {
		s.byTenant = map[string]map[string]branches.Branch{}
	}
	if s.byTenant[tid] == nil {
		s.byTenant[tid] = map[string]branches.Branch{}
	}
	if s.members == nil {
		s.members = map[string]map[string][]string{}
	}
	if s.members[tid] == nil {
		s.members[tid] = map[string][]string{}
	}
}

func (s *isolatingBranches) Create(_ context.Context, tenantID string, in branches.CreateInput) (branches.Branch, error) {
	s.ensure(tenantID)
	b := branches.Branch{ID: "brn_" + tenantID, TenantID: tenantID, Name: in.Name, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}
	s.byTenant[tenantID][b.ID] = b
	return b, nil
}
func (s *isolatingBranches) Get(_ context.Context, tenantID, id string) (branches.Branch, error) {
	s.ensure(tenantID)
	b, ok := s.byTenant[tenantID][id]
	if !ok {
		return branches.Branch{}, apperr.NotFound("branch")
	}
	return b, nil
}
func (s *isolatingBranches) List(_ context.Context, tenantID string, _ branches.ListFilter) ([]branches.Branch, error) {
	s.ensure(tenantID)
	out := make([]branches.Branch, 0, len(s.byTenant[tenantID]))
	for _, b := range s.byTenant[tenantID] {
		out = append(out, b)
	}
	return out, nil
}
func (s *isolatingBranches) Patch(ctx context.Context, tenantID, id string, _ branches.PatchInput) (branches.Branch, error) {
	return s.Get(ctx, tenantID, id)
}
func (s *isolatingBranches) Delete(_ context.Context, tenantID, id string) error {
	s.ensure(tenantID)
	if _, ok := s.byTenant[tenantID][id]; !ok {
		return apperr.NotFound("branch")
	}
	delete(s.byTenant[tenantID], id)
	return nil
}
func (s *isolatingBranches) ListMembers(context.Context, string, string) ([]branches.Member, error) {
	return nil, nil
}
func (s *isolatingBranches) SetMembers(_ context.Context, tenantID, branchID string, userIDs []string) ([]branches.Member, error) {
	s.ensure(tenantID)
	for _, uid := range userIDs {
		s.members[tenantID][uid] = append(s.members[tenantID][uid], branchID)
	}
	return nil, nil
}
func (s *isolatingBranches) MemberBranchIDs(_ context.Context, tenantID, userID string) ([]string, error) {
	s.ensure(tenantID)
	return s.members[tenantID][userID], nil
}

type isolatingRoles struct {
	byTenant map[string]map[string]roles.Role
}

func (s *isolatingRoles) ensure(tid string) {
	if s.byTenant == nil {
		s.byTenant = map[string]map[string]roles.Role{}
	}
	if s.byTenant[tid] == nil {
		s.byTenant[tid] = map[string]roles.Role{}
	}
}
func (s *isolatingRoles) Create(_ context.Context, tenantID string, in roles.CreateInput) (roles.Role, error) {
	s.ensure(tenantID)
	r := roles.Role{ID: "rol_" + tenantID, TenantID: tenantID, Name: in.Name, Permissions: in.Permissions, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}
	s.byTenant[tenantID][r.ID] = r
	return r, nil
}
func (s *isolatingRoles) Get(_ context.Context, tenantID, id string) (roles.Role, error) {
	s.ensure(tenantID)
	r, ok := s.byTenant[tenantID][id]
	if !ok {
		return roles.Role{}, apperr.NotFound("role")
	}
	return r, nil
}
func (s *isolatingRoles) List(_ context.Context, tenantID string, _ roles.ListFilter) ([]roles.Role, error) {
	s.ensure(tenantID)
	out := make([]roles.Role, 0)
	for _, r := range s.byTenant[tenantID] {
		out = append(out, r)
	}
	return out, nil
}
func (s *isolatingRoles) Patch(ctx context.Context, tenantID, id string, _ roles.PatchInput) (roles.Role, error) {
	return s.Get(ctx, tenantID, id)
}
func (s *isolatingRoles) Delete(_ context.Context, tenantID, id string) error {
	s.ensure(tenantID)
	if _, ok := s.byTenant[tenantID][id]; !ok {
		return apperr.NotFound("role")
	}
	delete(s.byTenant[tenantID], id)
	return nil
}
func (s *isolatingRoles) ResolvePermissions(ctx context.Context, tenantID, role string) ([]string, error) {
	r, err := s.Get(ctx, tenantID, role)
	if err != nil {
		return nil, nil
	}
	return r.Permissions, nil
}

type isolatingMaintenance struct {
	vendors map[string]map[string]maintenance.Vendor
}

func (s *isolatingMaintenance) ensure(tid string) {
	if s.vendors == nil {
		s.vendors = map[string]map[string]maintenance.Vendor{}
	}
	if s.vendors[tid] == nil {
		s.vendors[tid] = map[string]maintenance.Vendor{}
	}
}
func (s *isolatingMaintenance) CreateVendor(_ context.Context, tenantID string, in maintenance.CreateVendorInput) (maintenance.Vendor, error) {
	s.ensure(tenantID)
	v := maintenance.Vendor{ID: "vnd_" + tenantID, TenantID: tenantID, Name: in.Name, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}
	s.vendors[tenantID][v.ID] = v
	return v, nil
}
func (s *isolatingMaintenance) GetVendor(_ context.Context, tenantID, id string) (maintenance.Vendor, error) {
	s.ensure(tenantID)
	v, ok := s.vendors[tenantID][id]
	if !ok {
		return maintenance.Vendor{}, apperr.NotFound("vendor")
	}
	return v, nil
}
func (s *isolatingMaintenance) ListVendors(_ context.Context, tenantID string) ([]maintenance.Vendor, error) {
	s.ensure(tenantID)
	out := make([]maintenance.Vendor, 0)
	for _, v := range s.vendors[tenantID] {
		out = append(out, v)
	}
	return out, nil
}
func (s *isolatingMaintenance) PatchVendor(ctx context.Context, tenantID, id string, _ maintenance.PatchVendorInput) (maintenance.Vendor, error) {
	return s.GetVendor(ctx, tenantID, id)
}
func (s *isolatingMaintenance) DeleteVendor(_ context.Context, tenantID, id string) error {
	s.ensure(tenantID)
	delete(s.vendors[tenantID], id)
	return nil
}
func (s *isolatingMaintenance) CreateTemplate(context.Context, string, maintenance.CreateTemplateInput) (maintenance.Template, error) {
	return maintenance.Template{}, nil
}
func (s *isolatingMaintenance) GetTemplate(context.Context, string, string) (maintenance.Template, error) {
	return maintenance.Template{}, apperr.NotFound("template")
}
func (s *isolatingMaintenance) ListTemplates(context.Context, string) ([]maintenance.Template, error) {
	return nil, nil
}
func (s *isolatingMaintenance) PatchTemplate(context.Context, string, string, maintenance.PatchTemplateInput) (maintenance.Template, error) {
	return maintenance.Template{}, apperr.NotFound("template")
}
func (s *isolatingMaintenance) DeleteTemplate(context.Context, string, string) error {
	return apperr.NotFound("template")
}
func (s *isolatingMaintenance) MaterializeTemplate(context.Context, string, string, maintenance.MaterializeInput) (maintenance.MaterializedWO, error) {
	return maintenance.MaterializedWO{}, nil
}
func (s *isolatingMaintenance) CreateHourSchedule(context.Context, string, maintenance.CreateHourScheduleInput) (maintenance.HourSchedule, error) {
	return maintenance.HourSchedule{}, nil
}
func (s *isolatingMaintenance) GetHourSchedule(context.Context, string, string) (maintenance.HourSchedule, error) {
	return maintenance.HourSchedule{}, apperr.NotFound("hour schedule")
}
func (s *isolatingMaintenance) ListHourSchedules(context.Context, string, string) ([]maintenance.HourSchedule, error) {
	return nil, nil
}
func (s *isolatingMaintenance) PatchHourSchedule(context.Context, string, string, maintenance.PatchHourScheduleInput) (maintenance.HourSchedule, error) {
	return maintenance.HourSchedule{}, apperr.NotFound("hour schedule")
}
func (s *isolatingMaintenance) DeleteHourSchedule(context.Context, string, string) error {
	return apperr.NotFound("hour schedule")
}
func (s *isolatingMaintenance) EvaluateHourThresholds(context.Context, string, string, float64) ([]maintenance.HourThresholdResult, error) {
	return nil, nil
}
func (s *isolatingMaintenance) TenantHasMaintenanceDepth(context.Context, string) (bool, error) {
	return true, nil
}
func (s *isolatingMaintenance) ListLines(context.Context, string, string) ([]maintenance.Line, error) {
	return nil, nil
}
func (s *isolatingMaintenance) AddLine(context.Context, string, string, maintenance.CreateLineInput) (maintenance.Line, error) {
	return maintenance.Line{}, nil
}
func (s *isolatingMaintenance) DeleteLine(context.Context, string, string, string) error { return nil }
func (s *isolatingMaintenance) SubmitApproval(context.Context, string, string) (maintenance.WorkOrderDepth, error) {
	return maintenance.WorkOrderDepth{}, nil
}
func (s *isolatingMaintenance) Approve(context.Context, string, string) (maintenance.WorkOrderDepth, error) {
	return maintenance.WorkOrderDepth{}, nil
}
func (s *isolatingMaintenance) Reject(context.Context, string, string) (maintenance.WorkOrderDepth, error) {
	return maintenance.WorkOrderDepth{}, nil
}
func (s *isolatingMaintenance) ListAttachments(context.Context, string, string) ([]maintenance.Attachment, error) {
	return nil, nil
}
func (s *isolatingMaintenance) AddAttachment(context.Context, string, string, maintenance.CreateAttachmentInput) (maintenance.Attachment, error) {
	return maintenance.Attachment{}, nil
}
func (s *isolatingMaintenance) CreateDocType(context.Context, string, maintenance.CreateDocTypeInput) (maintenance.DocType, error) {
	return maintenance.DocType{}, nil
}
func (s *isolatingMaintenance) ListDocTypes(context.Context, string) ([]maintenance.DocType, error) {
	return nil, nil
}
func (s *isolatingMaintenance) PatchDocType(context.Context, string, string, maintenance.PatchDocTypeInput) (maintenance.DocType, error) {
	return maintenance.DocType{}, nil
}
func (s *isolatingMaintenance) DeleteDocType(context.Context, string, string) error { return nil }
func (s *isolatingMaintenance) VerifyComplianceDoc(context.Context, string, string, string, string) error {
	return nil
}
func (s *isolatingMaintenance) GetReminderSettings(_ context.Context, tenantID string) (maintenance.ReminderSettings, error) {
	return maintenance.ReminderSettings{TenantID: tenantID, DaysBefore: 7, Recipients: []string{}, Active: true}, nil
}
func (s *isolatingMaintenance) PatchReminderSettings(ctx context.Context, tenantID string, _ maintenance.PatchReminderInput) (maintenance.ReminderSettings, error) {
	return s.GetReminderSettings(ctx, tenantID)
}
func (s *isolatingMaintenance) RunDueReminders(context.Context) (int, error) { return 0, nil }
func (s *isolatingMaintenance) GetWorkOrderDepth(context.Context, string, string) (maintenance.WorkOrderDepth, error) {
	return maintenance.WorkOrderDepth{}, nil
}
func (s *isolatingMaintenance) SetWorkOrderVendor(context.Context, string, string, string) error {
	return nil
}
func (s *isolatingMaintenance) ListPMDue(_ context.Context, tenantID string) (maintenance.PMDueResult, error) {
	return maintenance.PMDueResult{DaysBefore: maintenance.DefaultPMDueDaysBefore(), Items: []maintenance.PMDueItem{}}, nil
}
func (s *isolatingMaintenance) ListVehicleServiceHistory(context.Context, string, string) (maintenance.VehicleServiceHistory, error) {
	return maintenance.VehicleServiceHistory{}, nil
}
func (s *isolatingMaintenance) MonthlyCostRollup(context.Context, string, time.Time, time.Time) (maintenance.CostMonthlyRollup, error) {
	return maintenance.CostMonthlyRollup{}, nil
}
func (s *isolatingMaintenance) ListFaultTriage(context.Context, string, maintenance.FaultTriageFilter) (maintenance.FaultTriageResult, error) {
	return maintenance.FaultTriageResult{Summary: maintenance.FaultTriageSummary{ByRisk: map[string]int{}}, Items: []maintenance.FaultTriageItem{}}, nil
}
func (s *isolatingMaintenance) CreateFaultWorkOrder(context.Context, string, maintenance.CreateFaultWorkOrderInput) (maintenance.FaultWorkOrderResult, error) {
	return maintenance.FaultWorkOrderResult{}, nil
}

func TestWave2EntitlementAndIsolation(t *testing.T) {
	jwt := auth.NewJWTManager("wave2-secret", time.Hour)
	tokPro, err := jwt.Sign(auth.Principal{UserID: "user_p", TenantID: "org_pro", Email: "p@example.com", Roles: []string{"Admin"}})
	if err != nil {
		t.Fatal(err)
	}
	tokEnt, err := jwt.Sign(auth.Principal{UserID: "user_e", TenantID: "org_ent", Email: "e@example.com", Roles: []string{"Admin"}})
	if err != nil {
		t.Fatal(err)
	}
	tokStarter, err := jwt.Sign(auth.Principal{UserID: "user_s", TenantID: "org_starter", Email: "s@example.com", Roles: []string{"Admin"}})
	if err != nil {
		t.Fatal(err)
	}

	br := &isolatingBranches{}
	br.ensure("org_foreign")
	br.byTenant["org_foreign"]["brn_secret"] = branches.Branch{ID: "brn_secret", TenantID: "org_foreign", Name: "Secret"}

	rl := &isolatingRoles{}
	mt := &isolatingMaintenance{}
	mt.ensure("org_foreign")
	mt.vendors["org_foreign"]["vnd_secret"] = maintenance.Vendor{ID: "vnd_secret", TenantID: "org_foreign", Name: "Secret"}

	h := v1.NewHandler(v1.Dependencies{
		Auth: jwt,
		Membership: memMembership{roles: map[string]map[string]string{
			"user_p": {"org_pro": "Admin"},
			"user_e": {"org_ent": "Admin"},
			"user_s": {"org_starter": "Admin"},
		}},
		Billing: planBilling{planByTenant: map[string]string{
			"org_pro":     "professional",
			"org_ent":     "enterprise",
			"org_starter": "starter",
		}},
		Branches:    br,
		Roles:       rl,
		Maintenance: mt,
	})

	t.Run("branches requires enterprise", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/branches", nil)
		req.Header.Set("Authorization", "Bearer "+tokPro.AccessToken)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("pro branches: %d", rec.Code)
		}
	})

	t.Run("branches create and isolate", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/branches", strings.NewReader(`{"name":"Casablanca Depot"}`))
		req.Header.Set("Authorization", "Bearer "+tokEnt.AccessToken)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("create branch: %d %s", rec.Code, rec.Body.String())
		}
		var created branches.Branch
		_ = json.Unmarshal(rec.Body.Bytes(), &created)

		req = httptest.NewRequest(http.MethodGet, "/api/v1/branches/"+created.ID, nil)
		req.Header.Set("Authorization", "Bearer "+tokEnt.AccessToken)
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("get own: %d", rec.Code)
		}

		req = httptest.NewRequest(http.MethodGet, "/api/v1/branches/brn_secret", nil)
		req.Header.Set("Authorization", "Bearer "+tokEnt.AccessToken)
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("foreign branch: %d", rec.Code)
		}
	})

	t.Run("roles requires enterprise", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/roles", nil)
		req.Header.Set("Authorization", "Bearer "+tokStarter.AccessToken)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("starter roles: %d", rec.Code)
		}
	})

	t.Run("roles create", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/roles", strings.NewReader(`{"name":"Yard Lead","permissions":["vehicles.read","vehicles.write"]}`))
		req.Header.Set("Authorization", "Bearer "+tokEnt.AccessToken)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("create role: %d %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("maintenance vendors pro ok isolate", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/maintenance/vendors", strings.NewReader(`{"name":"Atlas Garage"}`))
		req.Header.Set("Authorization", "Bearer "+tokPro.AccessToken)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("create vendor: %d %s", rec.Code, rec.Body.String())
		}

		req = httptest.NewRequest(http.MethodGet, "/api/v1/maintenance/vendors", nil)
		req.Header.Set("Authorization", "Bearer "+tokPro.AccessToken)
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("list vendors: %d", rec.Code)
		}
		var list struct {
			Items []maintenance.Vendor `json:"items"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &list)
		for _, it := range list.Items {
			if it.ID == "vnd_secret" {
				t.Fatal("leaked foreign vendor")
			}
		}
	})
}
