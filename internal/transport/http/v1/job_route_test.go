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
	"github.com/ostoul/ostoul-api/internal/dispatch"
	"github.com/ostoul/ostoul-api/internal/routing"
	"github.com/ostoul/ostoul-api/internal/telemetry"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

type jobRouteDispatchStub struct {
	job      dispatch.Job
	blockers []dispatch.Blocker
}

func (s *jobRouteDispatchStub) GetJob(context.Context, string, string) (dispatch.Job, error) {
	return s.job, nil
}

func (s *jobRouteDispatchStub) ListJobs(context.Context, string, dispatch.ListFilter) ([]dispatch.Job, int, error) {
	return nil, 0, nil
}
func (s *jobRouteDispatchStub) ListJobsForDriver(context.Context, string, string) ([]dispatch.Job, error) {
	return nil, nil
}
func (s *jobRouteDispatchStub) CreateJob(context.Context, string, dispatch.CreateJobInput) (dispatch.Job, error) {
	return dispatch.Job{}, nil
}
func (s *jobRouteDispatchStub) UpdateJob(context.Context, string, string, dispatch.UpdateJobInput) (dispatch.Job, error) {
	return dispatch.Job{}, nil
}
func (s *jobRouteDispatchStub) AssignJob(context.Context, string, string, string, string, string) (dispatch.Job, []dispatch.Blocker, error) {
	return dispatch.Job{}, nil, nil
}
func (s *jobRouteDispatchStub) SetJobStatus(context.Context, string, string, string, string, string) (dispatch.Job, error) {
	return dispatch.Job{}, nil
}
func (s *jobRouteDispatchStub) SetJobStatusWithFailure(context.Context, string, string, string, string, string, string) (dispatch.Job, error) {
	return dispatch.Job{}, nil
}
func (s *jobRouteDispatchStub) Timeline(context.Context, string, string) ([]dispatch.Event, error) {
	return nil, nil
}
func (s *jobRouteDispatchStub) AddStop(context.Context, string, string, dispatch.StopInput) (dispatch.Stop, error) {
	return dispatch.Stop{}, nil
}
func (s *jobRouteDispatchStub) UpdateStop(context.Context, string, string, string, dispatch.StopInput) (dispatch.Stop, error) {
	return dispatch.Stop{}, nil
}
func (s *jobRouteDispatchStub) DeleteStop(context.Context, string, string, string) error { return nil }
func (s *jobRouteDispatchStub) ReorderStops(context.Context, string, string, []string) error {
	return nil
}
func (s *jobRouteDispatchStub) ArriveStop(context.Context, string, string, string, string) (dispatch.Stop, error) {
	return dispatch.Stop{}, nil
}
func (s *jobRouteDispatchStub) CompleteStop(context.Context, string, string, string, string) (dispatch.Stop, error) {
	return dispatch.Stop{}, nil
}
func (s *jobRouteDispatchStub) SkipStop(context.Context, string, string, string, string) (dispatch.Stop, error) {
	return dispatch.Stop{}, nil
}
func (s *jobRouteDispatchStub) SubmitPOD(context.Context, string, dispatch.POD) (dispatch.POD, error) {
	return dispatch.POD{}, nil
}
func (s *jobRouteDispatchStub) GetPOD(context.Context, string, string) (dispatch.POD, error) {
	return dispatch.POD{}, apperr.NotFound("pod")
}
func (s *jobRouteDispatchStub) CanAssign(context.Context, string, string, string) ([]dispatch.Blocker, error) {
	return s.blockers, nil
}
func (s *jobRouteDispatchStub) VehiclePayloadCapacity(context.Context, string, string) (float64, error) {
	return 0, nil
}
func (s *jobRouteDispatchStub) ListExceptions(context.Context, string, time.Time) ([]dispatch.ExceptionItem, error) {
	return nil, nil
}
func (s *jobRouteDispatchStub) ListDVIRTemplates(context.Context, string) ([]dispatch.DVIRTemplate, error) {
	return nil, nil
}
func (s *jobRouteDispatchStub) SubmitDVIR(context.Context, string, dispatch.DVIRSubmission) (dispatch.DVIRSubmission, error) {
	return dispatch.DVIRSubmission{}, nil
}
func (s *jobRouteDispatchStub) ListDVIRForVehicle(context.Context, string, string, int) ([]dispatch.DVIRSubmission, error) {
	return nil, nil
}
func (s *jobRouteDispatchStub) CreateFuelLog(context.Context, string, dispatch.FuelLog) (dispatch.FuelLog, error) {
	return dispatch.FuelLog{}, nil
}
func (s *jobRouteDispatchStub) ListFuelLogs(context.Context, string, string, int) ([]dispatch.FuelLog, error) {
	return nil, nil
}
func (s *jobRouteDispatchStub) GetFuelLog(context.Context, string, string) (dispatch.FuelLog, error) {
	return dispatch.FuelLog{}, apperr.NotFound("fuel")
}
func (s *jobRouteDispatchStub) HitchAsset(context.Context, string, string, string) error { return nil }
func (s *jobRouteDispatchStub) UnhitchAsset(context.Context, string, string) error      { return nil }
func (s *jobRouteDispatchStub) CreateShift(context.Context, string, dispatch.DriverShift) (dispatch.DriverShift, error) {
	return dispatch.DriverShift{}, nil
}
func (s *jobRouteDispatchStub) ListShifts(context.Context, string, string) ([]dispatch.DriverShift, error) {
	return nil, nil
}
func (s *jobRouteDispatchStub) ActiveJobsByVehicle(context.Context, string, string) ([]dispatch.Job, error) {
	return nil, nil
}
func (s *jobRouteDispatchStub) UpdateStopETA(context.Context, string, string, time.Time) error {
	return nil
}
func (s *jobRouteDispatchStub) MarkStopLate(context.Context, string, string, string) error { return nil }
func (s *jobRouteDispatchStub) SuggestArrive(context.Context, string, string, string) error {
	return nil
}
func (s *jobRouteDispatchStub) DriverIDForUser(context.Context, string) (string, error) {
	return "", apperr.NotFound("driver")
}
func (s *jobRouteDispatchStub) GetSettings(_ context.Context, tenantID string) (dispatch.TenantSettings, error) {
	return dispatch.DefaultSettings(tenantID), nil
}
func (s *jobRouteDispatchStub) PatchSettings(_ context.Context, tenantID string, _ dispatch.PatchSettingsInput) (dispatch.TenantSettings, error) {
	return dispatch.DefaultSettings(tenantID), nil
}

