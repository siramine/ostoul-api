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
	"github.com/ostoul/ostoul-api/internal/inventory"
	v1 "github.com/ostoul/ostoul-api/internal/transport/http/v1"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

type isolatingInventory struct {
	items map[string]map[string]inventory.Item
}

func (s *isolatingInventory) ensure(tid string) {
	if s.items == nil {
		s.items = map[string]map[string]inventory.Item{}
	}
	if s.items[tid] == nil {
		s.items[tid] = map[string]inventory.Item{}
	}
}

func (s *isolatingInventory) CreateItem(_ context.Context, tenantID string, in inventory.CreateItemInput) (inventory.Item, error) {
	s.ensure(tenantID)
	it := inventory.Item{ID: "hwi_" + tenantID, TenantID: tenantID, SiteID: in.SiteID, IMEI: in.IMEI, Status: inventory.StatusInStock, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}
	s.items[tenantID][it.ID] = it
	return it, nil
}

func (s *isolatingInventory) GetItem(_ context.Context, tenantID, id string) (inventory.Item, error) {
	s.ensure(tenantID)
	it, ok := s.items[tenantID][id]
	if !ok {
		return inventory.Item{}, apperr.NotFound("hardware stock item")
	}
	return it, nil
}

func (s *isolatingInventory) ListItems(_ context.Context, tenantID string, _ inventory.ItemListFilter) ([]inventory.Item, error) {
	s.ensure(tenantID)
	out := make([]inventory.Item, 0, len(s.items[tenantID]))
	for _, it := range s.items[tenantID] {
		out = append(out, it)
	}
	return out, nil
}

func (s *isolatingInventory) PatchItem(ctx context.Context, tenantID, id string, _ inventory.PatchItemInput) (inventory.Item, error) {
	return s.GetItem(ctx, tenantID, id)
}
func (s *isolatingInventory) ReserveItem(ctx context.Context, tenantID, id string, _ inventory.ReserveInput) (inventory.Item, error) {
	return s.GetItem(ctx, tenantID, id)
}
func (s *isolatingInventory) AssignItem(ctx context.Context, tenantID, id, _ string, _ inventory.AssignItemInput) (inventory.Item, error) {
	return s.GetItem(ctx, tenantID, id)
}
func (s *isolatingInventory) ReturnItem(ctx context.Context, tenantID, id string) (inventory.Item, error) {
	return s.GetItem(ctx, tenantID, id)
}
func (s *isolatingInventory) RetireItem(ctx context.Context, tenantID, id string) (inventory.Item, error) {
	return s.GetItem(ctx, tenantID, id)
}

func (s *isolatingInventory) CreateSIM(context.Context, string, inventory.CreateSIMInput) (inventory.SIM, error) {
	return inventory.SIM{}, nil
}
func (s *isolatingInventory) GetSIM(context.Context, string, string) (inventory.SIM, error) {
	return inventory.SIM{}, apperr.NotFound("sim")
}
func (s *isolatingInventory) ListSIMs(context.Context, string, inventory.SIMListFilter) ([]inventory.SIM, error) {
	return nil, nil
}
func (s *isolatingInventory) PatchSIM(context.Context, string, string, inventory.PatchSIMInput) (inventory.SIM, error) {
	return inventory.SIM{}, apperr.NotFound("sim")
}
func (s *isolatingInventory) ReserveSIM(context.Context, string, string, inventory.ReserveInput) (inventory.SIM, error) {
	return inventory.SIM{}, apperr.NotFound("sim")
}
func (s *isolatingInventory) AssignSIM(context.Context, string, string, inventory.AssignSIMInput) (inventory.SIM, error) {
	return inventory.SIM{}, apperr.NotFound("sim")
}
func (s *isolatingInventory) ReturnSIM(context.Context, string, string) (inventory.SIM, error) {
	return inventory.SIM{}, apperr.NotFound("sim")
}
func (s *isolatingInventory) RetireSIM(context.Context, string, string) (inventory.SIM, error) {
	return inventory.SIM{}, apperr.NotFound("sim")
}
func (s *isolatingInventory) StockSummary(context.Context, string) ([]inventory.StockBucket, error) {
	return nil, nil
}

func TestHardwareStockEntitlementAndIsolation(t *testing.T) {
	jwt := auth.NewJWTManager("hs-test-secret", time.Hour)
	tokA, err := jwt.Sign(auth.Principal{
		UserID: "user_a", TenantID: "org_a", Email: "a@example.com", Roles: []string{"Admin"},
	})
	if err != nil {
		t.Fatal(err)
	}
	tokStarter, err := jwt.Sign(auth.Principal{
		UserID: "user_s", TenantID: "org_starter", Email: "s@example.com", Roles: []string{"Admin"},
	})
	if err != nil {
		t.Fatal(err)
	}

	membership := memMembership{roles: map[string]map[string]string{
		"user_a": {"org_a": "Admin", "org_b": "Viewer"},
		"user_s": {"org_starter": "Admin"},
	}}
	svc := &isolatingInventory{}
	svc.ensure("org_b")
	svc.items["org_b"]["hwi_secret"] = inventory.Item{ID: "hwi_secret", TenantID: "org_b", Status: inventory.StatusInStock}

	h := v1.NewHandler(v1.Dependencies{
		Auth:       jwt,
		Membership: membership,
		Billing:    planBilling{planByTenant: map[string]string{"org_a": "professional", "org_b": "enterprise", "org_starter": "starter"}},
		Inventory:  svc,
	})

	t.Run("starter forbidden", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/hardware-stock/items", nil)
		req.Header.Set("Authorization", "Bearer "+tokStarter.AccessToken)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d body %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("create and list own tenant only", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/hardware-stock/items", strings.NewReader(`{"siteId":"site_a","imei":"123"}`))
		req.Header.Set("Authorization", "Bearer "+tokA.AccessToken)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d body %s", rec.Code, rec.Body.String())
		}

		req = httptest.NewRequest(http.MethodGet, "/api/v1/hardware-stock/items", nil)
		req.Header.Set("Authorization", "Bearer "+tokA.AccessToken)
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
		var body struct {
			Items []inventory.Item `json:"items"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		for _, it := range body.Items {
			if it.ID == "hwi_secret" || it.TenantID == "org_b" {
				t.Fatal("leaked org_b item")
			}
		}
	})

	t.Run("foreign id 404", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/hardware-stock/items/hwi_secret", nil)
		req.Header.Set("Authorization", "Bearer "+tokA.AccessToken)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("expected 404, got %d", rec.Code)
		}
	})
}
