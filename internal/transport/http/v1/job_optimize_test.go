package v1

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/dispatch"
	"github.com/ostoul/ostoul-api/internal/routing"
)

type optTableStub struct {
	enabled bool
	table   *routing.TableResult
	err     error
	calls   int
}

func (s *optTableStub) Enabled() bool { return s.enabled }

func (s *optTableStub) Route(context.Context, string, []routing.LatLng, routing.RouteOpts) (*routing.RouteResult, error) {
	return nil, routing.ErrDisabled
}

func (s *optTableStub) Match(context.Context, string, []routing.LatLng, routing.MatchOpts) (*routing.MatchResult, error) {
	return nil, routing.ErrDisabled
}

func (s *optTableStub) Table(_ context.Context, _ string, pts []routing.LatLng) (*routing.TableResult, error) {
	s.calls++
	if s.err != nil {
		return nil, s.err
	}
	if s.table != nil {
		return s.table, nil
	}
	n := len(pts)
	dur := make([][]float64, n)
	dist := make([][]float64, n)
	for i := 0; i < n; i++ {
		dur[i] = make([]float64, n)
		dist[i] = make([]float64, n)
		for j := 0; j < n; j++ {
			if i == j {
				continue
			}
			dur[i][j] = 10
			dist[i][j] = 100
		}
	}
	return &routing.TableResult{Durations: dur, Distances: dist, Code: "Ok"}, nil
}

func (s *optTableStub) Healthy(context.Context) bool { return s.enabled }

type optDispatchStub struct {
	jobRouteDispatchStub
	reordered []string
}

func (s *optDispatchStub) ReorderStops(_ context.Context, _, _ string, stopIDs []string) error {
	s.reordered = append([]string{}, stopIDs...)
	// Reflect new seq in stub job for apply response.
	byID := make(map[string]dispatch.Stop, len(s.job.Stops))
	for _, st := range s.job.Stops {
		byID[st.ID] = st
	}
	next := make([]dispatch.Stop, 0, len(stopIDs))
	for i, id := range stopIDs {
		st := byID[id]
		st.Seq = i
		next = append(next, st)
	}
	s.job.Stops = next
	return nil
}

func authedOptimizeReq(method, path string, body string) *http.Request {
	var r *http.Request
	if body != "" {
		r = httptest.NewRequest(method, path, bytes.NewBufferString(body))
		r.Header.Set("Content-Type", "application/json")
	} else {
		r = httptest.NewRequest(method, path, nil)
	}
	ctx := auth.WithPrincipal(r.Context(), auth.Principal{
		UserID: "u1", TenantID: "t1", Roles: []string{"Admin"},
	})
	return r.WithContext(ctx)
}

func TestOptimizeJob_CrossedStopsSuggestsShorter(t *testing.T) {
	// Stops A,B,C with crossed current order A-B-C; matrix favors A-C-B.
	// No vehicle origin → free open path on 3 stops.
	dur := [][]float64{
		{0, 40, 15}, // A→
		{40, 0, 12}, // B→
		{15, 12, 0}, // C→
	}
	dist := [][]float64{
		{0, 400, 150},
		{400, 0, 120},
		{150, 120, 0},
	}
	router := &optTableStub{
		enabled: true,
		table:   &routing.TableResult{Durations: dur, Distances: dist, Code: "Ok"},
	}
	job := dispatch.Job{
		ID: "job_1", TenantID: "t1", Status: dispatch.StatusAssigned,
		Stops: []dispatch.Stop{
			{ID: "sA", Status: dispatch.StopPending, Lat: 33.57, Lng: -7.59, Seq: 0},
			{ID: "sB", Status: dispatch.StopPending, Lat: 33.58, Lng: -7.50, Seq: 1},
			{ID: "sC", Status: dispatch.StopPending, Lat: 33.575, Lng: -7.58, Seq: 2},
		},
	}
	h := NewHandler(Dependencies{
		Env:      "test",
		Dispatch: &optDispatchStub{jobRouteDispatchStub: jobRouteDispatchStub{job: job}},
		Routing:  router,
	})
	rec := httptest.NewRecorder()
	h.optimizeJobStops(rec, authedOptimizeReq(http.MethodPost, "/api/v1/jobs/job_1/optimize", "{}"))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var out jobOptimizeResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Savings.DurationS <= 0 {
		t.Fatalf("want positive duration savings, got %+v", out)
	}
	if len(out.SuggestedStopIds) != 3 {
		t.Fatalf("ids %+v", out.SuggestedStopIds)
	}
	// Best open tour among 3 with matrix above starts at A then C then B.
	if out.SuggestedStopIds[0] != "sA" || out.SuggestedStopIds[1] != "sC" || out.SuggestedStopIds[2] != "sB" {
		t.Fatalf("want [sA,sC,sB], got %v (savings=%v current=%v suggested=%v)",
			out.SuggestedStopIds, out.Savings, out.Current, out.Suggested)
	}
}

func TestOptimizeJob_TooManyStops400(t *testing.T) {
	stops := make([]dispatch.Stop, 13)
	for i := range stops {
		stops[i] = dispatch.Stop{
			ID: fmt.Sprintf("s%d", i), Status: dispatch.StopPending,
			Lat: 33.57 + float64(i)*0.001, Lng: -7.59, Seq: i,
		}
	}
	job := dispatch.Job{ID: "job_1", TenantID: "t1", Stops: stops}
	h := NewHandler(Dependencies{
		Env:      "test",
		Dispatch: &jobRouteDispatchStub{job: job},
		Routing:  &optTableStub{enabled: true},
	})
	rec := httptest.NewRecorder()
	h.optimizeJobStops(rec, authedOptimizeReq(http.MethodPost, "/api/v1/jobs/job_1/optimize", "{}"))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "max 12") && !strings.Contains(rec.Body.String(), "too many") {
		t.Fatalf("body %s", rec.Body.String())
	}
}

