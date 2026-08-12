package auth_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/platform/secrets"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"golang.org/x/crypto/bcrypt"
)

type memMFA struct {
	byUser   map[string]auth.MFARecord
	required map[string]bool
}

func (m *memMFA) Get(_ context.Context, userID string) (auth.MFARecord, error) {
	rec, ok := m.byUser[userID]
	if !ok {
		return auth.MFARecord{}, apperr.NotFound("mfa")
	}
	return rec, nil
}

func (m *memMFA) UpsertPending(_ context.Context, userID, secretEncrypted string) error {
	if m.byUser == nil {
		m.byUser = map[string]auth.MFARecord{}
	}
	if rec, ok := m.byUser[userID]; ok && rec.EnabledAt != nil {
		return apperr.Conflict("mfa already enabled")
	}
	m.byUser[userID] = auth.MFARecord{
		UserID: userID, SecretEncrypted: secretEncrypted, BackupCodesHash: []string{}, UpdatedAt: time.Now(),
	}
	return nil
}

func (m *memMFA) Confirm(_ context.Context, userID string, backupHashes []string, enabledAt time.Time) error {
	rec, ok := m.byUser[userID]
	if !ok || rec.EnabledAt != nil {
		return apperr.Conflict("mfa already enabled or setup missing")
	}
	rec.EnabledAt = &enabledAt
	rec.BackupCodesHash = backupHashes
	m.byUser[userID] = rec
	return nil
}

func (m *memMFA) Disable(_ context.Context, userID string) error {
	if _, ok := m.byUser[userID]; !ok {
		return apperr.NotFound("mfa")
	}
	delete(m.byUser, userID)
	return nil
}

func (m *memMFA) ReplaceBackupHashes(_ context.Context, userID string, hashes []string) error {
	rec, ok := m.byUser[userID]
	if !ok {
		return apperr.NotFound("mfa")
	}
	rec.BackupCodesHash = hashes
	m.byUser[userID] = rec
	return nil
}

func (m *memMFA) SetOrgUserMFACache(context.Context, string, bool) error { return nil }

func (m *memMFA) TenantMFARequired(_ context.Context, tenantID string) (bool, error) {
	return m.required[tenantID], nil
}

type memPassLookup struct {
	fakeUsers
	byID map[string]auth.UserRecord
}

func (m memPassLookup) FindByID(_ context.Context, userID string) (auth.UserRecord, error) {
	u, ok := m.byID[userID]
	if !ok {
		return auth.UserRecord{}, apperr.NotFound("user")
	}
	return u, nil
}

func (m memPassLookup) UpdatePasswordHash(context.Context, string, string) error { return nil }
func (m memPassLookup) MarkEmailVerified(context.Context, string) error          { return nil }
func (m memPassLookup) ActivateInvitedUser(context.Context, string, string) error {
	return nil
}

func TestTOTPRoundTrip(t *testing.T) {
	secret, err := auth.GenerateTOTPSecret()
	if err != nil {
		t.Fatal(err)
	}
	code := auth.CurrentTOTPCode(secret, time.Now())
	if !auth.VerifyTOTP(secret, code, time.Now()) {
		t.Fatal("expected valid code")
	}
	if auth.VerifyTOTP(secret, "000000", time.Now()) {
		t.Fatal("expected invalid")
	}
}

