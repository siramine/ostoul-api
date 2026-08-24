package v1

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
	"github.com/ostoul/ostoul-api/internal/dispatch"
	"github.com/ostoul/ostoul-api/internal/fieldservice"
	"github.com/ostoul/ostoul-api/internal/trackinglinks"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

type fieldServiceStub struct {
	presets []fieldservice.Preset
	board   []fieldservice.BoardItem
	created *fieldservice.CreatedJob
}

func (s *fieldServiceStub) ListPresets(context.Context, string) ([]fieldservice.Preset, error) {
	if s.presets == nil {
		return []fieldservice.Preset{}, nil
	}
	return s.presets, nil
}
func (s *fieldServiceStub) GetPreset(_ context.Context, _, id string) (fieldservice.Preset, error) {
	for _, p := range s.presets {
		if p.ID == id {
			return p, nil
		}
	}
	return fieldservice.Preset{}, apperr.NotFound("field service preset")
}
func (s *fieldServiceStub) CreatePreset(_ context.Context, tenantID string, in fieldservice.CreatePresetInput) (fieldservice.Preset, error) {
	p := fieldservice.Preset{
		ID: "fsp_1", TenantID: tenantID, Name: in.Name, Industry: in.Industry,
		Priority: "Medium", Active: true, SLAHours: in.SLAHours,
	}
	s.presets = append(s.presets, p)
	return p, nil
}
func (s *fieldServiceStub) PatchPreset(_ context.Context, _, id string, in fieldservice.PatchPresetInput) (fieldservice.Preset, error) {
	p, err := s.GetPreset(context.Background(), "", id)
	if err != nil {
		return fieldservice.Preset{}, err
	}
	if in.Name != nil {
		p.Name = *in.Name
	}
	return p, nil
}
func (s *fieldServiceStub) CreateJob(_ context.Context, tenantID string, in fieldservice.CreateJobInput) (fieldservice.CreatedJob, error) {
	out := fieldservice.CreatedJob{
		Job: dispatch.Job{
			ID: "job_1", TenantID: tenantID, Reference: in.Reference, CustomerName: in.CustomerName,
			Priority: "Medium", Status: "draft",
		},
		Ext: fieldservice.JobExt{
			JobID: "job_1", TenantID: tenantID, PresetID: in.PresetID, CustomerRef: in.CustomerRef, Priority: "Medium",
		},
	}
	s.created = &out
	return out, nil
}
func (s *fieldServiceStub) Board(context.Context, string, fieldservice.BoardOpts) ([]fieldservice.BoardItem, error) {
	if s.board == nil {
		return []fieldservice.BoardItem{}, nil
	}
	return s.board, nil
}
func (s *fieldServiceStub) GetJobExt(_ context.Context, tenantID, jobID string) (fieldservice.JobExt, error) {
	if s.created != nil && s.created.Job.ID == jobID {
		return s.created.Ext, nil
	}
	return fieldservice.JobExt{JobID: jobID, TenantID: tenantID, CustomerRef: "WO-9"}, nil
}
func (s *fieldServiceStub) CreateCustomerTrackingLink(_ context.Context, tenantID, jobID, _ string, in trackinglinks.CreateInput) (trackinglinks.Link, error) {
	def := fieldservice.CustomerTrackingDefaults("WO-9", "R1")
	label := in.Label
	if label == "" {
		label = def.Label
	}
	return trackinglinks.Link{
		ID: "trl_1", TenantID: tenantID, JobID: jobID, Label: label,
		URLPath: "/t/tok", Token: "tok", ShowPOD: true, ShowVehicleApprox: true,
	}, nil
}
func (s *fieldServiceStub) BuildProofPack(_ context.Context, _, jobID, _ string) (fieldservice.ProofPack, error) {
	return fieldservice.BuildProofPackArchive(fieldservice.ProofPackMeta{
		JobID: jobID, Reference: "R1", Status: "completed",
		PODs: []fieldservice.PODEvidence{{ID: "pod_1", StopID: "stop_1", HasPhoto: true}},
	}, map[string][]byte{"pods/pod_1/photo.jpg": []byte("img")}, fieldservice.LegacyProofPackTemplate())
}
func (s *fieldServiceStub) ListProofPackTemplates(context.Context, string) ([]fieldservice.ProofPackTemplate, error) {
	return []fieldservice.ProofPackTemplate{}, nil
}
func (s *fieldServiceStub) GetProofPackTemplate(context.Context, string, string) (fieldservice.ProofPackTemplate, error) {
	return fieldservice.ProofPackTemplate{}, apperr.NotFound("proof pack template")
}
func (s *fieldServiceStub) CreateProofPackTemplate(_ context.Context, tenantID string, in fieldservice.CreateProofPackTemplateInput) (fieldservice.ProofPackTemplate, error) {
	return fieldservice.ProofPackTemplate{ID: "ppt_1", TenantID: tenantID, Name: in.Name, Locale: "en"}, nil
}
func (s *fieldServiceStub) PatchProofPackTemplate(_ context.Context, _, id string, in fieldservice.PatchProofPackTemplateInput) (fieldservice.ProofPackTemplate, error) {
	name := id
	if in.Name != nil {
		name = *in.Name
	}
	return fieldservice.ProofPackTemplate{ID: id, Name: name, Locale: "en"}, nil
}
func (s *fieldServiceStub) DeleteProofPackTemplate(context.Context, string, string) error { return nil }
func (s *fieldServiceStub) SLAReport(_ context.Context, _ string, opts fieldservice.SLAReportOpts) (fieldservice.SLAReport, error) {
	onTime := 1
	rate := 100.0
	return fieldservice.SLAReport{
		From: opts.From, To: opts.To, JobsWithSLA: 1, OnTime: onTime, OnTimeRatePct: &rate,
		Items: []fieldservice.SLAReportRow{{
			JobID: "job_1", Reference: "R1", Status: "completed", Outcome: "on_time",
		}},
	}, nil
}
func (s *fieldServiceStub) ListDueSLABreaches(context.Context, int) ([]fieldservice.DueSLABreach, error) {
	return nil, nil
}
func (s *fieldServiceStub) ListDueSLARescues(context.Context, int) ([]fieldservice.DueSLARescue, error) {
	return nil, nil
}
func (s *fieldServiceStub) RecordSLAEvent(context.Context, string, fieldservice.RecordSLAEventInput) (fieldservice.SLAEvent, bool, error) {
	return fieldservice.SLAEvent{}, false, nil
}
func (s *fieldServiceStub) SetSLAEventAlertID(context.Context, string, string, string) error {
	return nil
}
func (s *fieldServiceStub) LookupOpenJobForRescue(context.Context, string, string) (fieldservice.DueSLARescue, bool, error) {
	return fieldservice.DueSLARescue{}, false, nil
}

