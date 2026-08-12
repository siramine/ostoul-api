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
	"github.com/ostoul/ostoul-api/internal/compliancefiling"
	"github.com/ostoul/ostoul-api/internal/exports"
	v1 "github.com/ostoul/ostoul-api/internal/transport/http/v1"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

type memExports struct {
	mu   sync.Mutex
	jobs map[string]exports.Job
	blob map[string][]byte
}

func (m *memExports) ensure() {
	if m.jobs == nil {
		m.jobs = map[string]exports.Job{}
	}
	if m.blob == nil {
		m.blob = map[string][]byte{}
	}
}

func (m *memExports) Create(_ context.Context, j exports.Job) (exports.Job, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure()
	if j.ID == "" {
		j.ID = ids.New("exp")
	}
	j.CreatedAt = time.Now().UTC().Format(time.RFC3339)
	m.jobs[j.ID] = j
	return j, nil
}
func (m *memExports) Get(_ context.Context, tenantID, id string) (exports.Job, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure()
	j, ok := m.jobs[id]
	if !ok || j.TenantID != tenantID {
		return exports.Job{}, apperr.NotFound("export")
	}
	return j, nil
}
func (m *memExports) GetContent(_ context.Context, tenantID, id string) (string, []byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure()
	j, ok := m.jobs[id]
	if !ok || j.TenantID != tenantID || j.Status != "ready" {
		return "", nil, apperr.NotFound("export file")
	}
	return j.FileName, m.blob[id], nil
}
func (m *memExports) ClaimQueued(context.Context, int) ([]exports.Job, error) { return nil, nil }
func (m *memExports) MarkRunning(context.Context, string) error               { return nil }
func (m *memExports) MarkReady(_ context.Context, id, fileName string, content []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure()
	j, ok := m.jobs[id]
	if !ok {
		return apperr.NotFound("export")
	}
	j.Status = "ready"
	j.FileName = fileName
	m.jobs[id] = j
	m.blob[id] = content
	return nil
}
func (m *memExports) MarkFailed(_ context.Context, id, errMsg string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure()
	j, ok := m.jobs[id]
	if !ok {
		return apperr.NotFound("export")
	}
	j.Status = "failed"
	j.Error = errMsg
	m.jobs[id] = j
	return nil
}

type memFilings struct {
	mu       sync.Mutex
	byTenant map[string]map[string]compliancefiling.Filing
	exports  *memExports
}

func (s *memFilings) ensure(tid string) {
	if s.byTenant == nil {
		s.byTenant = map[string]map[string]compliancefiling.Filing{}
	}
	if s.byTenant[tid] == nil {
		s.byTenant[tid] = map[string]compliancefiling.Filing{}
	}
}