func TestMFAEnrollLoginChallengeAndBackup(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("password"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	rec := auth.UserRecord{ID: "u1", Email: "a@b.c", Name: "Ada", PasswordHash: string(hash), Status: "active", EmailVerified: true}
	users := memPassLookup{
		fakeUsers: fakeUsers{
			byEmail: map[string]auth.UserRecord{"a@b.c": rec},
			primary: map[string]struct{ tenant, role string }{"u1": {"org1", "Admin"}},
		},
		byID: map[string]auth.UserRecord{"u1": rec},
	}
	box, err := secrets.New("0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	mfa := &memMFA{byUser: map[string]auth.MFARecord{}, required: map[string]bool{}}
	jwt := auth.NewJWTManager("test-secret", time.Hour)
	svc := &auth.AppService{
		Users: users, Passwords: users, JWT: jwt,
		MFA: mfa, Secrets: box,
	}

	setup, err := svc.SetupTOTP(context.Background(), "u1", "a@b.c")
	if err != nil {
		t.Fatal(err)
	}
	backups, err := svc.ConfirmTOTP(context.Background(), "u1", auth.CurrentTOTPCode(setup.Secret, time.Now()))
	if err != nil {
		t.Fatal(err)
	}
	if len(backups) != 10 {
		t.Fatalf("backup count %d", len(backups))
	}

	res, err := svc.LoginWithMFA(context.Background(), "a@b.c", "password")
	if err != nil {
		t.Fatal(err)
	}
	if !res.MFARequired || res.MFAToken == "" || res.AccessToken != "" {
		t.Fatalf("want mfa challenge, got %+v", res)
	}
	if _, err := jwt.Authenticate(context.Background(), res.MFAToken); err == nil {
		t.Fatal("mfa token must not authenticate as session")
	}

	if _, _, err := svc.VerifyMFAChallenge(context.Background(), res.MFAToken, "000000"); err == nil {
		t.Fatal("expected fail")
	}

	tok, p, err := svc.VerifyMFAChallenge(context.Background(), res.MFAToken, auth.CurrentTOTPCode(setup.Secret, time.Now()))
	if err != nil {
		t.Fatal(err)
	}
	if tok.AccessToken == "" || p.UserID != "u1" {
		t.Fatalf("session %+v %+v", tok, p)
	}

	res2, err := svc.LoginWithMFA(context.Background(), "a@b.c", "password")
	if err != nil {
		t.Fatal(err)
	}
	tok2, _, err := svc.VerifyMFAChallenge(context.Background(), res2.MFAToken, backups[0])
	if err != nil {
		t.Fatal(err)
	}
	if tok2.AccessToken == "" {
		t.Fatal("backup should work once")
	}
	res3, err := svc.LoginWithMFA(context.Background(), "a@b.c", "password")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.VerifyMFAChallenge(context.Background(), res3.MFAToken, backups[0]); err == nil {
		t.Fatal("backup must be single-use")
	}
}

func TestTenantMFARequiredEnrollment(t *testing.T) {
	hash, _ := bcrypt.GenerateFromPassword([]byte("password"), bcrypt.MinCost)
	rec := auth.UserRecord{ID: "u1", Email: "a@b.c", Name: "Ada", PasswordHash: string(hash), Status: "active", EmailVerified: true}
	users := memPassLookup{
		fakeUsers: fakeUsers{
			byEmail: map[string]auth.UserRecord{"a@b.c": rec},
			primary: map[string]struct{ tenant, role string }{"u1": {"org1", "Admin"}},
		},
		byID: map[string]auth.UserRecord{"u1": rec},
	}
	box, _ := secrets.New("0123456789abcdef0123456789abcdef")
	mfa := &memMFA{byUser: map[string]auth.MFARecord{}, required: map[string]bool{"org1": true}}
	svc := &auth.AppService{
		Users: users, Passwords: users, JWT: auth.NewJWTManager("test-secret", time.Hour),
		MFA: mfa, Secrets: box,
	}
	res, err := svc.LoginWithMFA(context.Background(), "a@b.c", "password")
	if err != nil {
		t.Fatal(err)
	}
	if !res.MFAEnrollmentRequired || res.MFAToken == "" {
		t.Fatalf("want enrollment, got %+v", res)
	}
	p, use, err := svc.ParseMFAToken(res.MFAToken)
	if err != nil || use != auth.TokenUseMFAEnroll || p.UserID != "u1" {
		t.Fatalf("token %v %s %+v", err, use, p)
	}
}

func TestSetupFailsClosedWithoutSecretsKey(t *testing.T) {
	box, _ := secrets.New("")
	svc := &auth.AppService{
		MFA: &memMFA{byUser: map[string]auth.MFARecord{}}, Secrets: box, RequireSecretsKey: true,
	}
	_, err := svc.SetupTOTP(context.Background(), "u1", "a@b.c")
	if err == nil || !strings.Contains(err.Error(), "OSTOUL_SECRETS_KEY") {
		t.Fatalf("want secrets key error, got %v", err)
	}
}
