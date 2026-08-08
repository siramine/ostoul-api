package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"strings"
	"time"

	"github.com/ostoul/ostoul-api/pkg/apperr"
	"golang.org/x/crypto/bcrypt"
)

const (
	PurposeEmailVerify   = "email_verify"
	PurposePasswordReset = "password_reset"
	PurposeInvite        = "invite"
)

// TokenRecord is a one-time auth token row (hash stored; raw returned once).
type TokenRecord struct {
	ID        string
	UserID    string
	Purpose   string
	ExpiresAt time.Time
	UsedAt    *time.Time
	Meta      map[string]any
}

// TokenStore persists hashed one-time tokens.
type TokenStore interface {
	Create(ctx context.Context, userID, purpose string, ttl time.Duration, meta map[string]any) (rawToken string, rec TokenRecord, err error)
	Consume(ctx context.Context, rawToken, purpose string) (TokenRecord, error)
	InvalidateUserPurpose(ctx context.Context, userID, purpose string) error
}

// PasswordStore updates credentials and verification flags.
type PasswordStore interface {
	FindByID(ctx context.Context, userID string) (UserRecord, error)
	UpdatePasswordHash(ctx context.Context, userID, passwordHash string) error
	MarkEmailVerified(ctx context.Context, userID string) error
	ActivateInvitedUser(ctx context.Context, userID, name string) error
}

// Mailer sends identity emails (verify / reset / invite).
type Mailer interface {
	SendEmail(ctx context.Context, to, subject, body string) error
}

// IdentityService implements verify / reset / change-password / invite flows.
type IdentityService struct {
	Users   UserLookup
	Passwords PasswordStore
	Tokens  TokenStore
	Mail    Mailer
	WebBase string
}

func HashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func NewRawToken() (string, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b[:]), nil
}

func (s *IdentityService) webBase() string {
	base := strings.TrimRight(strings.TrimSpace(s.WebBase), "/")
	if base == "" {
		base = "http://localhost:5173"
	}
	return base
}

func (s *IdentityService) IssueEmailVerification(ctx context.Context, userID, email string) error {
	if s.Tokens == nil || s.Mail == nil {
		return apperr.Unavailable("email verification is not configured")
	}
	_ = s.Tokens.InvalidateUserPurpose(ctx, userID, PurposeEmailVerify)
	raw, _, err := s.Tokens.Create(ctx, userID, PurposeEmailVerify, 48*time.Hour, nil)
	if err != nil {
		return err
	}
	link := s.webBase() + "/auth/verify?token=" + raw
	body := "Verify your Ostoul email by opening this link (expires in 48 hours):\n\n" + link + "\n"
	return s.Mail.SendEmail(ctx, email, "Verify your Ostoul email", body)
}

func (s *IdentityService) VerifyEmail(ctx context.Context, rawToken string) error {
	if s.Tokens == nil || s.Passwords == nil {
		return apperr.Internal("identity service unavailable", nil)
	}
	rec, err := s.Tokens.Consume(ctx, strings.TrimSpace(rawToken), PurposeEmailVerify)
	if err != nil {
		return err
	}
	return s.Passwords.MarkEmailVerified(ctx, rec.UserID)
}

func (s *IdentityService) RequestPasswordReset(ctx context.Context, email string) error {
	// Always succeed to avoid email enumeration.
	if s.Users == nil || s.Tokens == nil || s.Mail == nil {
		return nil
	}
	u, err := s.Users.FindByEmail(ctx, strings.ToLower(strings.TrimSpace(email)))
	if err != nil || u.ID == "" {
		return nil
	}
	if !strings.EqualFold(strings.TrimSpace(u.Status), "active") {
		return nil
	}
	_ = s.Tokens.InvalidateUserPurpose(ctx, u.ID, PurposePasswordReset)
	raw, _, err := s.Tokens.Create(ctx, u.ID, PurposePasswordReset, 2*time.Hour, nil)
	if err != nil {
		return nil
	}
	link := s.webBase() + "/auth/reset?token=" + raw
	body := "Reset your Ostoul password by opening this link (expires in 2 hours):\n\n" + link + "\n"
	_ = s.Mail.SendEmail(ctx, u.Email, "Reset your Ostoul password", body)
	return nil
}

