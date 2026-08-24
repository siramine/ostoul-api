package v1_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/platformcontrol"
	platformauth "github.com/ostoul/ostoul-api/internal/platformcontrol/auth"
	v1 "github.com/ostoul/ostoul-api/internal/transport/http/v1"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"golang.org/x/crypto/bcrypt"
)

type selfServiceMemOps struct {
	mu   sync.Mutex
	byID map[string]platformcontrol.Operator
}

func (m *selfServiceMemOps) ensure() {
	if m.byID == nil {
		hash, _ := bcrypt.GenerateFromPassword([]byte("old-password-12"), bcrypt.MinCost)
		m.byID = map[string]platformcontrol.Operator{
			"pop_self": {
				ID: "pop_self", Email: "self@ostoul.com", Name: "Self",
				PasswordHash: string(hash), Roles: []string{platformcontrol.RoleSupport},
				Status: platformcontrol.StatusActive, MFAEnabled: true,
				MFASecret: "plain:JBSWY3DPEHPK3PXP",
			},
		}
	}
}

func (m *selfServiceMemOps) FindByEmail(_ context.Context, email string) (platformcontrol.Operator, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure()
	for _, op := range m.byID {
		if strings.EqualFold(op.Email, email) {
			return op, nil
		}
	}
	return platformcontrol.Operator{}, apperr.NotFound("platform operator")
}

func (m *selfServiceMemOps) FindByID(_ context.Context, id string) (platformcontrol.Operator, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure()
	op, ok := m.byID[id]
	if !ok {
		return platformcontrol.Operator{}, apperr.NotFound("platform operator")
	}
	return op, nil
}

func (m *selfServiceMemOps) UpdateLastLogin(_ context.Context, id string, at time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure()
	op := m.byID[id]
	op.LastLoginAt = &at
	m.byID[id] = op
	return nil
}

func (m *selfServiceMemOps) UpdatePasswordHash(_ context.Context, id, passwordHash string, clearResetRequired bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure()
	op := m.byID[id]
	op.PasswordHash = passwordHash
	if clearResetRequired {
		op.PasswordResetRequired = false
	}
	m.byID[id] = op
	return nil
}

func (m *selfServiceMemOps) SetPasswordResetRequired(_ context.Context, id string, required bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure()
	op := m.byID[id]
	op.PasswordResetRequired = required
	m.byID[id] = op
	return nil
}

func (m *selfServiceMemOps) SetMFAPending(_ context.Context, id, secretEncrypted string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure()
	op := m.byID[id]
	if op.MFAEnabled {
		return apperr.Conflict("mfa already enabled")
	}
	op.MFASecret = secretEncrypted
	op.MFAEnabled = false
	m.byID[id] = op
	return nil
}

func (m *selfServiceMemOps) ConfirmMFA(_ context.Context, id string, _ time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure()
	op := m.byID[id]
	op.MFAEnabled = true
	m.byID[id] = op
	return nil
}

func (m *selfServiceMemOps) ResetMFA(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure()
	op := m.byID[id]
	op.MFASecret = ""
	op.MFAEnabled = false
	m.byID[id] = op
	return nil
}

type noopSecretBox struct{}

func (noopSecretBox) Encrypt(plain string) string { return "plain:" + plain }
func (noopSecretBox) Decrypt(cipher string) (string, error) {
	return strings.TrimPrefix(cipher, "plain:"), nil
}
func (noopSecretBox) HasKey() bool { return true }

func selfServiceHandler(t *testing.T) (*v1.Handler, *platformauth.JWTManager, *selfServiceMemOps) {
	t.Helper()
	ops := &selfServiceMemOps{}
	jwt := platformauth.NewJWTManager("self-service-secret", platformcontrol.DefaultAccessTTL)
	svc := &platformauth.AppService{
		Operators: ops,
		JWT:       jwt,
		Secrets:   noopSecretBox{},
	}
	h := v1.NewHandler(v1.Dependencies{
		PlatformEnabled:       true,
		PlatformAuth:          svc,
		PlatformAuthenticator: jwt,
		PlatformAuditor:       &phase6MemAudit{},
	})
	return h, jwt, ops
}

func TestPlatformChangePasswordSelfService(t *testing.T) {
	h, jwt, _ := selfServiceHandler(t)
	p := platformcontrol.Principal{
		OperatorID: "pop_self", Email: "self@ostoul.com", Name: "Self",
		Roles: []string{platformcontrol.RoleSupport}, MFAVerified: true,
	}
	access, _ := jwt.Sign(p)

	body := `{"currentPassword":"old-password-12","newPassword":"new-password-12"}`
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/platform/auth/change-password", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+access.AccessToken)
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("change password: %d %s", rec.Code, rec.Body.String())
	}
}

func TestPlatformRevokeAllNonOwner(t *testing.T) {
	h, jwt, _ := selfServiceHandler(t)
	p := platformcontrol.Principal{
		OperatorID: "pop_self", Email: "self@ostoul.com", Name: "Self",
		Roles: []string{platformcontrol.RoleSupport}, MFAVerified: true,
	}
	access, _ := jwt.Sign(p)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/platform/auth/revoke-all", nil)
	req.Header.Set("Authorization", "Bearer "+access.AccessToken)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("revoke-all support role: %d %s", rec.Code, rec.Body.String())
	}
}

func TestPlatformLoginPasswordResetRequired(t *testing.T) {
	h, _, ops := selfServiceHandler(t)
	ops.ensure()
	ops.mu.Lock()
	op := ops.byID["pop_self"]
	op.PasswordResetRequired = true
	ops.byID["pop_self"] = op
	ops.mu.Unlock()

	body := `{"email":"self@ostoul.com","password":"old-password-12"}`
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/platform/auth/login", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("login reset required: %d %s", rec.Code, rec.Body.String())
	}
	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp["passwordChangeRequired"] != true {
		t.Fatalf("expected passwordChangeRequired, got %#v", resp)
	}
}

func TestPlatformPatchOperatorForcePasswordReset(t *testing.T) {
	audit := &phase6MemAudit{}
	ops := &phase6MemOps{byID: map[string]platformcontrol.OperatorAccount{
		"pop_target": {
			ID: "pop_target", Email: "target@ostoul.com", Name: "Target",
			Roles: []string{platformcontrol.RoleSupport}, Status: platformcontrol.StatusActive,
		},
	}}
	h, jwt, owner := phase6Handler(t, audit, ops, v1.Dependencies{})
	access, _ := jwt.Sign(owner)

	force := true
	payload, _ := json.Marshal(map[string]any{"forcePasswordReset": force})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPatch, "/api/v1/platform/operators/pop_target", bytes.NewReader(payload))
	req.Header.Set("Authorization", "Bearer "+access.AccessToken)
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("patch force reset: %d %s", rec.Code, rec.Body.String())
	}
	var out platformcontrol.OperatorAccount
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if !out.PasswordResetRequired {
		t.Fatal("expected passwordResetRequired true")
	}
}
