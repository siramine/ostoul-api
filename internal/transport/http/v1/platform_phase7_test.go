package v1_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/alerts"
	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/devices"
	"github.com/ostoul/ostoul-api/internal/platformcontrol"
	platformauth "github.com/ostoul/ostoul-api/internal/platformcontrol/auth"
	"github.com/ostoul/ostoul-api/internal/telemetry"
	v1 "github.com/ostoul/ostoul-api/internal/transport/http/v1"
	"github.com/ostoul/ostoul-api/internal/vehicles"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/paging"
)

type phase7MemSessions struct {
	mu   sync.Mutex
	byID map[string]platformcontrol.SupportSession
}

func (m *phase7MemSessions) ensure() {
	if m.byID == nil {
		m.byID = map[string]platformcontrol.SupportSession{}
	}
}

func (m *phase7MemSessions) Create(_ context.Context, in platformcontrol.CreateSupportSessionInput) (platformcontrol.SupportSession, error) {
	if err := platformcontrol.ValidateCreateSupportSession(in); err != nil {
		return platformcontrol.SupportSession{}, apperr.Validation(err.Error())
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure()
	for _, s := range m.byID {
		if s.OperatorID == in.OperatorID && platformcontrol.IsSupportSessionUsable(s, time.Now().UTC()) {
			return platformcontrol.SupportSession{}, apperr.Conflict("operator already has an active support session")
		}
	}
	now := time.Now().UTC()
	ttl := platformcontrol.NormalizeSupportTTL(in.TTLMinutes)
	s := platformcontrol.SupportSession{
		ID: "pss_1", OperatorID: in.OperatorID, TenantID: in.TenantID, TenantName: "Acme",
		Reason: in.Reason, Status: platformcontrol.SupportSessionActive,
		StartsAt: now, ExpiresAt: now.Add(ttl), TenantApprovalRef: in.TenantApprovalRef,
		CreatedAt: now, UpdatedAt: now,
	}
	m.byID[s.ID] = s
	return s, nil
}

func (m *phase7MemSessions) List(_ context.Context, f platformcontrol.SupportSessionListFilter) (paging.Result[platformcontrol.SupportSession], error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure()
	items := make([]platformcontrol.SupportSession, 0, len(m.byID))
	for _, s := range m.byID {
		if f.OperatorID != "" && s.OperatorID != f.OperatorID {
			continue
		}
		if f.TenantID != "" && s.TenantID != f.TenantID {
			continue
		}
		if f.Status != "" && s.Status != f.Status {
			continue
		}
		items = append(items, s)
	}
	return paging.NewResult(items, len(items), f.Params), nil
}

func (m *phase7MemSessions) Get(_ context.Context, id string) (platformcontrol.SupportSession, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure()
	s, ok := m.byID[id]
	if !ok {
		return platformcontrol.SupportSession{}, apperr.NotFound("support session")
	}
	return s, nil
}

func (m *phase7MemSessions) RequireActive(ctx context.Context, id, operatorID string) (platformcontrol.SupportSession, error) {
	s, err := m.Get(ctx, id)
	if err != nil {
		return platformcontrol.SupportSession{}, err
	}
	if operatorID != "" && s.OperatorID != operatorID {
		return platformcontrol.SupportSession{}, apperr.Forbidden("support session belongs to another operator")
	}
	if !platformcontrol.IsSupportSessionUsable(s, time.Now().UTC()) {
		return platformcontrol.SupportSession{}, apperr.Forbidden("support session is not active")
	}
	return s, nil
}

func (m *phase7MemSessions) End(_ context.Context, id string, in platformcontrol.EndSupportSessionInput) (platformcontrol.SupportSession, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure()
	s, ok := m.byID[id]
	if !ok {
		return platformcontrol.SupportSession{}, apperr.NotFound("support session")
	}
	if s.Status != platformcontrol.SupportSessionActive {
		return platformcontrol.SupportSession{}, apperr.Conflict("support session is not active")
	}
	now := time.Now().UTC()
	s.Status = platformcontrol.SupportSessionEnded
	s.EndedAt = &now
	s.EndedByOperatorID = in.OperatorID
	s.UpdatedAt = now
	m.byID[id] = s
	return s, nil
}

func (m *phase7MemSessions) SetStartAuditID(_ context.Context, id, auditID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.byID[id]
	s.StartAuditID = auditID
	m.byID[id] = s
	return nil
}

func (m *phase7MemSessions) SetEndAuditID(_ context.Context, id, auditID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.byID[id]
	s.EndAuditID = auditID
	m.byID[id] = s
	return nil
}

func (m *phase7MemSessions) ActiveForOperator(_ context.Context, operatorID string) (platformcontrol.SupportSession, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure()
	for _, s := range m.byID {
		if s.OperatorID == operatorID && platformcontrol.IsSupportSessionUsable(s, time.Now().UTC()) {
			return s, nil
		}
	}
	return platformcontrol.SupportSession{}, apperr.NotFound("support session")
}

type phase7Vehicles struct{}

func (phase7Vehicles) Create(context.Context, string, vehicles.CreateInput) (vehicles.Vehicle, error) {
	return vehicles.Vehicle{}, apperr.Forbidden("not allowed")
}
func (phase7Vehicles) Get(context.Context, string, string) (vehicles.Vehicle, error) {
	return vehicles.Vehicle{}, apperr.NotFound("vehicle")
}
func (phase7Vehicles) List(_ context.Context, tenantID string, p paging.Params) (paging.Result[vehicles.Vehicle], error) {
	return paging.NewResult([]vehicles.Vehicle{{ID: "veh_1", TenantID: tenantID, Plate: "123"}}, 1, p), nil
}
func (phase7Vehicles) ListFiltered(ctx context.Context, tenantID string, p paging.Params, _ vehicles.ListFilter) (paging.Result[vehicles.Vehicle], error) {
	return (phase7Vehicles{}).List(ctx, tenantID, p)
}
func (phase7Vehicles) Update(context.Context, string, string, vehicles.UpdateInput) (vehicles.Vehicle, error) {
	return vehicles.Vehicle{}, apperr.Forbidden("not allowed")
}
func (phase7Vehicles) AssignDriver(context.Context, string, string, string) (vehicles.Vehicle, error) {
	return vehicles.Vehicle{}, apperr.Forbidden("not allowed")
}
func (phase7Vehicles) SetPhotoKey(context.Context, string, string, string) (vehicles.Vehicle, error) {
	return vehicles.Vehicle{}, apperr.Forbidden("not allowed")
}
func (phase7Vehicles) SoftDelete(context.Context, string, string) error {
	return apperr.Forbidden("not allowed")
}
func (phase7Vehicles) Restore(context.Context, string, string) error {
	return apperr.Forbidden("not allowed")
}

type phase7Devices struct{}

func (phase7Devices) Provision(context.Context, string, string, string, string) (devices.Device, error) {
	return devices.Device{}, apperr.Forbidden("not allowed")
}
func (phase7Devices) Get(context.Context, string, string) (devices.Device, error) {
	return devices.Device{}, apperr.NotFound("device")
}
func (phase7Devices) GetByIMEI(context.Context, string, string) (devices.Device, error) {
	return devices.Device{}, apperr.NotFound("device")
}
func (phase7Devices) List(_ context.Context, tenantID string) ([]devices.Device, error) {
	return []devices.Device{{ID: "dev_1", TenantID: tenantID}}, nil
}
func (phase7Devices) Configure(context.Context, string, string, map[string]any) (devices.Device, error) {
	return devices.Device{}, apperr.Forbidden("not allowed")
}
func (phase7Devices) Reboot(context.Context, string, string) (devices.Device, error) {
	return devices.Device{}, apperr.Forbidden("not allowed")
}
func (phase7Devices) Assign(context.Context, string, string, string, string, string) (devices.Device, error) {
	return devices.Device{}, apperr.Forbidden("not allowed")
}
func (phase7Devices) Unassign(context.Context, string, string, string, string) (devices.Device, error) {
	return devices.Device{}, apperr.Forbidden("not allowed")
}
func (phase7Devices) ListAssignments(context.Context, string, string) ([]devices.Assignment, error) {
	return nil, nil
}
func (phase7Devices) EnsureMapping(context.Context, string, string) (devices.Device, error) {
	return devices.Device{}, apperr.Forbidden("not allowed")
}
func (phase7Devices) EnsureMobileDriver(context.Context, string, string) (devices.Device, error) {
	return devices.Device{}, apperr.Forbidden("not allowed")
}
func (phase7Devices) FreshestHardwareLastMessage(context.Context, string, string) (time.Time, error) {
	return time.Time{}, nil
}
func (phase7Devices) SoftDelete(context.Context, string, string) error {
	return apperr.Forbidden("not allowed")
}
func (phase7Devices) Restore(context.Context, string, string) error {
	return apperr.Forbidden("not allowed")
}

type phase7Positions struct{}

func (phase7Positions) ListLatest(_ context.Context, tenantID string, _ int) ([]telemetry.Position, error) {
	return []telemetry.Position{{TenantID: tenantID, Lat: 33.5, Lng: -7.6}}, nil
}
func (phase7Positions) LatestForVehicle(context.Context, string, string) (telemetry.Position, error) {
	return telemetry.Position{}, apperr.NotFound("position")
}

type phase7Alerts struct{}

func (phase7Alerts) List(_ context.Context, tenantID string, p paging.Params, _ alerts.Status) (paging.Result[alerts.Alert], error) {
	return paging.NewResult([]alerts.Alert{{ID: "al_1", TenantID: tenantID}}, 1, p), nil
}
func (phase7Alerts) Get(context.Context, string, string) (alerts.Alert, error) {
	return alerts.Alert{}, apperr.NotFound("alert")
}
func (phase7Alerts) Acknowledge(context.Context, string, string, string) (alerts.Alert, error) {
	return alerts.Alert{}, apperr.Forbidden("not allowed")
}
func (phase7Alerts) Resolve(context.Context, string, string, string) (alerts.Alert, error) {
	return alerts.Alert{}, apperr.Forbidden("not allowed")
}
func (phase7Alerts) Assign(context.Context, string, string, string) (alerts.Alert, error) {
	return alerts.Alert{}, apperr.Forbidden("not allowed")
}
func (phase7Alerts) SetNotes(context.Context, string, string, string) (alerts.Alert, error) {
	return alerts.Alert{}, apperr.Forbidden("not allowed")
}

func phase7Handler(t *testing.T, sessions *phase7MemSessions, audit *phase6MemAudit) (*v1.Handler, *platformauth.JWTManager, platformcontrol.Principal) {
	t.Helper()
	jwt := platformauth.NewJWTManager("phase7-test-secret", platformcontrol.DefaultAccessTTL)
	p := platformcontrol.Principal{
		OperatorID: "pop_support", Email: "support@ostoul.com", Name: "Support",
		Roles: []string{platformcontrol.RoleSupport}, MFAVerified: true,
	}
	if audit == nil {
		audit = &phase6MemAudit{}
	}
	h := v1.NewHandler(v1.Dependencies{
		PlatformEnabled:         true,
		PlatformAuth:            &platformauth.AppService{JWT: jwt},
		PlatformAuthenticator:   jwt,
		PlatformAuditor:         audit,
		PlatformAuditLog:        audit,
		PlatformSupportSessions: sessions,
		Vehicles:                phase7Vehicles{},
		Devices:                 phase7Devices{},
		Positions:               phase7Positions{},
		Alerts:                  phase7Alerts{},
	})
	return h, jwt, p
}

func TestPlatformSupportSessionCreateRequiresStepUpAndAudits(t *testing.T) {
	sessions := &phase7MemSessions{}
	audit := &phase6MemAudit{}
	h, jwt, p := phase7Handler(t, sessions, audit)
	tok, _ := jwt.Sign(p)
	access := tok.AccessToken
	step := stepUpHeader(t, jwt, p)

	body := []byte(`{"tenantId":"org_acme","reason":"Ticket #99 connectivity"}`)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/platform/support/sessions", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+access)
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("without step-up: status %d body %s", rec.Code, rec.Body.String())
	}

	rec2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/platform/support/sessions", bytes.NewReader(body))
	req2.Header.Set("Authorization", "Bearer "+access)
	req2.Header.Set("Content-Type", "application/json")
	req2.Header.Set(platformauth.HeaderMFAStepUp, step)
	h.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusCreated {
		t.Fatalf("create: status %d body %s", rec2.Code, rec2.Body.String())
	}
	found := false
	for _, e := range audit.entries {
		if e.Action == "platform.support.session.start" {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("expected start audit")
	}
}

func TestPlatformSupportProxyRequiresActiveOwnSession(t *testing.T) {
	sessions := &phase7MemSessions{byID: map[string]platformcontrol.SupportSession{
		"pss_live": {
			ID: "pss_live", OperatorID: "pop_support", TenantID: "org_acme",
			Status: platformcontrol.SupportSessionActive, ExpiresAt: time.Now().UTC().Add(time.Hour),
		},
		"pss_other": {
			ID: "pss_other", OperatorID: "pop_other", TenantID: "org_other",
			Status: platformcontrol.SupportSessionActive, ExpiresAt: time.Now().UTC().Add(time.Hour),
		},
		"pss_ended": {
			ID: "pss_ended", OperatorID: "pop_support", TenantID: "org_acme",
			Status: platformcontrol.SupportSessionEnded, ExpiresAt: time.Now().UTC().Add(time.Hour),
		},
	}}
	h, jwt, p := phase7Handler(t, sessions, nil)
	tok, _ := jwt.Sign(p)
	access := tok.AccessToken

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/platform/support/sessions/pss_live/vehicles", nil)
	req.Header.Set("Authorization", "Bearer "+access)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("own active proxy: status %d body %s", rec.Code, rec.Body.String())
	}

	rec2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodGet, "/api/v1/platform/support/sessions/pss_other/vehicles", nil)
	req2.Header.Set("Authorization", "Bearer "+access)
	h.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusForbidden {
		t.Fatalf("other operator session: status %d", rec2.Code)
	}

	rec3 := httptest.NewRecorder()
	req3 := httptest.NewRequest(http.MethodGet, "/api/v1/platform/support/sessions/pss_ended/vehicles", nil)
	req3.Header.Set("Authorization", "Bearer "+access)
	h.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusForbidden {
		t.Fatalf("ended session proxy: status %d", rec3.Code)
	}
}

