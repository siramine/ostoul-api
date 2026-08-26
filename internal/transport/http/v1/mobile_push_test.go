package v1_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/school"
	v1 "github.com/ostoul/ostoul-api/internal/transport/http/v1"
)

func TestOrgPushTokenRegister(t *testing.T) {
	jwt := auth.NewJWTManager("test-secret-at-least-32-bytes-long!!", time.Hour)
	tok, err := jwt.Sign(auth.Principal{
		UserID: "user_admin", TenantID: "org_atlas", Email: "a@b.c",
		Roles: []string{auth.RoleAdmin},
	})
	if err != nil {
		t.Fatal(err)
	}
	h := v1.NewHandler(v1.Dependencies{Auth: jwt, School: newMemSchool()})

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/me/push-tokens",
		strings.NewReader(`{"platform":"android","token":"fcm-mgr-1","appId":"fleet_manager"}`))
	req.Header.Set("Authorization", "Bearer "+tok.AccessToken)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d body %s", rec.Code, rec.Body.String())
	}
	var pt school.PushToken
	if err := json.Unmarshal(rec.Body.Bytes(), &pt); err != nil {
		t.Fatal(err)
	}
	if pt.AppID != school.PushAppFleetManager || pt.SubjectType != school.PushSubjectUser || pt.SubjectID != "user_admin" {
		t.Fatalf("unexpected token %#v", pt)
	}

	req = httptest.NewRequest(http.MethodPost, "/api/v1/auth/me/push-tokens",
		strings.NewReader(`{"platform":"ios","token":"apns-1","appId":"school_parent"}`))
	req.Header.Set("Authorization", "Bearer "+tok.AccessToken)
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("school_parent on org route expected 422, got %d body %s", rec.Code, rec.Body.String())
	}

	drvTok, err := jwt.Sign(auth.Principal{
		UserID: "user_driver", TenantID: "org_atlas", Email: "d@b.c",
		Roles: []string{auth.RoleDriver}, DriverID: "drv_1",
	})
	if err != nil {
		t.Fatal(err)
	}
	req = httptest.NewRequest(http.MethodPost, "/api/v1/auth/me/push-tokens",
		strings.NewReader(`{"platform":"ios","token":"apns-drv","appId":"ostoul_driver"}`))
	req.Header.Set("Authorization", "Bearer "+drvTok.AccessToken)
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("driver org push expected 201, got %d body %s", rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &pt); err != nil {
		t.Fatal(err)
	}
	if pt.AppID != school.PushAppOstoulDriver || pt.SubjectType != school.PushSubjectDriver {
		t.Fatalf("driver token %#v", pt)
	}
}
