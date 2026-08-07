package v1_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/platform/ratelimit"
	v1 "github.com/ostoul/ostoul-api/internal/transport/http/v1"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"golang.org/x/crypto/bcrypt"
)

func TestReadyChecksDatabase(t *testing.T) {
	h := v1.NewHandler(v1.Dependencies{
		ReadyCheck: func(context.Context) error {
			return errors.New("db down")
		},
	})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ready", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status %d", rec.Code)
	}

	hOK := v1.NewHandler(v1.Dependencies{
		ReadyCheck: func(context.Context) error { return nil },
	})
	recOK := httptest.NewRecorder()
	hOK.ServeHTTP(recOK, httptest.NewRequest(http.MethodGet, "/api/v1/ready", nil))
	if recOK.Code != http.StatusOK {
		t.Fatalf("status %d", recOK.Code)
	}
}

func TestMetricsNotOnPublicMux(t *testing.T) {
	h := v1.NewHandler(v1.Dependencies{})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rec.Code == http.StatusOK {
		t.Fatal("/metrics must not be registered on the public API mux")
	}
}

func TestLoginRateLimit(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("password"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	users := &stubUsers{
		byEmail: map[string]auth.UserRecord{
			"u@example.com": {
				ID: "user_1", Email: "u@example.com", PasswordHash: string(hash), Status: "active",
			},
		},
		primary: map[string]struct{ tenant, role string }{
			"user_1": {tenant: "org_1", role: "Admin"},
		},
	}
	svc := &auth.AppService{
		Users: users,
		JWT:   auth.NewJWTManager("test-secret-for-rate-limit-tests", time.Hour),
	}
	h := v1.NewHandler(v1.Dependencies{
		AuthSvc:          svc,
		AuthLoginLimiter: ratelimit.New(time.Minute, 3),
	})
	body := `{"email":"u@example.com","password":"wrong"}`
	for i := 0; i < 3; i++ {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.RemoteAddr = "203.0.113.10:1234"
		h.ServeHTTP(rec, req)
		if rec.Code == http.StatusTooManyRequests {
			t.Fatalf("hit %d should not be rate limited yet", i)
		}
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "203.0.113.10:1234"
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429, got %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestLoginRejectsDisabledViaHTTP(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("password"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	users := &stubUsers{
		byEmail: map[string]auth.UserRecord{
			"u@example.com": {
				ID: "user_1", Email: "u@example.com", PasswordHash: string(hash), Status: "disabled",
			},
		},
		primary: map[string]struct{ tenant, role string }{
			"user_1": {tenant: "org_1", role: "Admin"},
		},
	}
	svc := &auth.AppService{
		Users: users,
		JWT:   auth.NewJWTManager("test-secret-for-status-tests", time.Hour),
	}
	h := v1.NewHandler(v1.Dependencies{AuthSvc: svc})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{"email":"u@example.com","password":"password"}`))
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
	var env apperr.Envelope
	_ = json.Unmarshal(rec.Body.Bytes(), &env)
	if env.Error == nil || env.Error.Code != apperr.CodeUnauthorized {
		t.Fatalf("unexpected body %s", rec.Body.String())
	}
}

type stubUsers struct {
	byEmail map[string]auth.UserRecord
	primary map[string]struct{ tenant, role string }
}

func (s *stubUsers) FindByEmail(_ context.Context, email string) (auth.UserRecord, error) {
	u, ok := s.byEmail[email]
	if !ok {
		return auth.UserRecord{}, errors.New("not found")
	}
	return u, nil
}

func (s *stubUsers) PrimaryMembership(_ context.Context, userID string) (string, string, error) {
	m, ok := s.primary[userID]
	if !ok {
		return "", "", errors.New("none")
	}
	return m.tenant, m.role, nil
}

func (s *stubUsers) ListOrgs(context.Context, string) ([]auth.Org, error) { return nil, nil }
func (s *stubUsers) HasMembership(context.Context, string, string) (string, bool, error) {
	return "", false, nil
}
