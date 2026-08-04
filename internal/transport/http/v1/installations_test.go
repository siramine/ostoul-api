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
	"github.com/ostoul/ostoul-api/internal/installations"
	v1 "github.com/ostoul/ostoul-api/internal/transport/http/v1"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

type isolatingInstallations struct {
	byTenant map[string]map[string]installations.Session
}

func (s *isolatingInstallations) ensure(tenantID string) {
	if s.byTenant[tenantID] == nil {
		s.byTenant[tenantID] = map[string]installations.Session{}
	}
}

func (s *isolatingInstallations) Create(_ context.Context, tenantID, actorID string, in installations.CreateInput) (installations.Session, error) {
	s.ensure(tenantID)
	sess := installations.Session{
		ID:              "ins_" + tenantID + "_" + in.DeviceID,
		TenantID:        tenantID,
		DeviceID:        in.DeviceID,
		VehicleID:       in.VehicleID,
		InstallerUserID: actorID,
		Status:          installations.StatusDraft,
		Checklist:       installations.DefaultChecklist(),
		CreatedAt:       time.Now().UTC(),
		UpdatedAt:       time.Now().UTC(),
	}
	s.byTenant[tenantID][sess.ID] = sess
	return sess, nil
}

func (s *isolatingInstallations) Get(_ context.Context, tenantID, id string) (installations.Session, error) {
	s.ensure(tenantID)
	sess, ok := s.byTenant[tenantID][id]
	if !ok {
		return installations.Session{}, apperr.NotFound("installation")
	}
	return sess, nil
}

func (s *isolatingInstallations) List(_ context.Context, tenantID string, _ installations.ListFilter) ([]installations.Session, error) {
	s.ensure(tenantID)
	out := make([]installations.Session, 0, len(s.byTenant[tenantID]))
	for _, sess := range s.byTenant[tenantID] {
		out = append(out, sess)
	}
	return out, nil
}

func (s *isolatingInstallations) Start(ctx context.Context, tenantID, id, _ string) (installations.Session, error) {
	sess, err := s.Get(ctx, tenantID, id)
	if err != nil {
		return installations.Session{}, err
	}
	sess.Status = installations.StatusInProgress
	now := time.Now().UTC()
	sess.StartedAt = &now
	s.byTenant[tenantID][id] = sess
	return sess, nil
}

func (s *isolatingInstallations) UpdateStep(ctx context.Context, tenantID, id, _, _ string, _ installations.UpdateStepInput) (installations.Session, error) {
	return s.Get(ctx, tenantID, id)
}

func (s *isolatingInstallations) AddPhoto(ctx context.Context, tenantID, id, _ string) (installations.Session, error) {
	return s.Get(ctx, tenantID, id)
}

func (s *isolatingInstallations) RefreshSignals(ctx context.Context, tenantID, id string) (installations.Session, error) {
	return s.Get(ctx, tenantID, id)
}

func (s *isolatingInstallations) Complete(ctx context.Context, tenantID, id, _ string, in installations.CompleteInput) (installations.Session, error) {
	sess, err := s.Get(ctx, tenantID, id)
	if err != nil {
		return installations.Session{}, err
	}
	sess.Status = in.Result
	now := time.Now().UTC()
	sess.FinishedAt = &now
	s.byTenant[tenantID][id] = sess
	return sess, nil
}

func (s *isolatingInstallations) ReportKey(ctx context.Context, tenantID, id string) (string, error) {
	sess, err := s.Get(ctx, tenantID, id)
	if err != nil {
		return "", err
	}
	if sess.ReportKey == "" {
		return "", apperr.NotFound("report")
	}
	return sess.ReportKey, nil
}

func TestInstallationsEntitlementAndIsolation(t *testing.T) {
	jwt := auth.NewJWTManager("install-test-secret", time.Hour)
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
	svc := &isolatingInstallations{byTenant: map[string]map[string]installations.Session{}}
	// Seed org_b session that must not leak.
	svc.ensure("org_b")
	svc.byTenant["org_b"]["ins_secret"] = installations.Session{
		ID: "ins_secret", TenantID: "org_b", DeviceID: "dev_b", Status: installations.StatusDraft,
		Checklist: installations.DefaultChecklist(),
	}

	h := v1.NewHandler(v1.Dependencies{
		Auth:          jwt,
		Membership:    membership,
		Billing:       planBilling{planByTenant: map[string]string{"org_a": "professional", "org_b": "enterprise", "org_starter": "starter"}},
		Installations: svc,
	})

	t.Run("starter forbidden", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/installations", nil)
		req.Header.Set("Authorization", "Bearer "+tokStarter.AccessToken)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d body %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("create and list own tenant only", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/installations", strings.NewReader(`{"deviceId":"dev_a"}`))
		req.Header.Set("Authorization", "Bearer "+tokA.AccessToken)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("create status %d body %s", rec.Code, rec.Body.String())
		}
		var created installations.Session
		if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
			t.Fatal(err)
		}

		listReq := httptest.NewRequest(http.MethodGet, "/api/v1/installations", nil)
		listReq.Header.Set("Authorization", "Bearer "+tokA.AccessToken)
		listRec := httptest.NewRecorder()
		h.ServeHTTP(listRec, listReq)
		if listRec.Code != http.StatusOK {
			t.Fatalf("list status %d", listRec.Code)
		}
		var body struct {
			Items []installations.Session `json:"items"`
		}
		if err := json.Unmarshal(listRec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		for _, item := range body.Items {
			if item.ID == "ins_secret" || item.TenantID == "org_b" {
				t.Fatalf("cross-tenant leak %+v", item)
			}
		}
		if len(body.Items) < 1 {
			t.Fatal("expected at least one session")
		}

		// Cannot get org_b session via path even with X-Org-Id if not member of that session id under org_a.
		getReq := httptest.NewRequest(http.MethodGet, "/api/v1/installations/ins_secret", nil)
		getReq.Header.Set("Authorization", "Bearer "+tokA.AccessToken)
		getRec := httptest.NewRecorder()
		h.ServeHTTP(getRec, getReq)
		if getRec.Code != http.StatusNotFound {
			t.Fatalf("expected 404 for other tenant id, got %d", getRec.Code)
		}

		_ = created
	})
}
