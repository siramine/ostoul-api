package auth_test

import (
	"context"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

type memTokens struct {
	byHash map[string]auth.TokenRecord
	raw    map[string]string // id -> raw
}

func (m *memTokens) Create(_ context.Context, userID, purpose string, ttl time.Duration, _ map[string]any) (string, auth.TokenRecord, error) {
	raw, err := auth.NewRawToken()
	if err != nil {
		return "", auth.TokenRecord{}, err
	}
	rec := auth.TokenRecord{
		ID: "atk_1", UserID: userID, Purpose: purpose, ExpiresAt: time.Now().Add(ttl),
	}
	if m.byHash == nil {
		m.byHash = map[string]auth.TokenRecord{}
		m.raw = map[string]string{}
	}
	m.byHash[auth.HashToken(raw)] = rec
	m.raw[rec.ID] = raw
	return raw, rec, nil
}

func (m *memTokens) Consume(_ context.Context, rawToken, purpose string) (auth.TokenRecord, error) {
	rec, ok := m.byHash[auth.HashToken(rawToken)]
	if !ok || rec.Purpose != purpose || rec.UsedAt != nil || time.Now().After(rec.ExpiresAt) {
		return auth.TokenRecord{}, apperr.Unauthorized("invalid or expired token")
	}
	now := time.Now()
	rec.UsedAt = &now
	m.byHash[auth.HashToken(rawToken)] = rec
	return rec, nil
}

func (m *memTokens) InvalidateUserPurpose(_ context.Context, userID, purpose string) error {
	for h, rec := range m.byHash {
		if rec.UserID == userID && rec.Purpose == purpose && rec.UsedAt == nil {
			now := time.Now()
			rec.UsedAt = &now
			m.byHash[h] = rec
		}
	}
	return nil
}

type memPasswords struct {
	users map[string]auth.UserRecord
}

func (m *memPasswords) FindByID(_ context.Context, userID string) (auth.UserRecord, error) {
	u, ok := m.users[userID]
	if !ok {
		return auth.UserRecord{}, apperr.NotFound("user")
	}
	return u, nil
}

func (m *memPasswords) UpdatePasswordHash(_ context.Context, userID, passwordHash string) error {
	u := m.users[userID]
	u.PasswordHash = passwordHash
	m.users[userID] = u
	return nil
}

func (m *memPasswords) MarkEmailVerified(_ context.Context, userID string) error {
	u := m.users[userID]
	u.EmailVerified = true
	m.users[userID] = u
	return nil
}

func (m *memPasswords) ActivateInvitedUser(_ context.Context, userID, name string) error {
	u := m.users[userID]
	u.Status = "active"
	if name != "" {
		u.Name = name
	}
	m.users[userID] = u
	return nil
}

type captureMail struct{ lastTo, lastSubject, lastBody string }

func (c *captureMail) SendEmail(_ context.Context, to, subject, body string) error {
	c.lastTo, c.lastSubject, c.lastBody = to, subject, body
	return nil
}

func TestIdentityVerifyAndReset(t *testing.T) {
	hash, _ := auth.HashPassword("old-password-12")
	passwords := &memPasswords{users: map[string]auth.UserRecord{
		"usr_1": {ID: "usr_1", Email: "a@b.c", Name: "Ada", PasswordHash: hash, Status: "active"},
	}}
	tokens := &memTokens{}
	mail := &captureMail{}
	svc := &auth.IdentityService{
		Users: fakeUsers{byEmail: map[string]auth.UserRecord{
			"a@b.c": passwords.users["usr_1"],
		}},
		Passwords: passwords,
		Tokens:    tokens,
		Mail:      mail,
		WebBase:   "https://app.example.com",
	}

	if err := svc.IssueEmailVerification(context.Background(), "usr_1", "a@b.c"); err != nil {
		t.Fatal(err)
	}
	if !stringsContains(mail.lastBody, "https://app.example.com/auth/verify?token=") {
		t.Fatalf("link missing: %s", mail.lastBody)
	}
	raw := extractToken(mail.lastBody, "token=")
	if err := svc.VerifyEmail(context.Background(), raw); err != nil {
		t.Fatal(err)
	}
	if !passwords.users["usr_1"].EmailVerified {
		t.Fatal("expected verified")
	}

	if err := svc.RequestPasswordReset(context.Background(), "a@b.c"); err != nil {
		t.Fatal(err)
	}
	raw = extractToken(mail.lastBody, "token=")
	if err := svc.ResetPassword(context.Background(), raw, "new-password-12"); err != nil {
		t.Fatal(err)
	}
	if err := svc.ChangePassword(context.Background(), "usr_1", "new-password-12", "newer-password12"); err != nil {
		t.Fatal(err)
	}
}

func TestAcceptInvite(t *testing.T) {
	passwords := &memPasswords{users: map[string]auth.UserRecord{
		"usr_inv": {ID: "usr_inv", Email: "inv@b.c", Name: "Inv", Status: "invited"},
	}}
	tokens := &memTokens{}
	mail := &captureMail{}
	svc := &auth.IdentityService{Passwords: passwords, Tokens: tokens, Mail: mail, WebBase: "http://localhost:5173"}
	if err := svc.IssueInvite(context.Background(), "usr_inv", "inv@b.c", "Acme", "Boss"); err != nil {
		t.Fatal(err)
	}
	raw := extractToken(mail.lastBody, "token=")
	u, err := svc.AcceptInvite(context.Background(), raw, "Invited User", "invite-password1")
	if err != nil {
		t.Fatal(err)
	}
	if u.Status != "active" || !passwords.users["usr_inv"].EmailVerified {
		t.Fatalf("%+v", u)
	}
}

func stringsContains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(sub) == 0 || indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

func extractToken(body, marker string) string {
	i := indexOf(body, marker)
	if i < 0 {
		return ""
	}
	rest := body[i+len(marker):]
	end := len(rest)
	for j := 0; j < len(rest); j++ {
		if rest[j] == '\n' || rest[j] == ' ' || rest[j] == '\r' {
			end = j
			break
		}
	}
	return rest[:end]
}
