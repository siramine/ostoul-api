package v1_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/integrations"
	v1 "github.com/ostoul/ostoul-api/internal/transport/http/v1"
)

func TestIntegrationHubSummaryRequiresApiKeys(t *testing.T) {
	jwt := auth.NewJWTManager("int-hub-secret", time.Hour)
	tokStarter, _ := jwt.Sign(auth.Principal{
		UserID: "user_s", TenantID: "org_starter", Email: "s@example.com", Roles: []string{"Admin"},
	})
	tokPro, _ := jwt.Sign(auth.Principal{
		UserID: "user_p", TenantID: "org_pro", Email: "p@example.com", Roles: []string{"Admin"},
	})
	membership := memMembership{roles: map[string]map[string]string{
		"user_s": {"org_starter": "Admin"},
		"user_p": {"org_pro": "Admin"},
	}}
	h := v1.NewHandler(v1.Dependencies{
		Auth: jwt, Membership: membership,
		Billing: planBilling{planByTenant: map[string]string{"org_starter": "starter", "org_pro": "professional"}},
	})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/integrations/hub/summary", nil)
	req.Header.Set("Authorization", "Bearer "+tokStarter.AccessToken)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("starter status=%d body=%s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/api/v1/integrations/hub/summary", nil)
	req.Header.Set("Authorization", "Bearer "+tokPro.AccessToken)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("pro status=%d body=%s", rec.Code, rec.Body.String())
	}
	var sum integrations.HubSummary
	if err := json.Unmarshal(rec.Body.Bytes(), &sum); err != nil {
		t.Fatal(err)
	}
	if !sum.HasApiKeys {
		t.Fatal("expected hasApiKeys")
	}
}

func TestIntegrationApiKeyTemplates(t *testing.T) {
	jwt := auth.NewJWTManager("int-hub-secret", time.Hour)
	tokPro, _ := jwt.Sign(auth.Principal{
		UserID: "user_p", TenantID: "org_pro", Email: "p@example.com", Roles: []string{"Viewer"},
	})
	h := v1.NewHandler(v1.Dependencies{
		Auth: jwt,
		Membership: memMembership{roles: map[string]map[string]string{
			"user_p": {"org_pro": "Viewer"},
		}},
		Billing: planBilling{planByTenant: map[string]string{"org_pro": "professional"}},
	})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/integrations/api-key-templates", nil)
	req.Header.Set("Authorization", "Bearer "+tokPro.AccessToken)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var body struct {
		Templates []integrations.ApiKeyTemplate `json:"templates"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Templates) == 0 {
		t.Fatal("expected templates")
	}
}

func TestIntegrationPartnerGuide(t *testing.T) {
	jwt := auth.NewJWTManager("int-hub-secret", time.Hour)
	tokPro, _ := jwt.Sign(auth.Principal{
		UserID: "user_p", TenantID: "org_pro", Email: "p@example.com", Roles: []string{"Viewer"},
	})
	h := v1.NewHandler(v1.Dependencies{
		Auth: jwt,
		Membership: memMembership{roles: map[string]map[string]string{
			"user_p": {"org_pro": "Viewer"},
		}},
		Billing: planBilling{planByTenant: map[string]string{"org_pro": "professional"}},
	})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/integrations/hub/partner-guide", nil)
	req.Header.Set("Authorization", "Bearer "+tokPro.AccessToken)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var guide integrations.PartnerGuide
	if err := json.Unmarshal(rec.Body.Bytes(), &guide); err != nil {
		t.Fatal(err)
	}
	if len(guide.Sections) < 4 {
		t.Fatalf("sections=%d", len(guide.Sections))
	}
}
