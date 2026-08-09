package v1_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/app/memory"
	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/catalog"
	"github.com/ostoul/ostoul-api/internal/devices"
	v1 "github.com/ostoul/ostoul-api/internal/transport/http/v1"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

type captureAudit struct {
	entries []catalog.AuditEntry
}

func (c *captureAudit) InsertAudit(_ context.Context, tenantID string, e catalog.AuditEntry) (catalog.AuditEntry, error) {
	e.TenantID = tenantID
	c.entries = append(c.entries, e)
	return e, nil
}

type stubDeviceCommands struct {
	calls []string
}

func (s *stubDeviceCommands) Send(_ context.Context, ostoulDeviceID, commandType string, _ map[string]any) (string, error) {
	s.calls = append(s.calls, ostoulDeviceID+":"+commandType)
	return "cmd-1", nil
}

func (s *stubDeviceCommands) EnsureDevice(context.Context, string, string) (string, error) {
	return "42", nil
}

func deviceCommandTestEnv(t *testing.T, cmds devices.CommandPort) (
	*v1.Handler, *memory.DeviceService, *captureAudit, string, string,
) {
	t.Helper()
	jwt := auth.NewJWTManager("device-cmd-test-secret", time.Hour)
	tok, err := jwt.Sign(auth.Principal{
		UserID: "usr_a", TenantID: "org_a", Email: "a@example.com", Roles: []string{auth.RoleAdmin},
	})
	if err != nil {
		t.Fatal(err)
	}
	devs := memory.NewDeviceService()
	devs.Commands = cmds
	d, err := devs.Provision(context.Background(), "org_a", "350000000000001", "SN-1", "Teltonika")
	if err != nil {
		t.Fatal(err)
	}
	aud := &captureAudit{}
	h := v1.NewHandler(v1.Dependencies{
		Auth:    jwt,
		Devices: devs,
		Audit:   aud,
		Billing: planBilling{planByTenant: map[string]string{"org_a": "enterprise"}},
		Membership: memMembership{roles: map[string]map[string]string{
			"usr_a": {"org_a": auth.RoleAdmin},
		}},
	})
	return h, devs, aud, tok.AccessToken, d.ID
}

func TestDeviceConfigureRebootFailClosedWithoutTraccar(t *testing.T) {
	h, _, aud, token, deviceID := deviceCommandTestEnv(t, nil)

	for _, path := range []string{
		"/api/v1/devices/" + deviceID + "/configure",
		"/api/v1/devices/" + deviceID + "/reboot",
	} {
		body := "{}"
		if strings.HasSuffix(path, "/configure") {
			body = `{"interval":60}`
		}
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("%s: status=%d body=%s", path, rec.Code, rec.Body.String())
		}
		var payload map[string]any
		if err := json.NewDecoder(rec.Body).Decode(&payload); err != nil {
			t.Fatal(err)
		}
		if payload["accepted"] == true {
			t.Fatalf("%s: must not return accepted:true when Traccar unconfigured", path)
		}
		errObj, _ := payload["error"].(map[string]any)
		if errObj == nil || errObj["code"] != string(apperr.CodeUnavailable) {
			t.Fatalf("%s: want unavailable error, got %+v", path, payload)
		}
	}
	if len(aud.entries) != 0 {
		t.Fatalf("fail-closed path must not audit success, got %+v", aud.entries)
	}
}

func TestDeviceConfigureRebootAuditsWhenTraccarConfigured(t *testing.T) {
	cmds := &stubDeviceCommands{}
	h, _, aud, token, deviceID := deviceCommandTestEnv(t, cmds)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/devices/"+deviceID+"/configure", strings.NewReader(`{"interval":30}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("configure status=%d body=%s", rec.Code, rec.Body.String())
	}
	var cfgResp map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&cfgResp); err != nil {
		t.Fatal(err)
	}
	if cfgResp["accepted"] != true {
		t.Fatalf("configure response %+v", cfgResp)
	}

	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/devices/"+deviceID+"/reboot", nil)
	req2.Header.Set("Authorization", "Bearer "+token)
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusAccepted {
		t.Fatalf("reboot status=%d body=%s", rec2.Code, rec2.Body.String())
	}

	if len(cmds.calls) != 2 {
		t.Fatalf("command calls=%v", cmds.calls)
	}
	if len(aud.entries) != 2 {
		t.Fatalf("audit entries=%+v", aud.entries)
	}
	if aud.entries[0].Action != "device.configure" || aud.entries[0].Entity != deviceID {
		t.Fatalf("configure audit %+v", aud.entries[0])
	}
	if aud.entries[1].Action != "device.reboot" || aud.entries[1].Entity != deviceID {
		t.Fatalf("reboot audit %+v", aud.entries[1])
	}
}
