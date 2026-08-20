package v1_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/dispatch"
	v1 "github.com/ostoul/ostoul-api/internal/transport/http/v1"
)

type memIdempotency struct {
	mu   sync.Mutex
	seen map[string]struct{}
}

func (m *memIdempotency) Claim(_ context.Context, consumer, key string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.seen == nil {
		m.seen = map[string]struct{}{}
	}
	k := consumer + "\x00" + key
	if _, ok := m.seen[k]; ok {
		return false, nil
	}
	m.seen[k] = struct{}{}
	return true, nil
}

type stubDispatchDVIR struct {
	submitCalls int
}

func (s *stubDispatchDVIR) ListJobs(context.Context, string, dispatch.ListFilter) ([]dispatch.Job, int, error) {
	return nil, 0, nil
}
func (s *stubDispatchDVIR) ListJobsForDriver(context.Context, string, string) ([]dispatch.Job, error) {
	return nil, nil
}
func (s *stubDispatchDVIR) GetJob(context.Context, string, string) (dispatch.Job, error) {
	return dispatch.Job{}, nil
}
func (s *stubDispatchDVIR) CreateJob(context.Context, string, dispatch.CreateJobInput) (dispatch.Job, error) {
	return dispatch.Job{}, nil
}
func (s *stubDispatchDVIR) UpdateJob(context.Context, string, string, dispatch.UpdateJobInput) (dispatch.Job, error) {
	return dispatch.Job{}, nil
}
func (s *stubDispatchDVIR) AssignJob(context.Context, string, string, string, string, string) (dispatch.Job, []dispatch.Blocker, error) {
	return dispatch.Job{}, nil, nil
}
func (s *stubDispatchDVIR) SetJobStatus(context.Context, string, string, string, string, string) (dispatch.Job, error) {
	return dispatch.Job{}, nil
}
func (s *stubDispatchDVIR) SetJobStatusWithFailure(context.Context, string, string, string, string, string, string) (dispatch.Job, error) {
	return dispatch.Job{}, nil
}
func (s *stubDispatchDVIR) Timeline(context.Context, string, string) ([]dispatch.Event, error) {
	return nil, nil
}
func (s *stubDispatchDVIR) AddStop(context.Context, string, string, dispatch.StopInput) (dispatch.Stop, error) {
	return dispatch.Stop{}, nil
}
func (s *stubDispatchDVIR) UpdateStop(context.Context, string, string, string, dispatch.StopInput) (dispatch.Stop, error) {
	return dispatch.Stop{}, nil
}
func (s *stubDispatchDVIR) DeleteStop(context.Context, string, string, string) error { return nil }
func (s *stubDispatchDVIR) ReorderStops(context.Context, string, string, []string) error {
	return nil
}
func (s *stubDispatchDVIR) ArriveStop(context.Context, string, string, string, string) (dispatch.Stop, error) {
	return dispatch.Stop{}, nil
}
func (s *stubDispatchDVIR) CompleteStop(context.Context, string, string, string, string) (dispatch.Stop, error) {
	return dispatch.Stop{}, nil
}
func (s *stubDispatchDVIR) SkipStop(context.Context, string, string, string, string) (dispatch.Stop, error) {
	return dispatch.Stop{}, nil
}
func (s *stubDispatchDVIR) SubmitPOD(context.Context, string, dispatch.POD) (dispatch.POD, error) {
	return dispatch.POD{}, nil
}
func (s *stubDispatchDVIR) GetPOD(context.Context, string, string) (dispatch.POD, error) {
	return dispatch.POD{}, nil
}
func (s *stubDispatchDVIR) CanAssign(context.Context, string, string, string) ([]dispatch.Blocker, error) {
	return nil, nil
}
func (s *stubDispatchDVIR) VehiclePayloadCapacity(context.Context, string, string) (float64, error) {
	return 0, nil
}
func (s *stubDispatchDVIR) ListExceptions(context.Context, string, time.Time) ([]dispatch.ExceptionItem, error) {
	return nil, nil
}
func (s *stubDispatchDVIR) ListDVIRTemplates(context.Context, string) ([]dispatch.DVIRTemplate, error) {
	return nil, nil
}
func (s *stubDispatchDVIR) SubmitDVIR(_ context.Context, tenantID string, sub dispatch.DVIRSubmission) (dispatch.DVIRSubmission, error) {
	s.submitCalls++
	sub.ID = "dvir_test_1"
	sub.TenantID = tenantID
	if sub.SubmittedAt.IsZero() {
		sub.SubmittedAt = time.Now().UTC()
	}
	return sub, nil
}
func (s *stubDispatchDVIR) ListDVIRForVehicle(context.Context, string, string, int) ([]dispatch.DVIRSubmission, error) {
	return nil, nil
}
func (s *stubDispatchDVIR) CreateFuelLog(context.Context, string, dispatch.FuelLog) (dispatch.FuelLog, error) {
	return dispatch.FuelLog{}, nil
}
func (s *stubDispatchDVIR) ListFuelLogs(context.Context, string, string, int) ([]dispatch.FuelLog, error) {
	return nil, nil
}
func (s *stubDispatchDVIR) GetFuelLog(context.Context, string, string) (dispatch.FuelLog, error) {
	return dispatch.FuelLog{}, nil
}
func (s *stubDispatchDVIR) HitchAsset(context.Context, string, string, string) error  { return nil }
func (s *stubDispatchDVIR) UnhitchAsset(context.Context, string, string) error        { return nil }
func (s *stubDispatchDVIR) CreateShift(context.Context, string, dispatch.DriverShift) (dispatch.DriverShift, error) {
	return dispatch.DriverShift{}, nil
}
func (s *stubDispatchDVIR) ListShifts(context.Context, string, string) ([]dispatch.DriverShift, error) {
	return nil, nil
}
func (s *stubDispatchDVIR) ActiveJobsByVehicle(context.Context, string, string) ([]dispatch.Job, error) {
	return nil, nil
}
func (s *stubDispatchDVIR) UpdateStopETA(context.Context, string, string, time.Time) error {
	return nil
}
func (s *stubDispatchDVIR) MarkStopLate(context.Context, string, string, string) error { return nil }
func (s *stubDispatchDVIR) SuggestArrive(context.Context, string, string, string) error {
	return nil
}
func (s *stubDispatchDVIR) DriverIDForUser(context.Context, string) (string, error) {
	return "drv_1", nil
}
func (s *stubDispatchDVIR) GetSettings(_ context.Context, tenantID string) (dispatch.TenantSettings, error) {
	return dispatch.DefaultSettings(tenantID), nil
}
func (s *stubDispatchDVIR) PatchSettings(_ context.Context, tenantID string, _ dispatch.PatchSettingsInput) (dispatch.TenantSettings, error) {
	return dispatch.DefaultSettings(tenantID), nil
}

