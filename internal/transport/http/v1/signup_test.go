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
	"github.com/ostoul/ostoul-api/internal/bootstrap"
	"github.com/ostoul/ostoul-api/internal/platform/ratelimit"
	v1 "github.com/ostoul/ostoul-api/internal/transport/http/v1"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"golang.org/x/crypto/bcrypt"
)

type signupUserStore struct {
	byEmail map[string]auth.UserRecord
	tenant  string
	role    string
}

func (s *signupUserStore) FindByEmail(_ context.Context, email string) (auth.UserRecord, error) {
	u, ok := s.byEmail[strings.ToLower(email)]
	if !ok {
		return auth.UserRecord{}, apperr.NotFound("user")
	}
	return u, nil
}

func (s *signupUserStore) HasMembership(_ context.Context, _, _ string) (string, bool, error) {
	return s.role, true, nil
}

func (s *signupUserStore) PrimaryMembership(_ context.Context, _ string) (string, string, error) {
	return s.tenant, s.role, nil
}

func (s *signupUserStore) ListOrgs(_ context.Context, _ string) ([]auth.Org, error) {
	return []auth.Org{{ID: s.tenant, Name: "Org", Role: s.role}}, nil
}

func TestSignupCreatesTenantAndReturnsToken(t *testing.T) {
	store := &signupUserStore{byEmail: map[string]auth.UserRecord{}, role: auth.RoleAdmin}
	jwt := auth.NewJWTManager("test-secret", time.Hour)
	svc := &auth.AppService{Users: store, JWT: jwt}

	h := v1.NewHandler(v1.Dependencies{
		AuthSvc:       svc,
		SignupEnabled: true,
		Signup: func(_ context.Context, req bootstrap.SignupRequest) (bootstrap.SignupResult, error) {
			if req.TenantName == "" || req.Email == "" || req.Name == "" || req.Password == "" {
				return bootstrap.SignupResult{}, apperr.Validation("missing fields")
			}
			if !req.AcceptTerms {
				return bootstrap.SignupResult{}, apperr.Validation("terms required")
			}
			hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.MinCost)
			if err != nil {
				t.Fatal(err)
			}
			uid := "usr_signup"
			tid := "org_signup"
			store.byEmail[strings.ToLower(req.Email)] = auth.UserRecord{
				ID: uid, Email: req.Email, Name: req.Name, PasswordHash: string(hash), Status: "active", EmailVerified: true,
			}
			store.tenant = tid
			return bootstrap.SignupResult{TenantID: tid, UserID: uid, Email: req.Email}, nil
		},
	})

	body := `{"orgName":"Acme Fleet","email":"admin@acme.test","name":"Ada Admin","password":"a-very-long-secret","acceptTerms":true}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/signup", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		AccessToken string `json:"accessToken"`
		User        struct {
			TenantID string   `json:"tenantId"`
			Email    string   `json:"email"`
			Roles    []string `json:"roles"`
		} `json:"user"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatal(err)
	}
	if resp.AccessToken == "" || resp.User.TenantID != "org_signup" {
		t.Fatalf("unexpected response %+v", resp)
	}
	if resp.User.Email != "admin@acme.test" {
		t.Fatalf("email %s", resp.User.Email)
	}
}

func TestSignupRequiresAcceptTerms(t *testing.T) {
	called := false
	h := v1.NewHandler(v1.Dependencies{
		SignupEnabled: true,
		Signup: func(context.Context, bootstrap.SignupRequest) (bootstrap.SignupResult, error) {
			called = true
			return bootstrap.SignupResult{}, nil
		},
	})
	body := `{"orgName":"Acme","email":"a@b.c","name":"A","password":"a-very-long-secret"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/signup", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity && rec.Code != http.StatusBadRequest {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	if called {
		t.Fatal("Signup must not run without acceptTerms")
	}
}

func TestSignupRequiresVerification(t *testing.T) {
	h := v1.NewHandler(v1.Dependencies{
		SignupEnabled: true,
		Signup: func(context.Context, bootstrap.SignupRequest) (bootstrap.SignupResult, error) {
			return bootstrap.SignupResult{
				TenantID: "org_x", UserID: "usr_x", Email: "a@b.c", RequiresEmailVerification: true,
			}, nil
		},
	})
	body := `{"orgName":"Acme","email":"a@b.c","name":"A","password":"a-very-long-secret","acceptTerms":true}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/signup", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status %d", rec.Code)
	}
	var resp map[string]any
	_ = json.NewDecoder(rec.Body).Decode(&resp)
	if resp["requiresEmailVerification"] != true {
		t.Fatalf("%+v", resp)
	}
	if _, ok := resp["accessToken"]; ok {
		t.Fatal("should not issue token before verify")
	}
}

func TestSignupDisabled(t *testing.T) {
	h := v1.NewHandler(v1.Dependencies{SignupEnabled: false})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/signup", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status %d", rec.Code)
	}
}

func TestSignupDuplicateEmail(t *testing.T) {
	h := v1.NewHandler(v1.Dependencies{
		AuthSvc:       &auth.AppService{JWT: auth.NewJWTManager("x", time.Hour)},
		SignupEnabled: true,
		Signup: func(context.Context, bootstrap.SignupRequest) (bootstrap.SignupResult, error) {
			return bootstrap.SignupResult{}, bootstrap.MapSignupError(bootstrap.ErrEmailExists)
		},
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/signup", strings.NewReader(
		`{"orgName":"Acme","email":"a@b.c","name":"A","password":"a-very-long-secret","acceptTerms":true}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
}

func TestSignupRateLimited(t *testing.T) {
	lim := ratelimit.New(time.Minute, 1)
	h := v1.NewHandler(v1.Dependencies{
		AuthSvc:          &auth.AppService{JWT: auth.NewJWTManager("x", time.Hour)},
		SignupEnabled:    true,
		AuthLoginLimiter: lim,
		Signup: func(context.Context, bootstrap.SignupRequest) (bootstrap.SignupResult, error) {
			return bootstrap.SignupResult{TenantID: "org", UserID: "usr"}, nil
		},
	})
	body := `{"orgName":"Acme","email":"a@b.c","name":"A","password":"a-very-long-secret","acceptTerms":true}`
	for i := 0; i < 2; i++ {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/signup", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.RemoteAddr = "1.2.3.4:99"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if i == 0 && rec.Code == http.StatusTooManyRequests {
			t.Fatal("first attempt should not be rate limited")
		}
		if i == 1 && rec.Code != http.StatusTooManyRequests {
			t.Fatalf("second status %d", rec.Code)
		}
	}
}

func TestMapSignupError(t *testing.T) {
	err := bootstrap.MapSignupError(bootstrap.Validate(bootstrap.Options{
		TenantName: "X", Email: "a@b.c", Name: "N", Password: "short",
	}))
	ae, ok := err.(*apperr.Error)
	if !ok || ae.Code != apperr.CodeValidationFailed {
		t.Fatalf("got %v", err)
	}
}

func TestHTTPSignupRejectsMissingTerms(t *testing.T) {
	fn := bootstrap.HTTPSignup(bootstrap.SignupDeps{})
	_, err := fn(context.Background(), bootstrap.SignupRequest{
		TenantName: "Acme", Email: "a@b.c", Name: "A", Password: "a-very-long-secret",
	})
	ae, ok := err.(*apperr.Error)
	if !ok || ae.Code != apperr.CodeValidationFailed {
		t.Fatalf("got %v", err)
	}
}
