package v1_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/maintenance"
	v1 "github.com/ostoul/ostoul-api/internal/transport/http/v1"
)

type faultTriageMaintenance struct {
	isolatingMaintenance
	triage maintenance.FaultTriageResult
	create maintenance.FaultWorkOrderResult
}

func (s *faultTriageMaintenance) ListFaultTriage(_ context.Context, _ string, _ maintenance.FaultTriageFilter) (maintenance.FaultTriageResult, error) {
	return s.triage, nil
}

func (s *faultTriageMaintenance) CreateFaultWorkOrder(_ context.Context, _ string, in maintenance.CreateFaultWorkOrderInput) (maintenance.FaultWorkOrderResult, error) {
	s.create.WorkOrder.VehicleID = in.VehicleID
	s.create.WorkOrderID = "wo_fault_1"
	s.create.Created = true
	s.create.WorkOrder.ID = "wo_fault_1"
	s.create.WorkOrder.Type = "DTC P0300 — Misfire"
	s.create.WorkOrder.Priority = "High"
	s.create.WorkOrder.Status = "open"
	_, _, action := maintenance.RecommendFault(in.Code)
	s.create.Action = action
	return s.create, nil
}

func TestFaultTriageListAndCreate(t *testing.T) {
	jwt := auth.NewJWTManager("fault-triage-secret", time.Hour)
	tok, err := jwt.Sign(auth.Principal{
		UserID:   "user_a",
		TenantID: "org_a",
		Email:    "a@example.com",
		Roles:    []string{"Manager"},
	})
	if err != nil {
		t.Fatal(err)
	}

	svc := &faultTriageMaintenance{
		triage: maintenance.FaultTriageResult{
			Summary: maintenance.FaultTriageSummary{Total: 1, Unlinked: 1, ByRisk: map[string]int{"high": 1}},
			Items: []maintenance.FaultTriageItem{{
				VehicleID: "veh_1",
				Vehicle:   "123-A-45",
				Code:      "P0300",
				Risk:      maintenance.RiskHigh,
				Category:  maintenance.CategoryEngine,
				RecommendedAction: maintenance.RecommendedAction{
					Summary:    "Investigate random/multiple misfire",
					WOType:     "DTC P0300 — Misfire",
					WOPriority: "High",
				},
			}},
		},
	}
	h := v1.NewHandler(v1.Dependencies{
		Auth: jwt,
		Membership: memMembership{roles: map[string]map[string]string{
			"user_a": {"org_a": "Manager"},
		}},
		Billing:     planBilling{planByTenant: map[string]string{"org_a": "professional"}},
		Maintenance: svc,
	})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/maintenance/fault-triage", nil)
	req.Header.Set("Authorization", "Bearer "+tok.AccessToken)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("list status=%d body=%s", rec.Code, rec.Body.String())
	}
	var listed maintenance.FaultTriageResult
	if err := json.Unmarshal(rec.Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	if listed.Summary.Total != 1 || listed.Items[0].Code != "P0300" {
		t.Fatalf("unexpected list: %+v", listed)
	}

	body, _ := json.Marshal(map[string]string{"vehicleId": "veh_1", "code": "P0300"})
	req = httptest.NewRequest(http.MethodPost, "/api/v1/maintenance/fault-triage/work-orders", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+tok.AccessToken)
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status=%d body=%s", rec.Code, rec.Body.String())
	}
	var created maintenance.FaultWorkOrderResult
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if !created.Created || created.WorkOrderID != "wo_fault_1" {
		t.Fatalf("unexpected create: %+v", created)
	}
}

func TestFaultTriagePlanRequired(t *testing.T) {
	jwt := auth.NewJWTManager("fault-triage-starter", time.Hour)
	tok, err := jwt.Sign(auth.Principal{
		UserID: "user_a", TenantID: "org_a", Email: "a@example.com", Roles: []string{"Manager"},
	})
	if err != nil {
		t.Fatal(err)
	}
	h := v1.NewHandler(v1.Dependencies{
		Auth: jwt,
		Membership: memMembership{roles: map[string]map[string]string{
			"user_a": {"org_a": "Manager"},
		}},
		Billing:     planBilling{planByTenant: map[string]string{"org_a": "starter"}},
		Maintenance: &faultTriageMaintenance{},
	})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/maintenance/fault-triage", nil)
	req.Header.Set("Authorization", "Bearer "+tok.AccessToken)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rec.Code)
	}
}