func TestSubmitDVIRIdempotencyKey(t *testing.T) {
	jwt := auth.NewJWTManager("dvir-idem-secret", time.Hour)
	tok, err := jwt.Sign(auth.Principal{
		UserID: "usr_d", TenantID: "org_a", Email: "d@example.com", Roles: []string{auth.RoleDriver},
	})
	if err != nil {
		t.Fatal(err)
	}
	disp := &stubDispatchDVIR{}
	idem := &memIdempotency{}
	h := v1.NewHandler(v1.Dependencies{
		Auth:        jwt,
		Dispatch:    disp,
		Idempotency: idem,
	})

	body := `{"vehicleId":"veh_1","status":"passed"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/dvir", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+tok.AccessToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "dvir-offline-1")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("first submit status %d body %s", rec.Code, rec.Body.String())
	}
	if disp.submitCalls != 1 {
		t.Fatalf("submitCalls=%d want 1", disp.submitCalls)
	}

	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/dvir", strings.NewReader(body))
	req2.Header.Set("Authorization", "Bearer "+tok.AccessToken)
	req2.Header.Set("Content-Type", "application/json")
	req2.Header.Set("Idempotency-Key", "dvir-offline-1")
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusConflict {
		t.Fatalf("replay status %d body %s", rec2.Code, rec2.Body.String())
	}
	if disp.submitCalls != 1 {
		t.Fatalf("after replay submitCalls=%d want 1", disp.submitCalls)
	}
	if !strings.Contains(rec2.Body.String(), "idempotency_conflict") {
		t.Fatalf("expected idempotency_conflict in body %s", rec2.Body.String())
	}
}
