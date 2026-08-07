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
	"github.com/ostoul/ostoul-api/internal/platform/db"
	"github.com/ostoul/ostoul-api/internal/platform/migrate"
	v1 "github.com/ostoul/ostoul-api/internal/transport/http/v1"
)

func TestAuthLoginMeSmoke(t *testing.T) {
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
	authSvc := &auth.AppService{
		Users: &authpg.UserRepo{Pool: pool},
		JWT:   jwt,
		Authn: jwt,
	}
	h := v1.NewHandler(v1.Dependencies{
		Auth:    jwt,
		AuthSvc: authSvc,
	})

	loginBody, _ := json.Marshal(map[string]string{
		"email":    "dispatcher@atlas-transport.ma",
		"password": "password",
	})
	loginReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(loginBody))
	loginReq.Header.Set("Content-Type", "application/json")
	loginRec := httptest.NewRecorder()
	h.ServeHTTP(loginRec, loginReq)
	if loginRec.Code != http.StatusOK {
		t.Fatalf("login status %d body %s", loginRec.Code, loginRec.Body.String())
	}
	var loginResp struct {
		AccessToken string `json:"accessToken"`
		User        struct {
			UserID string   `json:"userId"`
			Email  string   `json:"email"`
			Roles  []string `json:"roles"`
		} `json:"user"`
	}
	if err := json.Unmarshal(loginRec.Body.Bytes(), &loginResp); err != nil {
		t.Fatal(err)
	}
	if loginResp.AccessToken == "" || loginResp.User.UserID != "user_dispatcher" {
		t.Fatalf("login resp %+v", loginResp)
	}

	meReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	meReq.Header.Set("Authorization", "Bearer "+loginResp.AccessToken)
	meRec := httptest.NewRecorder()
	h.ServeHTTP(meRec, meReq)
	if meRec.Code != http.StatusOK {
		t.Fatalf("me status %d body %s", meRec.Code, meRec.Body.String())
	}

	unauth := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	unauthRec := httptest.NewRecorder()
	h.ServeHTTP(unauthRec, unauth)
	if unauthRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", unauthRec.Code)
	}
}