func (s *memFilings) Create(_ context.Context, tenantID string, in compliancefiling.CreateInput) (compliancefiling.Filing, error) {
	in, err := compliancefiling.NormalizeCreate(in)
	if err != nil {
		return compliancefiling.Filing{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensure(tenantID)
	now := time.Now().UTC().Format(time.RFC3339)
	f := compliancefiling.Filing{
		ID: ids.New("cfl"), TenantID: tenantID,
		PeriodStart: in.PeriodStart, PeriodEnd: in.PeriodEnd,
		Status: compliancefiling.StatusDraft, Notes: in.Notes,
		CreatedAt: now, UpdatedAt: now,
	}
	s.byTenant[tenantID][f.ID] = f
	return f, nil
}

func (s *memFilings) List(_ context.Context, tenantID string) ([]compliancefiling.Filing, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensure(tenantID)
	out := make([]compliancefiling.Filing, 0, len(s.byTenant[tenantID]))
	for _, f := range s.byTenant[tenantID] {
		out = append(out, f)
	}
	return out, nil
}

func (s *memFilings) Get(_ context.Context, tenantID, id string) (compliancefiling.Filing, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensure(tenantID)
	f, ok := s.byTenant[tenantID][id]
	if !ok {
		return compliancefiling.Filing{}, apperr.NotFound("compliance filing")
	}
	return f, nil
}

func (s *memFilings) Package(ctx context.Context, tenantID, id string) (compliancefiling.Filing, error) {
	s.mu.Lock()
	f, ok := s.byTenant[tenantID][id]
	if !ok {
		s.mu.Unlock()
		return compliancefiling.Filing{}, apperr.NotFound("compliance filing")
	}
	if !compliancefiling.CanPackage(f.Status) {
		s.mu.Unlock()
		return compliancefiling.Filing{}, apperr.Conflict("filing cannot be packaged from status " + f.Status)
	}
	s.mu.Unlock()
	job, err := s.exports.Create(ctx, exports.Job{TenantID: tenantID, Resource: "ifta", Format: "csv", Status: "queued"})
	if err != nil {
		return compliancefiling.Filing{}, err
	}
	_ = s.exports.MarkReady(ctx, job.ID, "ifta-package.csv", []byte("id,plate\n1,ABC\n"))
	s.mu.Lock()
	defer s.mu.Unlock()
	f = s.byTenant[tenantID][id]
	f.Status = compliancefiling.StatusPackaged
	f.ExportArtifactID = job.ID
	f.DownloadURL = "/api/v1/compliance/filings/" + f.ID + "/download"
	f.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	s.byTenant[tenantID][id] = f
	return f, nil
}

func (s *memFilings) Submit(_ context.Context, tenantID, id string, in compliancefiling.SubmitInput) (compliancefiling.Filing, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, ok := s.byTenant[tenantID][id]
	if !ok {
		return compliancefiling.Filing{}, apperr.NotFound("compliance filing")
	}
	if !compliancefiling.CanSubmit(f.Status) {
		return compliancefiling.Filing{}, apperr.Conflict("filing cannot be submitted from status " + f.Status)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	f.Status = compliancefiling.StatusSubmitted
	f.SubmittedAt = now
	f.ExternalRef = strings.TrimSpace(in.ExternalRef)
	if strings.TrimSpace(in.Notes) != "" {
		f.Notes = strings.TrimSpace(in.Notes)
	}
	f.UpdatedAt = now
	s.byTenant[tenantID][id] = f
	return f, nil
}

func (s *memFilings) Archive(_ context.Context, tenantID, id string) (compliancefiling.Filing, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, ok := s.byTenant[tenantID][id]
	if !ok {
		return compliancefiling.Filing{}, apperr.NotFound("compliance filing")
	}
	if !compliancefiling.CanArchive(f.Status) {
		return compliancefiling.Filing{}, apperr.Conflict("filing cannot be archived from status " + f.Status)
	}
	f.Status = compliancefiling.StatusArchived
	f.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	s.byTenant[tenantID][id] = f
	return f, nil
}

func (s *memFilings) Download(ctx context.Context, tenantID, id string) (string, []byte, error) {
	f, err := s.Get(ctx, tenantID, id)
	if err != nil {
		return "", nil, err
	}
	if f.ExportArtifactID == "" {
		return "", nil, apperr.NotFound("export artifact")
	}
	return s.exports.GetContent(ctx, tenantID, f.ExportArtifactID)
}

func TestComplianceFilingsWorkflow(t *testing.T) {
	jwt := auth.NewJWTManager("filings-secret", time.Hour)
	tokA, err := jwt.Sign(auth.Principal{UserID: "user_a", TenantID: "org_a", Email: "a@example.com", Roles: []string{"Manager"}})
	if err != nil {
		t.Fatal(err)
	}
	tokB, err := jwt.Sign(auth.Principal{UserID: "user_b", TenantID: "org_b", Email: "b@example.com", Roles: []string{"Manager"}})
	if err != nil {
		t.Fatal(err)
	}
	membership := memMembership{roles: map[string]map[string]string{
		"user_a": {"org_a": "Manager"},
		"user_b": {"org_b": "Manager"},
	}}
	ex := &memExports{}
	svc := &memFilings{exports: ex}
	svc.ensure("org_b")
	svc.byTenant["org_b"]["cfl_secret"] = compliancefiling.Filing{
		ID: "cfl_secret", TenantID: "org_b", Status: compliancefiling.StatusDraft,
		PeriodStart: "2026-01-01", PeriodEnd: "2026-03-31",
	}

	h := v1.NewHandler(v1.Dependencies{
		Auth: jwt, Membership: membership,
		ComplianceFilings: svc,
		Exports:           ex,
	})

	createBody := `{"periodStart":"2026-04-01","periodEnd":"2026-06-30","notes":"Q2"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/compliance/filings", strings.NewReader(createBody))
	req.Header.Set("Authorization", "Bearer "+tokA.AccessToken)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	var created compliancefiling.Filing
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.Status != compliancefiling.StatusDraft {
		t.Fatalf("expected draft, got %s", created.Status)
	}

	req = httptest.NewRequest(http.MethodPost, "/api/v1/compliance/filings/"+created.ID+"/package", nil)
	req.Header.Set("Authorization", "Bearer "+tokA.AccessToken)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("package: %d %s", rec.Code, rec.Body.String())
	}
	var packaged compliancefiling.Filing
	_ = json.Unmarshal(rec.Body.Bytes(), &packaged)
	if packaged.Status != compliancefiling.StatusPackaged || packaged.ExportArtifactID == "" {
		t.Fatalf("expected packaged with artifact, got %+v", packaged)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/v1/compliance/filings/"+created.ID+"/download", nil)
	req.Header.Set("Authorization", "Bearer "+tokA.AccessToken)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !bytes.Contains(rec.Body.Bytes(), []byte("plate")) {
		t.Fatalf("download: %d %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodPost, "/api/v1/compliance/filings/"+created.ID+"/submit",
		strings.NewReader(`{"externalRef":"AUTH-99","notes":"mailed"}`))
	req.Header.Set("Authorization", "Bearer "+tokA.AccessToken)
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("submit: %d %s", rec.Code, rec.Body.String())
	}
	var submitted compliancefiling.Filing
	_ = json.Unmarshal(rec.Body.Bytes(), &submitted)
	if submitted.Status != compliancefiling.StatusSubmitted || submitted.ExternalRef != "AUTH-99" {
		t.Fatalf("submit result %+v", submitted)
	}

	req = httptest.NewRequest(http.MethodPost, "/api/v1/compliance/filings/"+created.ID+"/archive", nil)
	req.Header.Set("Authorization", "Bearer "+tokA.AccessToken)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("archive: %d %s", rec.Code, rec.Body.String())
	}

	// Tenant isolation: org_a cannot see org_b secret filing by packaging it.
	req = httptest.NewRequest(http.MethodPost, "/api/v1/compliance/filings/cfl_secret/package", nil)
	req.Header.Set("Authorization", "Bearer "+tokA.AccessToken)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for foreign filing, got %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/v1/compliance/filings", nil)
	req.Header.Set("Authorization", "Bearer "+tokB.AccessToken)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("list b: %d", rec.Code)
	}
	var list struct {
		Items []compliancefiling.Filing `json:"items"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	for _, item := range list.Items {
		if item.TenantID != "org_b" {
			t.Fatalf("leaked filing %+v", item)
		}
	}
}
