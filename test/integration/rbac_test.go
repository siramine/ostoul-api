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
	"github.com/ostoul/ostoul-api/internal/platform/db"
	"github.com/ostoul/ostoul-api/internal/platform/migrate"
	v1 "github.com/ostoul/ostoul-api/internal/transport/http/v1"
)

func TestViewerForbiddenOnMutations(t *testing.T) {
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
	h := v1.NewHandler(v1.Dependencies{
		Auth:       jwt,
		AuthSvc:    authSvc,
		Membership: users,
		Fleets:     &fleetspg.FleetService{Repo: &fleetspg.FleetRepo{Pool: pool}},
	})

	loginBody, _ := json.Marshal(map[string]string{
		"email":    "viewer@atlas-transport.ma",
		"password": "password",
	})
	loginReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(loginBody))
	loginReq.Header.Set("Content-Type", "application/json")
	loginRec := httptest.NewRecorder()
	h.ServeHTTP(loginRec, loginReq)
	if loginRec.Code != http.StatusOK {
		t.Fatalf("viewer login status %d body %s", loginRec.Code, loginRec.Body.String())
	}
	var loginResp struct {
		AccessToken string `json:"accessToken"`
	}
	if err := json.Unmarshal(loginRec.Body.Bytes(), &loginResp); err != nil {
		t.Fatal(err)
	}

	getReq := httptest.NewRequest(http.MethodGet, "/api/v1/fleets", nil)
	getReq.Header.Set("Authorization", "Bearer "+loginResp.AccessToken)
	getRec := httptest.NewRecorder()
	h.ServeHTTP(getRec, getReq)
	if getRec.Code != http.StatusOK {
		t.Fatalf("viewer GET fleets status %d body %s", getRec.Code, getRec.Body.String())
	}

	createBody, _ := json.Marshal(map[string]string{"name": "Forbidden Fleet", "region": "test"})
	postReq := httptest.NewRequest(http.MethodPost, "/api/v1/fleets", bytes.NewReader(createBody))
	postReq.Header.Set("Authorization", "Bearer "+loginResp.AccessToken)
	postReq.Header.Set("Content-Type", "application/json")
	postRec := httptest.NewRecorder()
	h.ServeHTTP(postRec, postReq)
	if postRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d body %s", postRec.Code, postRec.Body.String())
	}
}
