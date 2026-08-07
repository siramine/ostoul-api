//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/auth"
	authpg "github.com/ostoul/ostoul-api/internal/auth/postgres"
	fleetspg "github.com/ostoul/ostoul-api/internal/fleets/postgres"
	"github.com/ostoul/ostoul-api/internal/outbox"
	"github.com/ostoul/ostoul-api/internal/platform/db"
	"github.com/ostoul/ostoul-api/internal/platform/migrate"
	v1 "github.com/ostoul/ostoul-api/internal/transport/http/v1"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

func TestTenantIsolationIDOR(t *testing.T) {
	url := os.Getenv("OSTOUL_DATABASE_URL")
	if url == "" {
		t.Skip("OSTOUL_DATABASE_URL not set")
	}
	ctx := context.Background()
	dir := os.Getenv("OSTOUL_MIGRATIONS_DIR")
	if dir == "" {
		dir = "migrations"
	}
	if err := migrate.Up(url, dir); err != nil {
		t.Fatal(err)
	}
	pool, err := db.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	ensureDevSeedLogins(t, ctx, pool)

	jwt := auth.NewJWTManager("integration-test-secret", time.Hour)
	users := &authpg.UserRepo{Pool: pool}
	authSvc := &auth.AppService{Users: users, JWT: jwt, Authn: jwt}
	dlq := &outbox.DLQStore{Pool: pool}
	h := v1.NewHandler(v1.Dependencies{
		Auth:       jwt,
		AuthSvc:    authSvc,
		Membership: users,
		Fleets:     &fleetspg.FleetService{Repo: &fleetspg.FleetRepo{Pool: pool}},
		DLQ:        dlq,
	})

	login := func(email string) string {
		t.Helper()
		body, _ := json.Marshal(map[string]string{"email": email, "password": "password"})
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("login %s status %d body %s", email, rec.Code, rec.Body.String())
		}
		var resp struct {
			AccessToken string `json:"accessToken"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatal(err)
		}
		return resp.AccessToken
	}

	adminTok := login("admin@atlas-transport.ma")

	t.Run("x_org_id without membership is 403", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/fleets", nil)
		req.Header.Set("Authorization", "Bearer "+adminTok)
		req.Header.Set("X-Org-Id", "org_does_not_exist")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d body %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("dlq list is tenant scoped", func(t *testing.T) {
		foreignID := ids.New("dlq")
		_, err := pool.Exec(ctx, `
			INSERT INTO event_dlq (id, tenant_id, payload, reason, attempts, status, consumer_name)
			VALUES ($1, $2, $3::jsonb, $4, 1, $5, 'test')`,
			foreignID, "org_foreign", `{"tenantId":"org_foreign","type":"position.received"}`, "boom", outbox.DLQStatusPending)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			_, _ = pool.Exec(ctx, `DELETE FROM event_dlq WHERE id=$1`, foreignID)
		})

		req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/dlq?status=pending&limit=200", nil)
		req.Header.Set("Authorization", "Bearer "+adminTok)
		req.Header.Set("X-Org-Id", "org_atlas")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
		}
		var body struct {
			Items []struct {
				ID       string `json:"id"`
				TenantID string `json:"tenantId"`
			} `json:"items"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		for _, item := range body.Items {
			if item.ID == foreignID || item.TenantID == "org_foreign" {
				t.Fatalf("cross-tenant DLQ leak: %+v", item)
			}
			if item.TenantID != "" && item.TenantID != "org_atlas" {
				t.Fatalf("unexpected tenant %q", item.TenantID)
			}
		}
	})
}
