package auth

import (
	"context"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/platformcontrol"
)

type memOperator struct {
	byID    map[string]platformcontrol.Operator
	byEmail map[string]platformcontrol.Operator
}

func (m *memOperator) FindByEmail(_ context.Context, email string) (platformcontrol.Operator, error) {
	op, ok := m.byEmail[email]
	if !ok {
		return platformcontrol.Operator{}, platformcontrol.ErrNotFound
	}
	return op, nil
}

func (m *memOperator) FindByID(_ context.Context, id string) (platformcontrol.Operator, error) {
	op, ok := m.byID[id]
	if !ok {
		return platformcontrol.Operator{}, platformcontrol.ErrNotFound
	}
	return op, nil
}

func (m *memOperator) UpdateLastLogin(context.Context, string, time.Time) error { return nil }
func (m *memOperator) UpdatePasswordHash(context.Context, string, string, bool) error {
	return nil
}
func (m *memOperator) SetPasswordResetRequired(context.Context, string, bool) error { return nil }
func (m *memOperator) SetMFAPending(context.Context, string, string) error          { return nil }
func (m *memOperator) ConfirmMFA(context.Context, string, time.Time) error          { return nil }
func (m *memOperator) ResetMFA(context.Context, string) error                       { return nil }

func TestLogin_DevOperatorSkipsMFAInDevelopment(t *testing.T) {
	const devHash = "$2a$10$TLTrwUuv7FeKDHFE8mQby.CU1I12jarBrpNS2pTfrDAnHfonPZhHu" // "password"
	op := platformcontrol.Operator{
		ID:           platformcontrol.DevPlatformOperatorID,
		Email:        platformcontrol.DevPlatformOperatorEmail,
		Name:         platformcontrol.DevPlatformOperatorName,
		Roles:        []string{platformcontrol.RoleOwner},
		Status:       platformcontrol.StatusActive,
		PasswordHash: devHash,
	}
	store := &memOperator{
		byID:    map[string]platformcontrol.Operator{op.ID: op},
		byEmail: map[string]platformcontrol.Operator{op.Email: op},
	}
	svc := &AppService{
		Operators:           store,
		JWT:                   NewJWTManager("dev-test-secret", platformcontrol.DefaultAccessTTL),
		DevLoginWithoutMFA:    true,
	}
	res, err := svc.Login(context.Background(), platformcontrol.DevPlatformOperatorEmail, platformcontrol.DevPlatformOperatorPassword)
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	if res.MFARequired || res.MFAEnrollmentRequired {
		t.Fatalf("expected direct session, got mfaRequired=%v enroll=%v", res.MFARequired, res.MFAEnrollmentRequired)
	}
	if res.AccessToken == "" {
		t.Fatal("expected access token")
	}
	if !res.Principal.MFAVerified {
		t.Fatal("expected MFAVerified on dev bypass session")
	}
}

func TestLogin_DevBypassDisabledRequiresEnrollment(t *testing.T) {
	const devHash = "$2a$10$TLTrwUuv7FeKDHFE8mQby.CU1I12jarBrpNS2pTfrDAnHfonPZhHu"
	op := platformcontrol.Operator{
		ID:           platformcontrol.DevPlatformOperatorID,
		Email:        platformcontrol.DevPlatformOperatorEmail,
		Name:         platformcontrol.DevPlatformOperatorName,
		Roles:        []string{platformcontrol.RoleOwner},
		Status:       platformcontrol.StatusActive,
		PasswordHash: devHash,
	}
	store := &memOperator{
		byID:    map[string]platformcontrol.Operator{op.ID: op},
		byEmail: map[string]platformcontrol.Operator{op.Email: op},
	}
	svc := &AppService{
		Operators: store,
		JWT:       NewJWTManager("dev-test-secret", platformcontrol.DefaultAccessTTL),
	}
	res, err := svc.Login(context.Background(), platformcontrol.DevPlatformOperatorEmail, platformcontrol.DevPlatformOperatorPassword)
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	if !res.MFAEnrollmentRequired || res.MFAToken == "" {
		t.Fatal("expected MFA enrollment when dev bypass disabled")
	}
}