type fieldServiceBilling struct {
	plan string
}

func (b fieldServiceBilling) GetSubscription(_ context.Context, tenantID string) (billing.Subscription, error) {
	return billing.Subscription{
		TenantID: tenantID, Plan: b.plan, Status: "active",
		Entitlements: billing.PlanEntitlements(b.plan),
	}, nil
}
func (b fieldServiceBilling) Require(_ context.Context, _, entitlement string) error {
	if !billing.HasEntitlement(b.plan, entitlement) {
		return billing.PlanRequired(b.plan, entitlement)
	}
	return nil
}
func (b fieldServiceBilling) CreateCheckoutSession(context.Context, string, string, string, string) (billing.CheckoutSession, error) {
	return billing.CheckoutSession{}, apperr.Unavailable("n/a")
}
func (b fieldServiceBilling) CreatePortalSession(context.Context, string, string) (billing.PortalSession, error) {
	return billing.PortalSession{}, apperr.Unavailable("n/a")
}
func (b fieldServiceBilling) HandleStripeWebhook(context.Context, []byte, string) error { return nil }
func (b fieldServiceBilling) EnsureQuota(context.Context, string, string) error         { return nil }
func (b fieldServiceBilling) SetPlan(context.Context, string, billing.PlanUpdate) (billing.Subscription, error) {
	return billing.Subscription{}, apperr.Unavailable("n/a")
}
func (b fieldServiceBilling) SetSubscriptionStatus(context.Context, string, string) (billing.Subscription, error) {
	return billing.Subscription{}, apperr.Unavailable("n/a")
}
func (b fieldServiceBilling) ProviderConfigured() bool { return false }

