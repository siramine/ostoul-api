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
	"github.com/ostoul/ostoul-api/internal/branches"
	"github.com/ostoul/ostoul-api/internal/routing"
	"github.com/ostoul/ostoul-api/internal/vehicles"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/paging"
)

type returnEtaBranchStub struct {
	br branches.Branch
}

func (s *returnEtaBranchStub) Create(context.Context, string, branches.CreateInput) (branches.Branch, error) {
	return branches.Branch{}, nil
}
func (s *returnEtaBranchStub) Get(_ context.Context, _, id string) (branches.Branch, error) {
	if id != s.br.ID {
		return branches.Branch{}, apperr.NotFound("branch")
	}
	return s.br, nil
}
func (s *returnEtaBranchStub) List(context.Context, string, branches.ListFilter) ([]branches.Branch, error) {
	return nil, nil
}
func (s *returnEtaBranchStub) Patch(context.Context, string, string, branches.PatchInput) (branches.Branch, error) {
	return branches.Branch{}, nil
}
func (s *returnEtaBranchStub) Delete(context.Context, string, string) error { return nil }
func (s *returnEtaBranchStub) ListMembers(context.Context, string, string) ([]branches.Member, error) {
	return nil, nil
}
func (s *returnEtaBranchStub) SetMembers(context.Context, string, string, []string) ([]branches.Member, error) {
	return nil, nil
}
func (s *returnEtaBranchStub) MemberBranchIDs(context.Context, string, string) ([]string, error) {
	return nil, nil
}

type returnEtaVehicleStub struct {
	v vehicles.Vehicle
}

func (s *returnEtaVehicleStub) Create(context.Context, string, vehicles.CreateInput) (vehicles.Vehicle, error) {
	return vehicles.Vehicle{}, nil
}
func (s *returnEtaVehicleStub) Get(_ context.Context, _, id string) (vehicles.Vehicle, error) {
	if id != s.v.ID {
		return vehicles.Vehicle{}, apperr.NotFound("vehicle")
	}
	return s.v, nil
}
func (s *returnEtaVehicleStub) List(context.Context, string, paging.Params) (paging.Result[vehicles.Vehicle], error) {
	return paging.Result[vehicles.Vehicle]{}, nil
}
func (s *returnEtaVehicleStub) ListFiltered(context.Context, string, paging.Params, vehicles.ListFilter) (paging.Result[vehicles.Vehicle], error) {
	return paging.Result[vehicles.Vehicle]{}, nil
}
func (s *returnEtaVehicleStub) Update(context.Context, string, string, vehicles.UpdateInput) (vehicles.Vehicle, error) {
	return vehicles.Vehicle{}, nil
}
func (s *returnEtaVehicleStub) AssignDriver(context.Context, string, string, string) (vehicles.Vehicle, error) {
	return vehicles.Vehicle{}, nil
}
func (s *returnEtaVehicleStub) SetPhotoKey(context.Context, string, string, string) (vehicles.Vehicle, error) {
	return vehicles.Vehicle{}, nil
}
func (s *returnEtaVehicleStub) SoftDelete(context.Context, string, string) error { return nil }
func (s *returnEtaVehicleStub) Restore(context.Context, string, string) error    { return nil }

func TestGetBranchReturnEta_OSRM(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, "/route/v1/") {
			t.Errorf("path %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"code":"Ok",
			"routes":[{"distance":4800,"duration":540,"geometry":{"coordinates":[]},"legs":[{"distance":4800,"duration":540}]}]
		}`))
	}))
	defer srv.Close()

	lat, lng := 33.5892, -7.6328
	h := NewHandler(Dependencies{
		Env: "test",
		Branches: &returnEtaBranchStub{br: branches.Branch{
			ID: "brn_1", TenantID: "t1", Name: "Casa", Lat: &lat, Lng: &lng,
		}},
		Vehicles:  &returnEtaVehicleStub{v: vehicles.Vehicle{ID: "veh_1", TenantID: "t1", BranchID: "brn_1"}},
		Positions: &jobRoutePosStub{lat: 33.57, lng: -7.59},
		Routing:   routing.New(routing.Config{BaseURL: srv.URL, Timeout: time.Second}),
	})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/branches/brn_1/return-eta?vehicleId=veh_1", nil)
	req = req.WithContext(auth.WithPrincipal(req.Context(), auth.Principal{
		UserID: "u1", TenantID: "t1", Roles: []string{"Admin"},
	}))
	req.SetPathValue("id", "brn_1")
	rec := httptest.NewRecorder()
	h.getBranchReturnEta(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var out returnEtaResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.EtaSource != routing.EtaSourceOSRM {
		t.Fatalf("etaSource=%s", out.EtaSource)
	}
	if out.DistanceM != 4800 || out.DurationS != 540 {
		t.Fatalf("dist/dur=%v/%v", out.DistanceM, out.DurationS)
	}
	if !out.FreeFlow {
		t.Fatal("freeFlow must be true")
	}
	if out.BranchName != "Casa" || out.VehicleID != "veh_1" {
		t.Fatalf("ids %+v", out)
	}
}

func TestGetBranchReturnEta_HaversineFallback(t *testing.T) {
	lat, lng := 33.5892, -7.6328
	h := NewHandler(Dependencies{
		Env: "test",
		Branches: &returnEtaBranchStub{br: branches.Branch{
			ID: "brn_1", TenantID: "t1", Name: "Casa", Lat: &lat, Lng: &lng,
		}},
		Vehicles:  &returnEtaVehicleStub{v: vehicles.Vehicle{ID: "veh_1", TenantID: "t1"}},
		Positions: &jobRoutePosStub{lat: 33.57, lng: -7.59},
		Routing:   nil,
	})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/branches/brn_1/return-eta?vehicleId=veh_1", nil)
	req = req.WithContext(auth.WithPrincipal(req.Context(), auth.Principal{
		UserID: "u1", TenantID: "t1", Roles: []string{"Admin"},
	}))
	req.SetPathValue("id", "brn_1")
	rec := httptest.NewRecorder()
	h.getBranchReturnEta(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var out returnEtaResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.EtaSource != routing.EtaSourceHaversine {
		t.Fatalf("etaSource=%s", out.EtaSource)
	}
	if out.DistanceM <= 0 || out.DurationS <= 0 || !out.FreeFlow {
		t.Fatalf("unexpected %+v", out)
	}
}

func TestGetBranchReturnEta_NoCoords(t *testing.T) {
	h := NewHandler(Dependencies{
		Env:       "test",
		Branches:  &returnEtaBranchStub{br: branches.Branch{ID: "brn_1", TenantID: "t1", Name: "Casa"}},
		Vehicles:  &returnEtaVehicleStub{v: vehicles.Vehicle{ID: "veh_1"}},
		Positions: &jobRoutePosStub{lat: 33.57, lng: -7.59},
	})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/branches/brn_1/return-eta?vehicleId=veh_1", nil)
	req = req.WithContext(auth.WithPrincipal(req.Context(), auth.Principal{
		UserID: "u1", TenantID: "t1", Roles: []string{"Admin"},
	}))
	req.SetPathValue("id", "brn_1")
	rec := httptest.NewRecorder()
	h.getBranchReturnEta(rec, req)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status=%d", rec.Code)
	}
}
