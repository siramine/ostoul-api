package v1_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/auth"
	v1 "github.com/ostoul/ostoul-api/internal/transport/http/v1"
	"golang.org/x/crypto/bcrypt"
)

func TestSessionCookiesRefreshAndCSRF(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("password"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	users := &stubUsers{
		byEmail: map[string]auth.UserRecord{
			"u@example.com": {
				ID: "user_1", Email: "u@example.com", Name: "U", PasswordHash: string(hash),
				Status: "active", EmailVerified: true,
			},
		},
		byID: map[string]auth.UserRecord{},
		primary: map[string]struct{ tenant, role string }{
			"user_1": {tenant: "org_1", role: "Admin"},
		},
		membership: map[string]map[string]string{
			"user_1": {"org_1": "Admin"},
		},
	}
	users.byID["user_1"] = users.byEmail["u@example.com"]

	refreshStore := auth.NewMemoryRefreshStore()
	svc := &auth.AppService{
		Users: users, Passwords: users,
		JWT: auth.NewJWTManager("test-secret-session-cookies-32b", time.Hour),
		Refresh: refreshStore, RefreshTTL: 24 * time.Hour,
	}
	h := v1.NewHandler(v1.Dependencies{
		AuthSvc:        svc,
		SessionCookies: true,
		Env:            "development",
	})

	// Login sets cookie + body refresh.
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{"email":"u@example.com","password":"password"}`))
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("login status %d body %s", rec.Code, rec.Body.String())
	}
	var loginBody map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &loginBody); err != nil {
		t.Fatal(err)
	}
	refresh, _ := loginBody["refreshToken"].(string)
	if refresh == "" {
		t.Fatal("expected refreshToken in body")
	}
	cookie := firstCookie(rec, "ostoul_refresh")
	if cookie == nil || cookie.Value != refresh {
		t.Fatalf("expected Set-Cookie ostoul_refresh=%s got %#v", refresh, cookie)
	}

	// Cookie-only refresh requires CSRF header.
	recCSRF := httptest.NewRecorder()
	reqCSRF := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", nil)
	reqCSRF.AddCookie(&http.Cookie{Name: "ostoul_refresh", Value: refresh})
	h.ServeHTTP(recCSRF, reqCSRF)
	if recCSRF.Code != http.StatusForbidden {
		t.Fatalf("csrf status %d", recCSRF.Code)
	}

	recOK := httptest.NewRecorder()
	reqOK := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", nil)
	reqOK.AddCookie(&http.Cookie{Name: "ostoul_refresh", Value: refresh})
	reqOK.Header.Set("X-Ostoul-Requested-With", "OstoulWeb")
	h.ServeHTTP(recOK, reqOK)
	if recOK.Code != http.StatusOK {
		t.Fatalf("refresh status %d body %s", recOK.Code, recOK.Body.String())
	}
	var refreshed map[string]any
	if err := json.Unmarshal(recOK.Body.Bytes(), &refreshed); err != nil {
		t.Fatal(err)
	}
	if refreshed["accessToken"] == "" || refreshed["refreshToken"] == "" {
		t.Fatal("expected rotated tokens")
	}
	if refreshed["refreshToken"] == refresh {
		t.Fatal("expected refresh rotation")
	}
	newCookie := firstCookie(recOK, "ostoul_refresh")
	if newCookie == nil || newCookie.Value != refreshed["refreshToken"] {
		t.Fatal("expected rotated Set-Cookie")
	}

	// Body still works without cookie when cookies mode on.
	bodyRefresh, _ := refreshed["refreshToken"].(string)
	recBody := httptest.NewRecorder()
	reqBody := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", strings.NewReader(`{"refreshToken":"`+bodyRefresh+`"}`))
	reqBody.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(recBody, reqBody)
	if recBody.Code != http.StatusOK {
		t.Fatalf("body refresh status %d", recBody.Code)
	}
}

func TestSessionCookiesDisabledNoSetCookie(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("password"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	users := &stubUsers{
		byEmail: map[string]auth.UserRecord{
			"u@example.com": {
				ID: "user_1", Email: "u@example.com", PasswordHash: string(hash),
				Status: "active", EmailVerified: true,
			},
		},
		primary: map[string]struct{ tenant, role string }{
			"user_1": {tenant: "org_1", role: "Admin"},
		},
	}
	svc := &auth.AppService{
		Users: users, Passwords: users,
		JWT: auth.NewJWTManager("test-secret-session-cookies-off", time.Hour),
		Refresh: auth.NewMemoryRefreshStore(), RefreshTTL: time.Hour,
	}
	h := v1.NewHandler(v1.Dependencies{AuthSvc: svc, SessionCookies: false, Env: "development"})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{"email":"u@example.com","password":"password"}`))
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	if firstCookie(rec, "ostoul_refresh") != nil {
		t.Fatal("cookie must not be set when SessionCookies=false")
	}
}

func firstCookie(rec *httptest.ResponseRecorder, name string) *http.Cookie {
	for _, c := range rec.Result().Cookies() {
		if c.Name == name {
			return c
		}
	}
	return nil
}