func (s *IdentityService) ResetPassword(ctx context.Context, rawToken, newPassword string) error {
	if s.Tokens == nil || s.Passwords == nil {
		return apperr.Internal("identity service unavailable", nil)
	}
	if err := ValidateNewPassword(newPassword); err != nil {
		return err
	}
	rec, err := s.Tokens.Consume(ctx, strings.TrimSpace(rawToken), PurposePasswordReset)
	if err != nil {
		return err
	}
	hash, err := HashPassword(newPassword)
	if err != nil {
		return apperr.Internal("hash password", err)
	}
	if err := s.Passwords.UpdatePasswordHash(ctx, rec.UserID, hash); err != nil {
		return err
	}
	_ = s.Passwords.MarkEmailVerified(ctx, rec.UserID)
	return nil
}

func (s *IdentityService) ChangePassword(ctx context.Context, userID, currentPassword, newPassword string) error {
	if s.Passwords == nil {
		return apperr.Internal("identity service unavailable", nil)
	}
	if err := ValidateNewPassword(newPassword); err != nil {
		return err
	}
	u, err := s.Passwords.FindByID(ctx, userID)
	if err != nil {
		return err
	}
	if err := bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(currentPassword)); err != nil {
		return apperr.Unauthorized("current password is incorrect")
	}
	hash, err := HashPassword(newPassword)
	if err != nil {
		return apperr.Internal("hash password", err)
	}
	return s.Passwords.UpdatePasswordHash(ctx, userID, hash)
}

func (s *IdentityService) IssueInvite(ctx context.Context, userID, email, orgName, inviterName string) error {
	if s.Tokens == nil || s.Mail == nil {
		return apperr.Unavailable("invite email is not configured")
	}
	_ = s.Tokens.InvalidateUserPurpose(ctx, userID, PurposeInvite)
	raw, _, err := s.Tokens.Create(ctx, userID, PurposeInvite, 7*24*time.Hour, map[string]any{
		"orgName": orgName,
	})
	if err != nil {
		return err
	}
	link := s.webBase() + "/auth/accept-invite?token=" + raw
	who := inviterName
	if who == "" {
		who = "An Ostoul admin"
	}
	org := orgName
	if org == "" {
		org = "an organization"
	}
	body := who + " invited you to join " + org + " on Ostoul.\n\n" +
		"Accept the invite and set your password (expires in 7 days):\n\n" + link + "\n"
	return s.Mail.SendEmail(ctx, email, "You're invited to Ostoul", body)
}

func (s *IdentityService) AcceptInvite(ctx context.Context, rawToken, name, password string) (UserRecord, error) {
	if s.Tokens == nil || s.Passwords == nil {
		return UserRecord{}, apperr.Internal("identity service unavailable", nil)
	}
	if err := ValidateNewPassword(password); err != nil {
		return UserRecord{}, err
	}
	rec, err := s.Tokens.Consume(ctx, strings.TrimSpace(rawToken), PurposeInvite)
	if err != nil {
		return UserRecord{}, err
	}
	hash, err := HashPassword(password)
	if err != nil {
		return UserRecord{}, apperr.Internal("hash password", err)
	}
	if err := s.Passwords.UpdatePasswordHash(ctx, rec.UserID, hash); err != nil {
		return UserRecord{}, err
	}
	if err := s.Passwords.ActivateInvitedUser(ctx, rec.UserID, strings.TrimSpace(name)); err != nil {
		return UserRecord{}, err
	}
	if err := s.Passwords.MarkEmailVerified(ctx, rec.UserID); err != nil {
		return UserRecord{}, err
	}
	return s.Passwords.FindByID(ctx, rec.UserID)
}

// ValidateNewPassword enforces SaaS password rules (shared with bootstrap).
func ValidateNewPassword(password string) error {
	if password == "password" || strings.EqualFold(password, "password") {
		return apperr.Validation("password is not allowed", apperr.FieldIssue{Field: "password", Issue: "disallowed"})
	}
	if len([]rune(password)) < 12 {
		return apperr.Validation("password must be at least 12 characters", apperr.FieldIssue{Field: "password", Issue: "too_short"})
	}
	return nil
}
