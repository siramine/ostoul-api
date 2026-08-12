package auth

import (
	"context"
	"strings"
	"time"

	"github.com/ostoul/ostoul-api/pkg/apperr"
)

const (
	RefreshSubjectUser     = "user"
	RefreshSubjectGuardian = "guardian"

	AudienceOstoul              = "ostoul"
	AudienceSchoolParent        = "school_parent"
	AudienceOstoulRefresh       = "ostoul_refresh"
	AudienceSchoolParentRefresh = "school_parent_refresh"

	DefaultRefreshTTL = 30 * 24 * time.Hour
)

// RefreshRecord is a persisted refresh token (hash stored; raw returned once).
type RefreshRecord struct {
	ID          string
	TenantID    string
	SubjectType string
	SubjectID   string
	ExpiresAt   time.Time
	RevokedAt   *time.Time
	ReplacedBy  string
	Meta        map[string]any
}

// RefreshStore persists rotatable refresh tokens (D2 — JSON body).
type RefreshStore interface {
	Create(ctx context.Context, tenantID, subjectType, subjectID string, ttl time.Duration, meta map[string]any) (rawToken string, rec RefreshRecord, err error)
	Consume(ctx context.Context, rawToken string) (RefreshRecord, error)
	RevokeAllForSubject(ctx context.Context, subjectType, subjectID string) error
}

// GuardianBrief is the minimal guardian identity for refresh / magic-link.
type GuardianBrief struct {
	ID       string
	TenantID string
	Name     string
	Email    string
}

// GuardianLookup resolves guardians for parent refresh.
type GuardianLookup interface {
	FindGuardian(ctx context.Context, tenantID, guardianID string) (GuardianBrief, error)
}

// IssueRefresh creates a refresh token when a store is configured.
func (s *AppService) IssueRefresh(ctx context.Context, tenantID, subjectType, subjectID string, meta map[string]any) (raw string, expiresIn int, err error) {
	if s == nil || s.Refresh == nil {
		return "", 0, nil
	}
	ttl := s.RefreshTTL
	if ttl <= 0 {
		ttl = DefaultRefreshTTL
	}
	raw, _, err = s.Refresh.Create(ctx, tenantID, subjectType, subjectID, ttl, meta)
	if err != nil {
		return "", 0, err
	}
	return raw, int(ttl.Seconds()), nil
}

// RefreshSession exchanges a refresh token for a new access + refresh pair (rotation).
func (s *AppService) RefreshSession(ctx context.Context, rawRefresh string) (TokenPair, Principal, error) {
	if s == nil || s.Refresh == nil || s.JWT == nil {
		return TokenPair{}, Principal{}, apperr.Unavailable("refresh tokens are not configured")
	}
	rec, err := s.Refresh.Consume(ctx, rawRefresh)
	if err != nil {
		return TokenPair{}, Principal{}, err
	}
	switch rec.SubjectType {
	case RefreshSubjectUser:
		return s.refreshUser(ctx, rec)
	case RefreshSubjectGuardian:
		return s.refreshGuardian(ctx, rec)
	default:
		return TokenPair{}, Principal{}, apperr.Unauthorized("invalid refresh token")
	}
}

func (s *AppService) refreshUser(ctx context.Context, rec RefreshRecord) (TokenPair, Principal, error) {
	if s.Passwords == nil {
		return TokenPair{}, Principal{}, apperr.Internal("user lookup unavailable for refresh", nil)
	}
	u, err := s.Passwords.FindByID(ctx, rec.SubjectID)
	if err != nil || u.ID == "" {
		return TokenPair{}, Principal{}, apperr.Unauthorized("invalid refresh token")
	}
	if !strings.EqualFold(strings.TrimSpace(u.Status), "active") || !u.EmailVerified {
		return TokenPair{}, Principal{}, apperr.Unauthorized("invalid refresh token")
	}
	tenantID := rec.TenantID
	role := ""
	if s.Users != nil {
		r, ok, mErr := s.Users.HasMembership(ctx, u.ID, tenantID)
		if mErr != nil || !ok {
			tid, primRole, pErr := s.Users.PrimaryMembership(ctx, u.ID)
			if pErr != nil || tid == "" {
				return TokenPair{}, Principal{}, apperr.Unauthorized("invalid refresh token")
			}
			tenantID, role = tid, primRole
		} else {
			role = r
		}
	}
	p := Principal{
		UserID:   u.ID,
		TenantID: tenantID,
		Email:    u.Email,
		Name:     u.Name,
		Roles:    []string{NormalizeRole(role)},
		DriverID: u.DriverID,
	}
	tok, err := s.JWT.Sign(p)
	if err != nil {
		return TokenPair{}, Principal{}, err
	}
	raw, exp, err := s.IssueRefresh(ctx, tenantID, RefreshSubjectUser, u.ID, nil)
	if err != nil {
		return TokenPair{}, Principal{}, err
	}
	tok.RefreshToken = raw
	tok.RefreshExpiresIn = exp
	return tok, p, nil
}

func (s *AppService) refreshGuardian(ctx context.Context, rec RefreshRecord) (TokenPair, Principal, error) {
	if s.GuardianLookup == nil {
		return TokenPair{}, Principal{}, apperr.Unavailable("guardian refresh unavailable")
	}
	g, err := s.GuardianLookup.FindGuardian(ctx, rec.TenantID, rec.SubjectID)
	if err != nil || g.ID == "" {
		return TokenPair{}, Principal{}, apperr.Unauthorized("invalid refresh token")
	}
	p := Principal{
		UserID:   g.ID,
		TenantID: g.TenantID,
		Email:    g.Email,
		Name:     g.Name,
		Roles:    []string{RoleSchoolParent},
	}
	tok, err := s.JWT.SignParent(p)
	if err != nil {
		return TokenPair{}, Principal{}, err
	}
	raw, exp, err := s.IssueRefresh(ctx, g.TenantID, RefreshSubjectGuardian, g.ID, nil)
	if err != nil {
		return TokenPair{}, Principal{}, err
	}
	tok.RefreshToken = raw
	tok.RefreshExpiresIn = exp
	return tok, p, nil
}
