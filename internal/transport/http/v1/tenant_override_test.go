package v1_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/fleets"
	v1 "github.com/ostoul/ostoul-api/internal/transport/http/v1"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

type memMembership struct {
	roles map[string]map[string]string // userID -> tenantID -> role
}

func (m memMembership) FindByEmail(context.Context, string) (auth.UserRecord, error) {
	return auth.UserRecord{}, apperr.NotFound("user")
}

func (m memMembership) HasMembership(_ context.Context, userID, tenantID string) (string, bool, error) {
	r, ok := m.roles[userID][tenantID]
	return r, ok, nil
}

func (m memMembership) PrimaryMembership(_ context.Context, userID string) (string, string, error) {
	for tid, role := range m.roles[userID] {
		return tid, role, nil
	}
	return "", "", apperr.NotFound("membership")
}

func (m memMembership) ListOrgs(_ context.Context, userID string) ([]auth.Org, error) {
	var out []auth.Org
	for tid, role := range m.roles[userID] {
		out = append(out, auth.Org{ID: tid, Name: tid, Role: role})
	}
	return out, nil
}

type isolatingFleets struct {
	byTenant map[string][]fleets.Fleet
}

func (s *isolatingFleets) List(_ context.Context, tenantID string) ([]fleets.Fleet, error) {
	items := s.byTenant[tenantID]
	if items == nil {
		return []fleets.Fleet{}, nil
	}
	return items, nil
}

func (s *isolatingFleets) Get(context.Context, string, string) (fleets.Fleet, error) {
	return fleets.Fleet{}, apperr.NotFound("fleet")
}

func (s *isolatingFleets) Create(context.Context, string, fleets.CreateInput) (fleets.Fleet, error) {
	return fleets.Fleet{}, apperr.Forbidden("")
}

func (s *isolatingFleets) Delete(context.Context, string, string) error {
	return apperr.Forbidden("")
}

func (s *isolatingFleets) Restore(context.Context, string, string) error {
	return apperr.Forbidden("")
}

func TestXOrgIdRequiresMembership(t *testing.T) {
	jwt := auth.NewJWTManager("tenant-test-secret", time.Hour)
	tok, err := jwt.Sign(auth.Principal{
		UserID:   "user_a",
		TenantID: "org_a",
		Email:    "a@example.com",
		Roles:    []string{"Admin"},
	})
	if err != nil {
		t.Fatal(err)
	}
	membership := memMembership{roles: map[string]map[string]string{
		"user_a": {"org_a": "Admin", "org_b": "Viewer"},
	}}
	fleetsSvc := &isolatingFleets{byTenant: map[string][]fleets.Fleet{
		"org_a": {{ID: "fl_a", TenantID: "org_a", Name: "A"}},
		"org_b": {{ID: "fl_b", TenantID: "org_b", Name: "B"}},
		"org_x": {{ID: "fl_x", TenantID: "org_x", Name: "X"}},
	}}
	h := v1.NewHandler(v1.Dependencies{
		Auth:       jwt,
		Membership: membership,
		Fleets:     fleetsSvc,
	})

	t.Run("allowed override", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/fleets", nil)
		req.Header.Set("Authorization", "Bearer "+tok.AccessToken)
		req.Header.Set("X-Org-Id", "org_b")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
		}
		var body struct {
			Items []fleets.Fleet `json:"items"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if len(body.Items) != 1 || body.Items[0].ID != "fl_b" {
			t.Fatalf("items %+v", body.Items)
		}
	})

	t.Run("forbidden override", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/fleets", nil)
		req.Header.Set("Authorization", "Bearer "+tok.AccessToken)
		req.Header.Set("X-Org-Id", "org_x")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d body %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("query org forbidden", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/fleets?org=org_x", nil)
		req.Header.Set("Authorization", "Bearer "+tok.AccessToken)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d body %s", rec.Code, rec.Body.String())
		}
	})
}
