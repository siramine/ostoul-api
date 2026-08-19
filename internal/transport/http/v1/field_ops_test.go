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
	"github.com/ostoul/ostoul-api/internal/support"
	v1 "github.com/ostoul/ostoul-api/internal/transport/http/v1"
	"github.com/ostoul/ostoul-api/internal/warranty"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

type isolatingWarranty struct {
	byTenant map[string]map[string]warranty.Warranty
}

func (s *isolatingWarranty) ensure(tid string) {
	if s.byTenant == nil {
		s.byTenant = map[string]map[string]warranty.Warranty{}
	}
	if s.byTenant[tid] == nil {
		s.byTenant[tid] = map[string]warranty.Warranty{}
	}
}

func (s *isolatingWarranty) CreateWarranty(_ context.Context, tenantID string, in warranty.CreateWarrantyInput) (warranty.Warranty, error) {
	s.ensure(tenantID)
	w := warranty.Warranty{ID: "war_" + tenantID, TenantID: tenantID, DeviceID: in.DeviceID, Status: warranty.StatusActive, StartsAt: in.StartsAt, EndsAt: in.EndsAt}
	s.byTenant[tenantID][w.ID] = w
	return w, nil
}
func (s *isolatingWarranty) GetWarranty(_ context.Context, tenantID, id string) (warranty.Warranty, error) {
	s.ensure(tenantID)
	w, ok := s.byTenant[tenantID][id]
	if !ok {
		return warranty.Warranty{}, apperr.NotFound("warranty")
	}
	return w, nil
}
func (s *isolatingWarranty) ListWarranties(_ context.Context, tenantID string, _ warranty.ListFilter) ([]warranty.Warranty, error) {
	s.ensure(tenantID)
	out := make([]warranty.Warranty, 0, len(s.byTenant[tenantID]))
	for _, w := range s.byTenant[tenantID] {
		out = append(out, w)
	}
	return out, nil
}
func (s *isolatingWarranty) PatchWarranty(ctx context.Context, tenantID, id string, _ warranty.PatchWarrantyInput) (warranty.Warranty, error) {
	return s.GetWarranty(ctx, tenantID, id)
}
func (s *isolatingWarranty) CreateRMA(context.Context, string, string, warranty.CreateRMAInput) (warranty.Case, error) {
	return warranty.Case{}, nil
}
func (s *isolatingWarranty) GetRMA(context.Context, string, string) (warranty.Case, error) {
	return warranty.Case{}, apperr.NotFound("rma")
}
func (s *isolatingWarranty) ListRMA(context.Context, string, warranty.ListFilter) ([]warranty.Case, error) {
	return nil, nil
}
func (s *isolatingWarranty) PatchRMA(context.Context, string, string, warranty.PatchRMAInput) (warranty.Case, error) {
	return warranty.Case{}, apperr.NotFound("rma")
}
func (s *isolatingWarranty) ApproveRMA(context.Context, string, string) (warranty.Case, error) {
	return warranty.Case{}, apperr.NotFound("rma")
}
func (s *isolatingWarranty) RejectRMA(context.Context, string, string) (warranty.Case, error) {
	return warranty.Case{}, apperr.NotFound("rma")
}
func (s *isolatingWarranty) ReplaceRMA(context.Context, string, string, string, warranty.ReplaceInput) (warranty.Case, error) {
	return warranty.Case{}, apperr.NotFound("rma")
}
func (s *isolatingWarranty) CloseRMA(context.Context, string, string) (warranty.Case, error) {
	return warranty.Case{}, apperr.NotFound("rma")
}

type isolatingSupport struct {
	byTenant map[string]map[string]support.Ticket
}