type jobRoutePosStub struct {
	lat, lng float64
	err      error
}

func (p *jobRoutePosStub) ListLatest(context.Context, string, int) ([]telemetry.Position, error) {
	return nil, nil
}
func (p *jobRoutePosStub) LatestForVehicle(context.Context, string, string) (telemetry.Position, error) {
	if p.err != nil {
		return telemetry.Position{}, p.err
	}
	return telemetry.Position{Lat: p.lat, Lng: p.lng}, nil
}

func authedJobRouteReq(method, path string) *http.Request {
	req := httptest.NewRequest(method, path, nil)
	ctx := auth.WithPrincipal(req.Context(), auth.Principal{
		UserID: "u1", TenantID: "t1", Roles: []string{"Admin"},
	})
	return req.WithContext(ctx)
}

func TestGetJobRoute_OSRMGeometry(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, "/route/v1/") {
			t.Errorf("path %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"code":"Ok",
			"routes":[{
				"distance":3200,
				"duration":420,
				"geometry":{"coordinates":[[-7.59,33.57],[-7.585,33.575],[-7.58,33.58]]},
				"legs":[{"distance":3200,"duration":420}]
			}]
		}`))
	}))
	defer srv.Close()

	router := routing.New(routing.Config{BaseURL: srv.URL, Timeout: time.Second})
	job := dispatch.Job{
		ID: "job_1", TenantID: "t1", VehicleID: "veh_1", Status: dispatch.StatusInProgress,
		Stops: []dispatch.Stop{
			{ID: "s1", Status: dispatch.StopPending, Lat: 33.58, Lng: -7.58},
			{ID: "s2", Status: dispatch.StopPending, Lat: 33.59, Lng: -7.57},
		},
	}
	h := NewHandler(Dependencies{
		Env:              "test",
		Dispatch:         &jobRouteDispatchStub{job: job},
		Routing:          router,
		Positions:        &jobRoutePosStub{lat: 33.57, lng: -7.59},
		JobRouteCacheTTL: time.Minute,
	})
	rec := httptest.NewRecorder()
	h.getJobRoute(rec, authedJobRouteReq(http.MethodGet, "/api/v1/jobs/job_1/route"))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var out jobRouteResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Source != "osrm" || len(out.Geometry) != 3 {
		t.Fatalf("got %+v", out)
	}
	if !out.FreeFlow {
		t.Fatal("freeFlow must be true")
	}
	if out.Options.RoutingProvider != "osrm" || out.Options.TrafficAwareAvailable {
		t.Fatalf("options %+v", out.Options)
	}
	if out.EtaSource != routing.EtaSourceOSRM {
		t.Fatalf("etaSource=%s", out.EtaSource)
	}
	if len(out.Restrictions) == 0 {
		t.Fatal("want restrictions")
	}
	if out.Geometry[0][0] != -7.59 || out.Geometry[0][1] != 33.57 {
		t.Fatalf("first coord %+v", out.Geometry[0])
	}
	if out.DistanceM != 3200 || out.DurationS != 420 {
		t.Fatalf("aggregates %+v", out)
	}
}

func TestGetJobRoute_TrafficModeUnavailable(t *testing.T) {
	job := dispatch.Job{
		ID: "job_1", TenantID: "t1",
		Stops: []dispatch.Stop{
			{ID: "s1", Status: dispatch.StopPending, Lat: 33.57, Lng: -7.59},
			{ID: "s2", Status: dispatch.StopPending, Lat: 33.58, Lng: -7.58},
		},
	}
	h := NewHandler(Dependencies{
		Env:      "test",
		Dispatch: &jobRouteDispatchStub{job: job},
	})
	rec := httptest.NewRecorder()
	h.getJobRoute(rec, authedJobRouteReq(http.MethodGet, "/api/v1/jobs/job_1/route?etaMode=traffic"))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	var out jobRouteResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if out.Options.EtaMode != "traffic" {
		t.Fatalf("etaMode %+v", out.Options)
	}
	if out.Options.TrafficAwareAvailable || out.Options.TrafficAwareReason == "" {
		t.Fatalf("traffic must be unavailable: %+v", out.Options)
	}
	if !out.FreeFlow {
		t.Fatal("must not claim live traffic via freeFlow=false")
	}
}

func TestGetJobRoute_OSRMDownEmptyGeometry(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "down", http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	router := routing.New(routing.Config{BaseURL: srv.URL, Timeout: time.Second})
	job := dispatch.Job{
		ID: "job_1", TenantID: "t1",
		Stops: []dispatch.Stop{
			{ID: "s1", Status: dispatch.StopPending, Lat: 33.57, Lng: -7.59},
			{ID: "s2", Status: dispatch.StopPending, Lat: 33.58, Lng: -7.58},
		},
	}
	h := NewHandler(Dependencies{
		Env:      "test",
		Dispatch: &jobRouteDispatchStub{job: job},
		Routing:  router,
	})
	rec := httptest.NewRecorder()
	h.getJobRoute(rec, authedJobRouteReq(http.MethodGet, "/api/v1/jobs/job_1/route"))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	var out jobRouteResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if len(out.Geometry) != 0 || out.Source != "" {
		t.Fatalf("want empty geometry, got %+v", out)
	}
}

func TestGetJobRoute_RoutingDisabled(t *testing.T) {
	job := dispatch.Job{
		ID: "job_1", TenantID: "t1",
		Stops: []dispatch.Stop{
			{ID: "s1", Status: dispatch.StopPending, Lat: 33.57, Lng: -7.59},
			{ID: "s2", Status: dispatch.StopPending, Lat: 33.58, Lng: -7.58},
		},
	}
	h := NewHandler(Dependencies{
		Env:      "test",
		Dispatch: &jobRouteDispatchStub{job: job},
	})
	rec := httptest.NewRecorder()
	h.getJobRoute(rec, authedJobRouteReq(http.MethodGet, "/api/v1/jobs/job_1/route"))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	var out jobRouteResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if len(out.Geometry) != 0 {
		t.Fatalf("want empty, got %+v", out)
	}
}