func authedFieldServiceReq(method, path string) *http.Request {
	req := httptest.NewRequest(method, path, nil)
	ctx := auth.WithPrincipal(req.Context(), auth.Principal{
		UserID: "u1", TenantID: "t1", Roles: []string{"Admin"},
	})
	return req.WithContext(ctx)
}

func TestListFieldServicePresets_Starter403(t *testing.T) {
	h := NewHandler(Dependencies{
		Env:          "test",
		Billing:      fieldServiceBilling{plan: "starter"},
		FieldService: &fieldServiceStub{},
	})
	rec := httptest.NewRecorder()
	h.listFieldServicePresets(rec, authedFieldServiceReq(http.MethodGet, "/api/v1/field-service/presets"))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
}

func TestListFieldServicePresets_EmptyOK(t *testing.T) {
	h := NewHandler(Dependencies{
		Env:          "test",
		Billing:      fieldServiceBilling{plan: "professional"},
		FieldService: &fieldServiceStub{presets: []fieldservice.Preset{}},
	})
	rec := httptest.NewRecorder()
	h.listFieldServicePresets(rec, authedFieldServiceReq(http.MethodGet, "/api/v1/field-service/presets"))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var out struct {
		Items []fieldservice.Preset `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Items) != 0 {
		t.Fatalf("want empty, got %+v", out.Items)
	}
}

func TestCreateFieldServicePreset_Pro(t *testing.T) {
	stub := &fieldServiceStub{}
	h := NewHandler(Dependencies{
		Env: "test", Billing: fieldServiceBilling{plan: "professional"}, FieldService: stub,
	})
	body := `{"name":"HVAC","industry":"hvac","slaHours":4}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/field-service/presets", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	ctx := auth.WithPrincipal(req.Context(), auth.Principal{UserID: "u1", TenantID: "t1", Roles: []string{"Admin"}})
	req = req.WithContext(ctx)
	rec := httptest.NewRecorder()
	h.createFieldServicePreset(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	if len(stub.presets) != 1 || stub.presets[0].Name != "HVAC" {
		t.Fatalf("preset not created: %+v", stub.presets)
	}
}

func TestCreateFieldServiceJob_Pro(t *testing.T) {
	stub := &fieldServiceStub{}
	h := NewHandler(Dependencies{
		Env: "test", Billing: fieldServiceBilling{plan: "professional"}, FieldService: stub,
	})
	body := `{"presetId":"fsp_1","customerRef":"WO-9","reference":"R1"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/field-service/jobs", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	ctx := auth.WithPrincipal(req.Context(), auth.Principal{UserID: "u1", TenantID: "t1", Roles: []string{"Admin"}})
	req = req.WithContext(ctx)
	rec := httptest.NewRecorder()
	h.createFieldServiceJob(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	if stub.created == nil || stub.created.Ext.CustomerRef != "WO-9" {
		t.Fatalf("job not created: %+v", stub.created)
	}
}

func TestFieldServiceBoard_Pro(t *testing.T) {
	due := time.Now().UTC().Add(time.Hour)
	h := NewHandler(Dependencies{
		Env:     "test",
		Billing: fieldServiceBilling{plan: "professional"},
		FieldService: &fieldServiceStub{board: []fieldservice.BoardItem{{
			JobID: "job_1", Reference: "R1", Status: "assigned", Priority: "High", SLAState: "due_soon", SLADueAt: &due,
		}}},
	})
	rec := httptest.NewRecorder()
	h.fieldServiceBoard(rec, authedFieldServiceReq(http.MethodGet, "/api/v1/field-service/board?date=2026-08-15"))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var out struct {
		Items []fieldservice.BoardItem `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Items) != 1 || out.Items[0].JobID != "job_1" {
		t.Fatalf("board %+v", out.Items)
	}
}

func TestFieldServiceBoard_Starter403(t *testing.T) {
	h := NewHandler(Dependencies{
		Env: "test", Billing: fieldServiceBilling{plan: "starter"}, FieldService: &fieldServiceStub{},
	})
	rec := httptest.NewRecorder()
	h.fieldServiceBoard(rec, authedFieldServiceReq(http.MethodGet, "/api/v1/field-service/board"))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
}

func TestFieldServiceProofPack_Pro(t *testing.T) {
	h := NewHandler(Dependencies{
		Env: "test", Billing: fieldServiceBilling{plan: "professional"}, FieldService: &fieldServiceStub{},
	})
	req := authedFieldServiceReq(http.MethodGet, "/api/v1/field-service/jobs/job_1/proof-pack")
	req.SetPathValue("id", "job_1")
	rec := httptest.NewRecorder()
	h.fieldServiceProofPack(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/zip" {
		t.Fatalf("content-type %s", ct)
	}
	if !strings.HasPrefix(rec.Body.String(), "PK") {
		t.Fatal("expected zip body")
	}
}

func TestFieldServiceProofPack_PDF(t *testing.T) {
	h := NewHandler(Dependencies{
		Env: "test", Billing: fieldServiceBilling{plan: "professional"}, FieldService: &fieldServiceStub{},
	})
	req := authedFieldServiceReq(http.MethodGet, "/api/v1/field-service/jobs/job_1/proof-pack?format=pdf")
	req.SetPathValue("id", "job_1")
	rec := httptest.NewRecorder()
	h.fieldServiceProofPack(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/pdf" {
		t.Fatalf("content-type %s", ct)
	}
	if !strings.HasPrefix(rec.Body.String(), "%PDF") {
		t.Fatal("expected pdf body")
	}
}

func TestFieldServiceProofPack_Starter403(t *testing.T) {
	h := NewHandler(Dependencies{
		Env: "test", Billing: fieldServiceBilling{plan: "starter"}, FieldService: &fieldServiceStub{},
	})
	req := authedFieldServiceReq(http.MethodGet, "/api/v1/field-service/jobs/job_1/proof-pack")
	req.SetPathValue("id", "job_1")
	rec := httptest.NewRecorder()
	h.fieldServiceProofPack(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status %d", rec.Code)
	}
}

func TestCreateFieldServiceTrackingLink_Pro(t *testing.T) {
	h := NewHandler(Dependencies{
		Env: "test", Billing: fieldServiceBilling{plan: "professional"}, FieldService: &fieldServiceStub{},
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/field-service/jobs/job_1/tracking-link", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	req.SetPathValue("id", "job_1")
	ctx := auth.WithPrincipal(req.Context(), auth.Principal{UserID: "u1", TenantID: "t1", Roles: []string{"Admin"}})
	req = req.WithContext(ctx)
	rec := httptest.NewRecorder()
	h.createFieldServiceTrackingLink(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var link trackinglinks.Link
	if err := json.Unmarshal(rec.Body.Bytes(), &link); err != nil {
		t.Fatal(err)
	}
	if link.ID == "" || link.Token == "" {
		t.Fatalf("link %+v", link)
	}
}

func TestFieldServiceSLAReport_Pro(t *testing.T) {
	h := NewHandler(Dependencies{
		Env: "test", Billing: fieldServiceBilling{plan: "professional"}, FieldService: &fieldServiceStub{},
	})
	rec := httptest.NewRecorder()
	h.fieldServiceSLAReport(rec, authedFieldServiceReq(http.MethodGet, "/api/v1/field-service/reports/sla?from=2026-08-01T00:00:00Z&to=2026-08-15T00:00:00Z"))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var out fieldservice.SLAReport
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.JobsWithSLA != 1 || len(out.Items) != 1 {
		t.Fatalf("report %+v", out)
	}
}

func TestFieldServiceSLAReport_Starter403(t *testing.T) {
	h := NewHandler(Dependencies{
		Env: "test", Billing: fieldServiceBilling{plan: "starter"}, FieldService: &fieldServiceStub{},
	})
	rec := httptest.NewRecorder()
	h.fieldServiceSLAReport(rec, authedFieldServiceReq(http.MethodGet, "/api/v1/field-service/reports/sla"))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status %d", rec.Code)
	}
}
