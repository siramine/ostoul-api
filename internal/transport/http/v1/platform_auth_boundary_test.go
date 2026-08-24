package v1_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/platformcontrol"
	platformauth "github.com/ostoul/ostoul-api/internal/platformcontrol/auth"
	v1 "github.com/ostoul/ostoul-api/internal/transport/http/v1"
)

func TestPlatformAuthBoundaryRejectsCrossAudience(t *testing.T) {
	secret := "boundary-test-secret"
	tenantJWT := auth.NewJWTManager(secret, time.Hour)
	platformJWT := platformauth.NewJWTManager(secret, platformcontrol.DefaultAccessTTL)

	tenantTok, err := tenantJWT.Sign(auth.Principal{
		UserID: "user_admin", TenantID: "org_atlas", Email: "admin@atlas.ma", Roles: []string{auth.RoleAdmin},
	})
	if err != nil {
		t.Fatal(err)
	}
	platformTok, err := platformJWT.Sign(platformcontrol.Principal{
		OperatorID: "pop_test", Email: "ops@ostoul.com", Name: "Ops", Roles: []string{platformcontrol.RoleOwner}, MFAVerified: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	h := v1.NewHandler(v1.Dependencies{
		Auth:                  tenantJWT,
		PlatformEnabled:       true,
		PlatformAuth:          &platformauth.AppService{JWT: platformJWT},
		PlatformAuthenticator: platformJWT,
	})

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/platform/auth/me", nil)
	req.Header.Set("Authorization", "Bearer "+tenantTok.AccessToken)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("tenant JWT on platform route: status %d body %s", rec.Code, rec.Body.String())
	}

	rec2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodGet, "/api/v1/fleets", nil)
	req2.Header.Set("Authorization", "Bearer "+platformTok.AccessToken)
	h.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusUnauthorized {
		t.Fatalf("platform JWT on tenant route: status %d body %s", rec2.Code, rec2.Body.String())
	}
}

func TestPlatformAuthBoundaryRejectsAPIKeyOnPlatformRoute(t *testing.T) {
	platformJWT := platformauth.NewJWTManager("boundary-test-secret", platformcontrol.DefaultAccessTTL)
	h := v1.NewHandler(v1.Dependencies{
		PlatformEnabled:       true,
		PlatformAuth:          &platformauth.AppService{JWT: platformJWT},
		PlatformAuthenticator: platformJWT,
	})

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/platform/auth/me", nil)
	req.Header.Set("X-Api-Key", "ostoul_test_key")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("api key on platform route: status %d", rec.Code)
	}
}