func TestOptimizeJob_RoutingDisabled503(t *testing.T) {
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
	h.optimizeJobStops(rec, authedOptimizeReq(http.MethodPost, "/api/v1/jobs/job_1/optimize", "{}"))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
}

func TestOptimizeJob_OSRMDown503(t *testing.T) {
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
		Routing:  &optTableStub{enabled: true, err: fmt.Errorf("routing: osrm status 503")},
	})
	rec := httptest.NewRecorder()
	h.optimizeJobStops(rec, authedOptimizeReq(http.MethodPost, "/api/v1/jobs/job_1/optimize", "{}"))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
}

func TestOptimizeJob_ApplyReorders(t *testing.T) {
	dur := [][]float64{
		{0, 40, 15},
		{40, 0, 12},
		{15, 12, 0},
	}
	dist := [][]float64{
		{0, 400, 150},
		{400, 0, 120},
		{150, 120, 0},
	}
	disp := &optDispatchStub{jobRouteDispatchStub: jobRouteDispatchStub{job: dispatch.Job{
		ID: "job_1", TenantID: "t1",
		Stops: []dispatch.Stop{
			{ID: "sA", Status: dispatch.StopPending, Lat: 33.57, Lng: -7.59, Seq: 0},
			{ID: "sB", Status: dispatch.StopPending, Lat: 33.58, Lng: -7.50, Seq: 1},
			{ID: "sC", Status: dispatch.StopPending, Lat: 33.575, Lng: -7.58, Seq: 2},
		},
	}}}
	h := NewHandler(Dependencies{
		Env:      "test",
		Dispatch: disp,
		Routing: &optTableStub{
			enabled: true,
			table:   &routing.TableResult{Durations: dur, Distances: dist, Code: "Ok"},
		},
	})
	rec := httptest.NewRecorder()
	h.optimizeJobStopsApply(rec, authedOptimizeReq(http.MethodPost, "/api/v1/jobs/job_1/optimize/apply", "{}"))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var out jobOptimizeResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if !out.Applied {
		t.Fatal("expected applied")
	}
	want := []string{"sA", "sC", "sB"}
	if len(disp.reordered) != 3 || disp.reordered[0] != want[0] || disp.reordered[1] != want[1] || disp.reordered[2] != want[2] {
		t.Fatalf("reordered %v want %v", disp.reordered, want)
	}
}

func TestCanAssign_RoadEtaSec(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, "/route/v1/") {
			t.Errorf("path %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"code":"Ok",
			"routes":[{"distance":1000,"duration":240,"geometry":{"coordinates":[[-7.59,33.57],[-7.58,33.58]]},"legs":[{"distance":1000,"duration":240}]}]
		}`))
	}))
	defer srv.Close()

	router := routing.New(routing.Config{BaseURL: srv.URL, Timeout: time.Second})
	job := dispatch.Job{
		ID: "job_1", TenantID: "t1",
		Stops: []dispatch.Stop{
			{ID: "s1", Status: dispatch.StopPending, Lat: 33.58, Lng: -7.58},
		},
	}
	h := NewHandler(Dependencies{
		Env:       "test",
		Dispatch:  &jobRouteDispatchStub{job: job},
		Routing:   router,
		Positions: &jobRoutePosStub{lat: 33.57, lng: -7.59},
	})
	rec := httptest.NewRecorder()
	req := authedJobRouteReq(http.MethodGet, "/api/v1/ops/can-assign?vehicleId=veh_1&driverId=drv_1&jobId=job_1")
	h.canAssignPreview(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	eta, ok := out["roadEtaSec"].(float64)
	if !ok || eta != 240 {
		t.Fatalf("want roadEtaSec=240, got %+v", out)
	}
}

func TestCanAssign_NoRoadEtaWhenRoutingOff(t *testing.T) {
	h := NewHandler(Dependencies{
		Env:      "test",
		Dispatch: &jobRouteDispatchStub{job: dispatch.Job{ID: "job_1", TenantID: "t1"}},
	})
	rec := httptest.NewRecorder()
	req := authedJobRouteReq(http.MethodGet, "/api/v1/ops/can-assign?vehicleId=veh_1&driverId=drv_1&jobId=job_1")
	h.canAssignPreview(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if _, ok := out["roadEtaSec"]; ok {
		t.Fatalf("roadEtaSec should be omitted, got %+v", out)
	}
}

func TestCanAssign_PreservesBlockerMetadata(t *testing.T) {
	h := NewHandler(Dependencies{
		Env: "test",
		Dispatch: &jobRouteDispatchStub{
			blockers: []dispatch.Blocker{{
				Code:            "blocking_work_order",
				Message:         "open work order blocks dispatch",
				Severity:        "block",
				VehicleID:       "veh_1",
				WorkOrderID:     "wo_1",
				WorkOrderStatus: "in-progress",
				WorkOrderDue:    "2026-08-19",
			}},
		},
	})
	rec := httptest.NewRecorder()
	req := authedJobRouteReq(http.MethodGet, "/api/v1/ops/can-assign?vehicleId=veh_1&driverId=")
	h.canAssignPreview(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var out struct {
		Blockers []dispatch.Blocker `json:"blockers"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if len(out.Blockers) != 1 || out.Blockers[0].WorkOrderID != "wo_1" {
		t.Fatalf("unexpected blockers %+v", out.Blockers)
	}
}