func (s *isolatingSupport) ensure(tid string) {
	if s.byTenant == nil {
		s.byTenant = map[string]map[string]support.Ticket{}
	}
	if s.byTenant[tid] == nil {
		s.byTenant[tid] = map[string]support.Ticket{}
	}
}
func (s *isolatingSupport) CreateTicket(_ context.Context, tenantID, actor string, in support.CreateTicketInput) (support.Ticket, error) {
	s.ensure(tenantID)
	t := support.Ticket{
		ID: tktID(tenantID), TenantID: tenantID, Subject: in.Subject, Description: in.Description,
		Severity: in.Severity, Status: support.StatusOpen, VehicleID: in.VehicleID, DeviceID: in.DeviceID,
		CreatedBy: actor, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
	s.byTenant[tenantID][t.ID] = t
	return t, nil
}

func tktID(tenantID string) string { return "tkt_" + tenantID }
func (s *isolatingSupport) GetTicket(_ context.Context, tenantID, id string) (support.Ticket, error) {
	s.ensure(tenantID)
	t, ok := s.byTenant[tenantID][id]
	if !ok {
		return support.Ticket{}, apperr.NotFound("ticket")
	}
	return t, nil
}
func (s *isolatingSupport) ListTickets(_ context.Context, tenantID string, f support.ListFilter) ([]support.Ticket, error) {
	s.ensure(tenantID)
	out := make([]support.Ticket, 0, len(s.byTenant[tenantID]))
	for _, t := range s.byTenant[tenantID] {
		if f.VehicleID != "" && t.VehicleID != f.VehicleID {
			continue
		}
		if f.OpenOnly && t.Status != support.StatusOpen && t.Status != support.StatusInProgress && t.Status != support.StatusWaiting {
			continue
		}
		out = append(out, t)
	}
	return out, nil
}
func (s *isolatingSupport) PatchTicket(ctx context.Context, tenantID, id string, _ support.PatchTicketInput) (support.Ticket, error) {
	return s.GetTicket(ctx, tenantID, id)
}
func (s *isolatingSupport) ResolveTicket(ctx context.Context, tenantID, id string) (support.Ticket, error) {
	return s.GetTicket(ctx, tenantID, id)
}
func (s *isolatingSupport) CloseTicket(ctx context.Context, tenantID, id string) (support.Ticket, error) {
	return s.GetTicket(ctx, tenantID, id)
}
func (s *isolatingSupport) ListNotes(context.Context, string, string) ([]support.Note, error) {
	return nil, nil
}
func (s *isolatingSupport) AddNote(context.Context, string, string, string, support.AddNoteInput) (support.Note, error) {
	return support.Note{}, nil
}

func TestWarrantyAndSupportIsolation(t *testing.T) {
	jwt := auth.NewJWTManager("field-ops-secret", time.Hour)
	tokA, err := jwt.Sign(auth.Principal{UserID: "user_a", TenantID: "org_a", Email: "a@example.com", Roles: []string{"Admin"}})
	if err != nil {
		t.Fatal(err)
	}
	tokStarter, err := jwt.Sign(auth.Principal{UserID: "user_s", TenantID: "org_starter", Email: "s@example.com", Roles: []string{"Admin"}})
	if err != nil {
		t.Fatal(err)
	}
	membership := memMembership{roles: map[string]map[string]string{
		"user_a": {"org_a": "Admin"},
		"user_s": {"org_starter": "Admin"},
	}}
	wSvc := &isolatingWarranty{}
	wSvc.ensure("org_b")
	wSvc.byTenant["org_b"]["war_secret"] = warranty.Warranty{ID: "war_secret", TenantID: "org_b"}
	sSvc := &isolatingSupport{}
	sSvc.ensure("org_b")
	sSvc.byTenant["org_b"]["tkt_secret"] = support.Ticket{ID: "tkt_secret", TenantID: "org_b", Subject: "secret"}

	h := v1.NewHandler(v1.Dependencies{
		Auth: jwt, Membership: membership,
		Billing: planBilling{planByTenant: map[string]string{"org_a": "professional", "org_starter": "starter"}},
		Warranty: wSvc, Support: sSvc,
	})

	t.Run("starter forbidden warranty", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/warranties", nil)
		req.Header.Set("Authorization", "Bearer "+tokStarter.AccessToken)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d", rec.Code)
		}
	})

	t.Run("starter forbidden support", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/support/tickets", nil)
		req.Header.Set("Authorization", "Bearer "+tokStarter.AccessToken)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d", rec.Code)
		}
	})

	t.Run("foreign warranty 404", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/warranties/war_secret", nil)
		req.Header.Set("Authorization", "Bearer "+tokA.AccessToken)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("expected 404, got %d", rec.Code)
		}
	})

	t.Run("list tickets no leak", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/support/tickets", strings.NewReader(`{"subject":"help","severity":"low"}`))
		req.Header.Set("Authorization", "Bearer "+tokA.AccessToken)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d %s", rec.Code, rec.Body.String())
		}
		req = httptest.NewRequest(http.MethodGet, "/api/v1/support/tickets", nil)
		req.Header.Set("Authorization", "Bearer "+tokA.AccessToken)
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		var body struct {
			Items []support.Ticket `json:"items"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		for _, it := range body.Items {
			if it.ID == "tkt_secret" {
				t.Fatal("leaked ticket")
			}
		}
	})
}
