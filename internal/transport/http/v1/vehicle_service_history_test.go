package v1_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/maintenance"
	v1 "github.com/ostoul/ostoul-api/internal/transport/http/v1"
	"github.com/ostoul/ostoul-api/internal/vehicles"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/paging"
)

type stubVehicles struct {
	byTenant map[string]map[string]vehicles.Vehicle
}

func (s *stubVehicles) Create(context.Context, string, vehicles.CreateInput) (vehicles.Vehicle, error) {
	return vehicles.Vehicle{}, apperr.Forbidden("")
}
func (s *stubVehicles) Get(_ context.Context, tenantID, id string) (vehicles.Vehicle, error) {
	if s.byTenant[tenantID] == nil {
		return vehicles.Vehicle{}, apperr.NotFound("vehicle")
	}
	v, ok := s.byTenant[tenantID][id]
	if !ok {
		return vehicles.Vehicle{}, apperr.NotFound("vehicle")
	}
	return v, nil
}
func (s *stubVehicles) List(context.Context, string, paging.Params) (paging.Result[vehicles.Vehicle], error) {
	return paging.Result[vehicles.Vehicle]{}, nil
}
func (s *stubVehicles) ListFiltered(context.Context, string, paging.Params, vehicles.ListFilter) (paging.Result[vehicles.Vehicle], error) {
	return paging.Result[vehicles.Vehicle]{}, nil
}
func (s *stubVehicles) Update(context.Context, string, string, vehicles.UpdateInput) (vehicles.Vehicle, error) {
	return vehicles.Vehicle{}, apperr.Forbidden("")
}
func (s *stubVehicles) AssignDriver(context.Context, string, string, string) (vehicles.Vehicle, error) {
	return vehicles.Vehicle{}, apperr.Forbidden("")
}
func (s *stubVehicles) SetPhotoKey(context.Context, string, string, string) (vehicles.Vehicle, error) {
	return vehicles.Vehicle{}, apperr.Forbidden("")
}
func (s *stubVehicles) SoftDelete(context.Context, string, string) error { return apperr.Forbidden("") }
func (s *stubVehicles) Restore(context.Context, string, string) error    { return apperr.Forbidden("") }

type serviceHistoryMaintenance struct {
	isolatingMaintenance
	historyByTenant map[string]map[string]maintenance.VehicleServiceHistory
}

func (s *serviceHistoryMaintenance) ListVehicleServiceHistory(_ context.Context, tenantID, vehicleID string) (maintenance.VehicleServiceHistory, error) {
	if s.historyByTenant[tenantID] == nil {
		return maintenance.VehicleServiceHistory{VehicleID: vehicleID, Items: []maintenance.VehicleServiceHistoryItem{}}, nil
	}
	return s.historyByTenant[tenantID][vehicleID], nil
}

func TestGetVehicleServiceHistory(t *testing.T) {
	jwt := auth.NewJWTManager("vehicle-history-secret", time.Hour)
	tok, err := jwt.Sign(auth.Principal{
		UserID:   "user_a",
		TenantID: "org_a",
		Email:    "a@example.com",
		Roles:    []string{"Viewer"},
	})
	if err != nil {
		t.Fatal(err)
	}

	h := v1.NewHandler(v1.Dependencies{
		Auth: jwt,
		Membership: memMembership{roles: map[string]map[string]string{
			"user_a": {"org_a": "Viewer"},
		}},
		Billing: planBilling{planByTenant: map[string]string{"org_a": "starter"}},
		Vehicles: &stubVehicles{byTenant: map[string]map[string]vehicles.Vehicle{
			"org_a": {
				"veh_1": {ID: "veh_1", TenantID: "org_a", Plate: "123-A-45", UpdatedAt: time.Now().UTC()},
			},
		}},
		Maintenance: &serviceHistoryMaintenance{
			historyByTenant: map[string]map[string]maintenance.VehicleServiceHistory{
				"org_a": {
					"veh_1": {
						VehicleID: "veh_1",
						Vehicle:   "123-A-45",
						Summary: maintenance.VehicleServiceHistorySummary{
							CompletedCount:    1,
							InProgressCount:   1,
							BlockingOpenCount: 1,
							BlockingStatus:    "blocked",
							TotalCost:         "410.00",
							Currency:          "MAD",
						},
						Items: []maintenance.VehicleServiceHistoryItem{
							{
								WorkOrderID:    "wo_live",
								VehicleID:      "veh_1",
								Vehicle:        "123-A-45",
								ServiceType:    "Brake inspection",
								Status:         "in-progress",
								BlocksDispatch: true,
								BlockingStatus: "active",
								TotalCost:      "150.00",
								Currency:       "MAD",
							},
							{
								WorkOrderID:      "wo_done",
								VehicleID:        "veh_1",
								Vehicle:          "123-A-45",
								ServiceType:      "Oil change",
								Status:           "completed",
								TotalCost:        "260.00",
								Currency:         "MAD",
								CostPerKm:        "0.52",
								CostPerKmDeltaKm: 500,
							},
						},
					},
				},
			},
		},
	})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/vehicles/veh_1/service-history", nil)
	req.Header.Set("Authorization", "Bearer "+tok.AccessToken)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var got maintenance.VehicleServiceHistory
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Summary.BlockingStatus != "blocked" || len(got.Items) != 2 {
		t.Fatalf("unexpected payload: %+v", got)
	}
}

func TestGetVehicleServiceHistoryRequiresTenantVehicle(t *testing.T) {
	jwt := auth.NewJWTManager("vehicle-history-secret", time.Hour)
	tok, err := jwt.Sign(auth.Principal{
		UserID:   "user_a",
		TenantID: "org_a",
		Email:    "a@example.com",
		Roles:    []string{"Viewer"},
	})
	if err != nil {
		t.Fatal(err)
	}

	h := v1.NewHandler(v1.Dependencies{
		Auth: jwt,
		Membership: memMembership{roles: map[string]map[string]string{
			"user_a": {"org_a": "Viewer"},
		}},
		Billing:     planBilling{planByTenant: map[string]string{"org_a": "starter"}},
		Vehicles:    &stubVehicles{byTenant: map[string]map[string]vehicles.Vehicle{}},
		Maintenance: &serviceHistoryMaintenance{},
	})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/vehicles/veh_secret/service-history", nil)
	req.Header.Set("Authorization", "Bearer "+tok.AccessToken)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}
