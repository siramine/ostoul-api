package v1

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/billing"
	"github.com/ostoul/ostoul-api/internal/waste"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

type wasteStub struct {
	contracts []waste.Contract
	routes    []waste.Route
	stops     map[string][]waste.Stop // routeID -> stops
}

func (s *wasteStub) ListContracts(context.Context, string) ([]waste.Contract, error) {
	if s.contracts == nil {
		return []waste.Contract{}, nil
	}
	return s.contracts, nil
}
func (s *wasteStub) GetContract(_ context.Context, _, id string) (waste.Contract, error) {
	for _, c := range s.contracts {
		if c.ID == id {
			return c, nil
		}
	}
	return waste.Contract{}, apperr.NotFound("waste contract")
}
func (s *wasteStub) CreateContract(_ context.Context, tenantID string, in waste.CreateContractInput) (waste.Contract, error) {
	c := waste.Contract{
		ID: "wct_1", TenantID: tenantID, Name: in.Name, Municipality: in.Municipality,
		ReportingPeriod: waste.NormalizeReportingPeriod(in.ReportingPeriod), Active: true,
		CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
	s.contracts = append(s.contracts, c)
	return c, nil
}
func (s *wasteStub) PatchContract(ctx context.Context, tenantID, id string, in waste.PatchContractInput) (waste.Contract, error) {
	c, err := s.GetContract(ctx, tenantID, id)
	if err != nil {
		return waste.Contract{}, err
	}
	if in.Name != nil {
		c.Name = *in.Name
	}
	return c, nil
}
func (s *wasteStub) ListRoutes(context.Context, string, waste.RouteListFilter) ([]waste.Route, error) {
	if s.routes == nil {
		return []waste.Route{}, nil
	}
	return s.routes, nil
}
func (s *wasteStub) GetRoute(_ context.Context, _, id string) (waste.Route, error) {
	for _, r := range s.routes {
		if r.ID == id {
			return r, nil
		}
	}
	return waste.Route{}, apperr.NotFound("waste route")
}
func (s *wasteStub) CreateRoute(_ context.Context, tenantID string, in waste.CreateRouteInput) (waste.Route, error) {
	mask := waste.WeekdayWeekdays
	if in.WeekdayMask != nil {
		mask = waste.NormalizeWeekdayMask(*in.WeekdayMask)
	}
	rt := waste.Route{
		ID: "wrt_1", TenantID: tenantID, Name: in.Name, ContractID: in.ContractID,
		WeekdayMask: mask, Active: true,
		CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
	s.routes = append(s.routes, rt)
	return rt, nil
}
func (s *wasteStub) PatchRoute(ctx context.Context, tenantID, id string, in waste.PatchRouteInput) (waste.Route, error) {
	rt, err := s.GetRoute(ctx, tenantID, id)
	if err != nil {
		return waste.Route{}, err
	}
	if in.Name != nil {
		rt.Name = *in.Name
	}
	return rt, nil
}
func (s *wasteStub) ListStops(_ context.Context, _, routeID string) ([]waste.Stop, error) {
	if s.stops == nil {
		return []waste.Stop{}, nil
	}
	items := s.stops[routeID]
	if items == nil {
		return []waste.Stop{}, nil
	}
	return items, nil
}
func (s *wasteStub) GetStop(_ context.Context, _, stopID string) (waste.Stop, error) {
	for _, items := range s.stops {
		for _, st := range items {
			if st.ID == stopID {
				return st, nil
			}
		}
	}
	return waste.Stop{}, apperr.NotFound("waste stop")
}
func (s *wasteStub) CreateStop(_ context.Context, tenantID, routeID string, in waste.CreateStopInput) (waste.Stop, error) {
	if s.stops == nil {
		s.stops = map[string][]waste.Stop{}
	}
	st := waste.Stop{
		ID: "wsp_1", TenantID: tenantID, RouteID: routeID, Name: in.Name,
		GeofenceID: in.GeofenceID, Lat: in.Lat, Lng: in.Lng, RadiusM: 50,
		CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
	s.stops[routeID] = append(s.stops[routeID], st)
	return st, nil
}
func (s *wasteStub) PatchStop(ctx context.Context, tenantID, stopID string, in waste.PatchStopInput) (waste.Stop, error) {
	st, err := s.GetStop(ctx, tenantID, stopID)
	if err != nil {
		return waste.Stop{}, err
	}
	if in.Name != nil {
		st.Name = *in.Name
	}
	if in.Lat != nil {
		st.Lat = in.Lat
	}
	if in.Lng != nil {
		st.Lng = in.Lng
	}
	return st, nil
}
func (s *wasteStub) DeleteStop(context.Context, string, string) error { return nil }
func (s *wasteStub) ReorderStops(_ context.Context, _, routeID string, in waste.ReorderStopsInput) ([]waste.Stop, error) {
	return s.ListStops(context.Background(), "", routeID)
}
func (s *wasteStub) GenerateRuns(_ context.Context, tenantID string, in waste.GenerateRunsInput) ([]waste.Run, error) {
	return []waste.Run{{
		ID: "wrn_1", TenantID: tenantID, RouteID: "wrt_1", RouteName: "R1",
		RunDate: in.Date, Status: waste.RunScheduled, StopCount: 1,
	}}, nil
}
func (s *wasteStub) ListRuns(context.Context, string, waste.RunListFilter) ([]waste.Run, error) {
	return []waste.Run{}, nil
}
func (s *wasteStub) GetRun(_ context.Context, tenantID, id string) (waste.Run, error) {
	return waste.Run{ID: id, TenantID: tenantID, RouteID: "wrt_1", Status: waste.RunScheduled, RunDate: "2026-08-15"}, nil
}
func (s *wasteStub) PatchRun(ctx context.Context, tenantID, id string, in waste.PatchRunInput) (waste.Run, error) {
	run, err := s.GetRun(ctx, tenantID, id)
	if err != nil {
		return waste.Run{}, err
	}
	if in.VehicleID != nil {
		run.VehicleID = *in.VehicleID
	}
	return run, nil
}
func (s *wasteStub) StartRun(ctx context.Context, tenantID, id string) (waste.Run, error) {
	run, err := s.GetRun(ctx, tenantID, id)
	if err != nil {
		return waste.Run{}, err
	}
	run.Status = waste.RunInProgress
	return run, nil
}
func (s *wasteStub) CompleteRun(ctx context.Context, tenantID, id string) (waste.Run, error) {
	run, err := s.GetRun(ctx, tenantID, id)
	if err != nil {
		return waste.Run{}, err
	}
	run.Status = waste.RunCompleted
	return run, nil
}
func (s *wasteStub) GetRunProgress(ctx context.Context, tenantID, id string) (waste.RunProgress, error) {
	run, err := s.GetRun(ctx, tenantID, id)
	if err != nil {
		return waste.RunProgress{}, err
	}
	return waste.RunProgress{Run: run, Stops: []waste.RunStop{}, Total: 0, Pending: 0}, nil
}
func (s *wasteStub) ServiceStop(_ context.Context, tenantID, runID, stopID string, in waste.ServiceStopInput) (waste.RunStop, error) {
	method := waste.NormalizeVerifyMethod(in.Method)
	if method == "" {
		method = waste.VerifyDriverConfirm
	}
	return waste.RunStop{
		RunID: runID, StopID: stopID, TenantID: tenantID, Status: waste.StopServiced, VerifyMethod: method,
		EvidenceObjectKey: in.EvidenceObjectKey,
	}, nil
}
func (s *wasteStub) SkipStop(_ context.Context, tenantID, runID, stopID string, _ waste.SkipStopInput) (waste.RunStop, error) {
	return waste.RunStop{RunID: runID, StopID: stopID, TenantID: tenantID, Status: waste.StopSkipped}, nil
}
func (s *wasteStub) ListMisses(context.Context, string, waste.MissListFilter) ([]waste.Miss, error) {
	return []waste.Miss{}, nil
}
func (s *wasteStub) StopEvidenceObjectKey(_ context.Context, _, runID, stopID string) (string, error) {
	if runID == "" || stopID == "" {
		return "", apperr.NotFound("waste stop evidence")
	}
	return "t1/waste/" + runID + "_" + stopID + "/evidence/photo.jpg", nil
}
func (s *wasteStub) CompletionReport(_ context.Context, _ string, opts waste.CompletionReportOpts) (waste.CompletionReport, error) {
	if strings.TrimSpace(opts.ContractID) == "" {
		return waste.CompletionReport{}, apperr.Validation("contractId required")
	}
	return waste.CompletionReport{
		ContractID: opts.ContractID, ContractName: "City A", Municipality: "City A",
		From: opts.From, To: opts.To,
		Runs: 1, StopsTotal: 2, Serviced: 1, Missed: 1, WithEvidence: 1,
		Items: []waste.CompletionReportRow{
			{
				RunID: "wrn_1", RunDate: opts.From, RouteID: "wrt_1", RouteName: "R1",
				StopID: "wsp_1", StopName: "Bin 1", Seq: 0, Status: waste.StopServiced,
				VerifyMethod: waste.VerifyDriverConfirm, EvidenceObjectKey: "k",
			},
			{
				RunID: "wrn_1", RunDate: opts.From, RouteID: "wrt_1", RouteName: "R1",
				StopID: "wsp_2", StopName: "Bin 2", Seq: 1, Status: "missed",
				MissReason: waste.MissReasonPendingAtComplete,
			},
		},
	}, nil
}
func (s *wasteStub) TenantHasWaste(context.Context, string) (bool, error) { return true, nil }
func (s *wasteStub) ListActiveRunStopsByVehicle(context.Context, string, string) ([]waste.RunStop, error) {
	return nil, nil
}
func (s *wasteStub) MarkStopEntered(context.Context, string, string, string, time.Time, string, *float64, *float64) error {
	return nil
}
func (s *wasteStub) ClearStopEntered(context.Context, string, string, string) error { return nil }
func (s *wasteStub) ListRunsNeedingMissSweep(context.Context, string, int) ([]waste.Run, error) {
	return nil, nil
}
func (s *wasteStub) SweepRunMisses(context.Context, string, string, string) (int, error) { return 0, nil }

type wasteBilling struct{ plan string }

func (b wasteBilling) GetSubscription(_ context.Context, tenantID string) (billing.Subscription, error) {
	return billing.Subscription{
		TenantID: tenantID, Plan: b.plan, Status: "active",
		Entitlements: billing.PlanEntitlements(b.plan),
	}, nil
}
func (b wasteBilling) Require(_ context.Context, _, entitlement string) error {
	if !billing.HasEntitlement(b.plan, entitlement) {
		return billing.PlanRequired(b.plan, entitlement)
	}
	return nil
}
func (b wasteBilling) CreateCheckoutSession(context.Context, string, string, string, string) (billing.CheckoutSession, error) {
	return billing.CheckoutSession{}, apperr.Unavailable("n/a")
}
func (b wasteBilling) CreatePortalSession(context.Context, string, string) (billing.PortalSession, error) {
	return billing.PortalSession{}, apperr.Unavailable("n/a")
}
func (b wasteBilling) HandleStripeWebhook(context.Context, []byte, string) error { return nil }
func (b wasteBilling) EnsureQuota(context.Context, string, string) error         { return nil }
func (b wasteBilling) SetPlan(context.Context, string, billing.PlanUpdate) (billing.Subscription, error) {
	return billing.Subscription{}, apperr.Unavailable("n/a")
}
func (b wasteBilling) SetSubscriptionStatus(context.Context, string, string) (billing.Subscription, error) {
	return billing.Subscription{}, apperr.Unavailable("n/a")
}
func (b wasteBilling) ProviderConfigured() bool { return false }

func authedWasteReq(method, path string, body string) *http.Request {
	var req *http.Request
	if body != "" {
		req = httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
	} else {
		req = httptest.NewRequest(method, path, nil)
	}
	ctx := auth.WithPrincipal(req.Context(), auth.Principal{
		UserID: "u1", TenantID: "t1", Roles: []string{"Admin"},
	})
	return req.WithContext(ctx)
}

func TestListWasteContracts_Starter403(t *testing.T) {
	h := NewHandler(Dependencies{
		Env:     "test",
		Billing: wasteBilling{plan: "starter"},
		Waste:   &wasteStub{},
	})
	rec := httptest.NewRecorder()
	h.listWasteContracts(rec, authedWasteReq(http.MethodGet, "/api/v1/waste/contracts", ""))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
}

func TestListWasteContracts_ProEmpty(t *testing.T) {
	h := NewHandler(Dependencies{
		Env:     "test",
		Billing: wasteBilling{plan: "professional"},
		Waste:   &wasteStub{},
	})
	rec := httptest.NewRecorder()
	h.listWasteContracts(rec, authedWasteReq(http.MethodGet, "/api/v1/waste/contracts", ""))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var out struct {
		Items []waste.Contract `json:"items"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if out.Items == nil {
		t.Fatal("items should be array")
	}
}

func TestCreateWasteContract_Pro(t *testing.T) {
	stub := &wasteStub{}
	h := NewHandler(Dependencies{
		Env:     "test",
		Billing: wasteBilling{plan: "professional"},
		Waste:   stub,
	})
	rec := httptest.NewRecorder()
	h.createWasteContract(rec, authedWasteReq(http.MethodPost, "/api/v1/waste/contracts", `{"name":"City A","municipality":"City A"}`))
	if rec.Code != http.StatusCreated {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	if len(stub.contracts) != 1 || stub.contracts[0].Name != "City A" {
		t.Fatalf("contract not stored: %+v", stub.contracts)
	}
}

func TestCreateWasteRouteStop_Pro(t *testing.T) {
	stub := &wasteStub{
		routes: []waste.Route{{ID: "wrt_1", TenantID: "t1", Name: "R1", WeekdayMask: 31, Active: true}},
	}
	h := NewHandler(Dependencies{
		Env:     "test",
		Billing: wasteBilling{plan: "professional"},
		Waste:   stub,
	})
	body := `{"name":"Bin 1","lat":33.5,"lng":-7.6}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/waste/routes/wrt_1/stops", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.SetPathValue("id", "wrt_1")
	ctx := auth.WithPrincipal(req.Context(), auth.Principal{
		UserID: "u1", TenantID: "t1", Roles: []string{"Admin"},
	})
	rec := httptest.NewRecorder()
	h.createWasteRouteStop(rec, req.WithContext(ctx))
	if rec.Code != http.StatusCreated {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
}

func TestGenerateWasteRuns_Pro(t *testing.T) {
	h := NewHandler(Dependencies{
		Env:     "test",
		Billing: wasteBilling{plan: "professional"},
		Waste:   &wasteStub{},
	})
	rec := httptest.NewRecorder()
	h.generateWasteRuns(rec, authedWasteReq(http.MethodPost, "/api/v1/waste/runs/generate", `{"date":"2026-08-17"}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
}

func TestStartWasteRun_Starter403(t *testing.T) {
	h := NewHandler(Dependencies{
		Env:     "test",
		Billing: wasteBilling{plan: "starter"},
		Waste:   &wasteStub{},
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/waste/runs/wrn_1/start", nil)
	req.SetPathValue("id", "wrn_1")
	ctx := auth.WithPrincipal(req.Context(), auth.Principal{
		UserID: "u1", TenantID: "t1", Roles: []string{"Admin"},
	})
	rec := httptest.NewRecorder()
	h.startWasteRun(rec, req.WithContext(ctx))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
}

func TestServiceWasteRunStop_Pro(t *testing.T) {
	h := NewHandler(Dependencies{
		Env:     "test",
		Billing: wasteBilling{plan: "professional"},
		Waste:   &wasteStub{},
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/waste/runs/wrn_1/stops/wsp_1/service", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	req.SetPathValue("id", "wrn_1")
	req.SetPathValue("stopId", "wsp_1")
	ctx := auth.WithPrincipal(req.Context(), auth.Principal{
		UserID: "u1", TenantID: "t1", Roles: []string{"Admin"},
	})
	rec := httptest.NewRecorder()
	h.serviceWasteRunStop(rec, req.WithContext(ctx))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var out waste.RunStop
	if err := json.NewDecoder(rec.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if out.Status != waste.StopServiced || out.VerifyMethod != waste.VerifyDriverConfirm {
		t.Fatalf("out=%+v", out)
	}
}

func TestListWasteMisses_ProEmpty(t *testing.T) {
	h := NewHandler(Dependencies{
		Env:     "test",
		Billing: wasteBilling{plan: "professional"},
		Waste:   &wasteStub{},
	})
	rec := httptest.NewRecorder()
	h.listWasteMisses(rec, authedWasteReq(http.MethodGet, "/api/v1/waste/misses", ""))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
}

func TestServiceWasteRunStop_DriverOK(t *testing.T) {
	h := NewHandler(Dependencies{
		Env:     "test",
		Billing: wasteBilling{plan: "professional"},
		Waste:   &wasteStubDriverRun{driverID: "drv_1"},
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/waste/runs/wrn_1/stops/wsp_1/service", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	req.SetPathValue("id", "wrn_1")
	req.SetPathValue("stopId", "wsp_1")
	ctx := auth.WithPrincipal(req.Context(), auth.Principal{
		UserID: "u_drv", TenantID: "t1", Roles: []string{auth.RoleDriver}, DriverID: "drv_1",
	})
	rec := httptest.NewRecorder()
	h.serviceWasteRunStop(rec, req.WithContext(ctx))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
}

func TestServiceWasteRunStop_DriverWrongRun403(t *testing.T) {
	h := NewHandler(Dependencies{
		Env:     "test",
		Billing: wasteBilling{plan: "professional"},
		Waste:   &wasteStubDriverRun{driverID: "drv_other"},
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/waste/runs/wrn_1/stops/wsp_1/service", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	req.SetPathValue("id", "wrn_1")
	req.SetPathValue("stopId", "wsp_1")
	ctx := auth.WithPrincipal(req.Context(), auth.Principal{
		UserID: "u_drv", TenantID: "t1", Roles: []string{auth.RoleDriver}, DriverID: "drv_1",
	})
	rec := httptest.NewRecorder()
	h.serviceWasteRunStop(rec, req.WithContext(ctx))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
}

type wasteStubDriverRun struct {
	wasteStub
	driverID string
}

func (s *wasteStubDriverRun) GetRun(_ context.Context, tenantID, id string) (waste.Run, error) {
	return waste.Run{
		ID: id, TenantID: tenantID, RouteID: "wrt_1", Status: waste.RunInProgress,
		RunDate: "2026-08-15", DriverID: s.driverID,
	}, nil
}

func TestServiceWasteRunStop_Starter403(t *testing.T) {
	h := NewHandler(Dependencies{
		Env:     "test",
		Billing: wasteBilling{plan: "starter"},
		Waste:   &wasteStub{},
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/waste/runs/wrn_1/stops/wsp_1/service", nil)
	req.SetPathValue("id", "wrn_1")
	req.SetPathValue("stopId", "wsp_1")
	ctx := auth.WithPrincipal(req.Context(), auth.Principal{
		UserID: "u1", TenantID: "t1", Roles: []string{"Admin"},
	})
	rec := httptest.NewRecorder()
	h.serviceWasteRunStop(rec, req.WithContext(ctx))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
}

func TestWasteCompletionReport_ProJSON(t *testing.T) {
	h := NewHandler(Dependencies{
		Env:     "test",
		Billing: wasteBilling{plan: "professional"},
		Waste:   &wasteStub{},
	})
	req := authedWasteReq(http.MethodGet, "/api/v1/waste/reports/completion?contractId=wct_1&from=2026-08-01&to=2026-08-15", "")
	rec := httptest.NewRecorder()
	h.wasteCompletionReport(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var out waste.CompletionReport
	if err := json.NewDecoder(rec.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if out.ContractID != "wct_1" || out.Serviced != 1 || out.Missed != 1 || out.WithEvidence != 1 {
		t.Fatalf("report=%+v", out)
	}
}

func TestWasteCompletionReport_CSV(t *testing.T) {
	h := NewHandler(Dependencies{
		Env:     "test",
		Billing: wasteBilling{plan: "professional"},
		Waste:   &wasteStub{},
	})
	req := authedWasteReq(http.MethodGet, "/api/v1/waste/reports/completion?contractId=wct_1&from=2026-08-01&to=2026-08-15&format=csv", "")
	rec := httptest.NewRecorder()
	h.wasteCompletionReport(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	ct := rec.Header().Get("Content-Type")
	if !strings.Contains(ct, "text/csv") {
		t.Fatalf("content-type %q", ct)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "contractId") || !strings.Contains(body, "Bin 1") {
		t.Fatalf("csv body %s", body)
	}
}

func TestWasteCompletionReport_PDF(t *testing.T) {
	h := NewHandler(Dependencies{
		Env:     "test",
		Billing: wasteBilling{plan: "professional"},
		Waste:   &wasteStub{},
	})
	req := authedWasteReq(http.MethodGet, "/api/v1/waste/reports/completion?contractId=wct_1&from=2026-08-01&to=2026-08-15&format=pdf", "")
	rec := httptest.NewRecorder()
	h.wasteCompletionReport(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Header().Get("Content-Type"), "application/pdf") {
		t.Fatalf("content-type %q", rec.Header().Get("Content-Type"))
	}
	if !bytes.HasPrefix(rec.Body.Bytes(), []byte("%PDF")) {
		t.Fatalf("not a pdf")
	}
}

func TestWasteCompletionReport_Starter403(t *testing.T) {
	h := NewHandler(Dependencies{
		Env:     "test",
		Billing: wasteBilling{plan: "starter"},
		Waste:   &wasteStub{},
	})
	req := authedWasteReq(http.MethodGet, "/api/v1/waste/reports/completion?contractId=wct_1&from=2026-08-01&to=2026-08-15", "")
	rec := httptest.NewRecorder()
	h.wasteCompletionReport(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
}