func TestPlatformSupportCannotEscalateToImmobilizeOrTenantJWT(t *testing.T) {
	sessions := &phase7MemSessions{byID: map[string]platformcontrol.SupportSession{
		"pss_live": {
			ID: "pss_live", OperatorID: "pop_support", TenantID: "org_acme",
			Status: platformcontrol.SupportSessionActive, ExpiresAt: time.Now().UTC().Add(time.Hour),
		},
	}}
	secret := "phase7-boundary-secret"
	tenantJWT := auth.NewJWTManager(secret, time.Hour)
	platformJWT := platformauth.NewJWTManager(secret, platformcontrol.DefaultAccessTTL)
	p := platformcontrol.Principal{
		OperatorID: "pop_support", Email: "support@ostoul.com", Name: "Support",
		Roles: []string{platformcontrol.RoleSupport}, MFAVerified: true,
	}
	h := v1.NewHandler(v1.Dependencies{
		Auth:                    tenantJWT,
		PlatformEnabled:         true,
		PlatformAuth:            &platformauth.AppService{JWT: platformJWT},
		PlatformAuthenticator:   platformJWT,
		PlatformSupportSessions: sessions,
		Vehicles:                phase7Vehicles{},
	})
	tok, _ := platformJWT.Sign(p)
	access := tok.AccessToken

	// No immobilize / export / GDPR proxies under support sessions.
	for _, path := range []string{
		"/api/v1/platform/support/sessions/pss_live/immobilize",
		"/api/v1/platform/support/sessions/pss_live/exports",
		"/api/v1/platform/support/sessions/pss_live/gdpr",
		"/api/v1/platform/support/sessions/pss_live/mint-token",
	} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader([]byte(`{}`)))
		req.Header.Set("Authorization", "Bearer "+access)
		req.Header.Set("Content-Type", "application/json")
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound && rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("%s: expected 404/405 got %d", path, rec.Code)
		}
	}

	// Tenant JWT still rejected on platform support routes.
	tenantTok, err := tenantJWT.Sign(auth.Principal{
		UserID: "user_admin", TenantID: "org_acme", Email: "admin@acme.ma", Roles: []string{auth.RoleAdmin},
	})
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/platform/support/sessions", nil)
	req.Header.Set("Authorization", "Bearer "+tenantTok.AccessToken)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("tenant JWT on support list: status %d", rec.Code)
	}

	// Billing role cannot create support sessions (no platform.support).
	billing := platformcontrol.Principal{
		OperatorID: "pop_bill", Email: "bill@ostoul.com", Name: "Bill",
		Roles: []string{platformcontrol.RoleBilling}, MFAVerified: true,
	}
	billPair, _ := platformJWT.Sign(billing)
	billTok := billPair.AccessToken
	step := stepUpHeader(t, platformJWT, billing)
	rec2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/platform/support/sessions",
		bytes.NewReader([]byte(`{"tenantId":"org_acme","reason":"nope"}`)))
	req2.Header.Set("Authorization", "Bearer "+billTok)
	req2.Header.Set("Content-Type", "application/json")
	req2.Header.Set(platformauth.HeaderMFAStepUp, step)
	h.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusForbidden {
		t.Fatalf("billing create support: status %d", rec2.Code)
	}
}

func TestPlatformSupportSessionEndAudits(t *testing.T) {
	sessions := &phase7MemSessions{byID: map[string]platformcontrol.SupportSession{
		"pss_live": {
			ID: "pss_live", OperatorID: "pop_support", TenantID: "org_acme",
			Status: platformcontrol.SupportSessionActive, ExpiresAt: time.Now().UTC().Add(time.Hour),
		},
	}}
	audit := &phase6MemAudit{}
	h, jwt, p := phase7Handler(t, sessions, audit)
	tok, _ := jwt.Sign(p)
	access := tok.AccessToken
	step := stepUpHeader(t, jwt, p)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/platform/support/sessions/pss_live/end",
		bytes.NewReader([]byte(`{"reason":"Done"}`)))
	req.Header.Set("Authorization", "Bearer "+access)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(platformauth.HeaderMFAStepUp, step)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("end: status %d body %s", rec.Code, rec.Body.String())
	}
	var got platformcontrol.SupportSession
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if got.Status != platformcontrol.SupportSessionEnded {
		t.Fatalf("status=%s", got.Status)
	}
	found := false
	for _, e := range audit.entries {
		if e.Action == "platform.support.session.end" {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("expected end audit")
	}
}
