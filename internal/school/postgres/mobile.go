package postgres

import (
	"context"
	"strings"
	"time"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/billing"
	"github.com/ostoul/ostoul-api/internal/school"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

const magicLinkTTL = 30 * time.Minute

// FindGuardian implements auth.GuardianLookup for refresh.
func (s *Service) FindGuardian(ctx context.Context, tenantID, guardianID string) (auth.GuardianBrief, error) {
	g, err := s.loadGuardian(ctx, tenantID, guardianID)
	if err != nil {
		return auth.GuardianBrief{}, err
	}
	return auth.GuardianBrief{ID: g.ID, TenantID: g.TenantID, Name: g.Name, Email: g.Email}, nil
}

func (s *Service) webBase() string {
	base := strings.TrimRight(strings.TrimSpace(s.WebBase), "/")
	if base == "" {
		base = "http://localhost:5173"
	}
	return base
}

func (s *Service) issueMagicLink(ctx context.Context, g school.Guardian, purpose string) (string, error) {
	raw, err := auth.NewRawToken()
	if err != nil {
		return "", apperr.Internal("magic link generate", err)
	}
	id := ids.New("sgc")
	expires := time.Now().UTC().Add(magicLinkTTL)
	// Invalidate prior unused challenges for this guardian.
	_, _ = s.Pool.Exec(ctx, `
		UPDATE school_guardian_auth_challenges SET used_at=COALESCE(used_at, now())
		WHERE tenant_id=$1 AND guardian_id=$2 AND purpose=$3 AND used_at IS NULL`,
		g.TenantID, g.ID, purpose)
	if _, err := s.Pool.Exec(ctx, `
		INSERT INTO school_guardian_auth_challenges (id, tenant_id, guardian_id, purpose, token_hash, expires_at)
		VALUES ($1,$2,$3,$4,$5,$6)`,
		id, g.TenantID, g.ID, purpose, auth.HashToken(raw), expires); err != nil {
		return "", apperr.Internal("magic link store", err)
	}
	return raw, nil
}

func (s *Service) sendMagicLinkEmail(ctx context.Context, g school.Guardian, raw string) error {
	if s.Mail == nil {
		return apperr.Unavailable("email is not configured")
	}
	email := strings.TrimSpace(g.Email)
	if email == "" {
		return apperr.Validation("guardian email required", apperr.FieldIssue{Field: "email", Issue: "required"})
	}
	link := s.webBase() + "/auth/parent-magic?token=" + raw
	body := "Sign in to the Ostoul Parent app with this magic link (expires in 30 minutes):\n\n" +
		link + "\n\nIf you use the native app, paste this token when prompted:\n" + raw + "\n"
	return s.Mail.SendEmail(ctx, email, "Ostoul Parent sign-in", body)
}

func (s *Service) InviteGuardian(ctx context.Context, tenantID, guardianID string, _ school.InviteGuardianInput) (school.InviteResult, error) {
	g, err := s.loadGuardian(ctx, tenantID, guardianID)
	if err != nil {
		return school.InviteResult{}, err
	}
	if strings.TrimSpace(g.Email) == "" {
		return school.InviteResult{}, apperr.Validation("guardian email required for invite", apperr.FieldIssue{Field: "email", Issue: "required"})
	}
	raw, err := s.issueMagicLink(ctx, g, "magic_link")
	if err != nil {
		return school.InviteResult{}, err
	}
	inviteURL := s.webBase() + "/auth/parent-magic?token=" + raw
	deepLink := "ostoul-parent://auth/magic-link?token=" + raw
	if s.Mail != nil {
		if err := s.sendMagicLinkEmail(ctx, g, raw); err != nil {
			return school.InviteResult{}, err
		}
	}
	now := time.Now().UTC()
	_, err = s.Pool.Exec(ctx, `
		UPDATE school_guardians SET last_invited_at=$3, updated_at=$3
		WHERE id=$1 AND tenant_id=$2`, guardianID, tenantID, now)
	if err != nil {
		return school.InviteResult{}, apperr.Internal("guardian invite stamp", err)
	}
	g.LastInvitedAt = &now
	g.UpdatedAt = now
	return school.InviteResult{
		Guardian:  g,
		InviteURL: inviteURL,
		DeepLink:  deepLink,
		ExpiresIn: int(magicLinkTTL.Seconds()),
	}, nil
}

func (s *Service) RequestParentMagicLink(ctx context.Context, email string) error {
	// Always succeed to avoid email enumeration.
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" || s.Pool == nil {
		return nil
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT id, tenant_id, name, email, phone, notify_email, notify_sms, notify_push,
			notify_boarded, notify_arrival, notify_missed, quiet_hours_start, quiet_hours_end,
			notes, last_invited_at, created_at, updated_at
		FROM school_guardians WHERE lower(email)=$1
		ORDER BY created_at ASC LIMIT 5`, email)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var guardians []school.Guardian
	for rows.Next() {
		g, err := scanGuardian(rows)
		if err != nil {
			return nil
		}
		guardians = append(guardians, g)
	}
	for _, g := range guardians {
		if s.Billing != nil {
			if err := s.Billing.Require(ctx, g.TenantID, billing.EntitlementSchoolTransport); err != nil {
				continue
			}
		}
		raw, err := s.issueMagicLink(ctx, g, "magic_link")
		if err != nil {
			continue
		}
		_ = s.sendMagicLinkEmail(ctx, g, raw)
	}
	return nil
}

func (s *Service) VerifyParentMagicLink(ctx context.Context, rawToken string) (school.ParentAuthResult, error) {
	rawToken = strings.TrimSpace(rawToken)
	if rawToken == "" {
		return school.ParentAuthResult{}, apperr.Validation("token is required", apperr.FieldIssue{Field: "token", Issue: "required"})
	}
	if s.JWT == nil {
		return school.ParentAuthResult{}, apperr.Unavailable("parent auth unavailable")
	}
	hash := auth.HashToken(rawToken)
	var challengeID, tenantID, guardianID string
	var expiresAt time.Time
	var usedAt *time.Time
	err := s.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, guardian_id, expires_at, used_at
		FROM school_guardian_auth_challenges
		WHERE token_hash=$1 AND purpose='magic_link'`, hash).
		Scan(&challengeID, &tenantID, &guardianID, &expiresAt, &usedAt)
	if err != nil {
		return school.ParentAuthResult{}, apperr.Unauthorized("invalid or expired token")
	}
	if usedAt != nil || time.Now().UTC().After(expiresAt) {
		return school.ParentAuthResult{}, apperr.Unauthorized("invalid or expired token")
	}
	tag, err := s.Pool.Exec(ctx, `
		UPDATE school_guardian_auth_challenges SET used_at=now()
		WHERE id=$1 AND used_at IS NULL`, challengeID)
	if err != nil || tag.RowsAffected() == 0 {
		return school.ParentAuthResult{}, apperr.Unauthorized("invalid or expired token")
	}
	if s.Billing != nil {
		if err := s.Billing.Require(ctx, tenantID, billing.EntitlementSchoolTransport); err != nil {
			return school.ParentAuthResult{}, err
		}
	}
	g, err := s.loadGuardian(ctx, tenantID, guardianID)
	if err != nil {
		return school.ParentAuthResult{}, apperr.Unauthorized("invalid or expired token")
	}
	p := auth.Principal{
		UserID:   g.ID,
		TenantID: g.TenantID,
		Email:    g.Email,
		Name:     g.Name,
		Roles:    []string{auth.RoleSchoolParent},
	}
	tok, err := s.JWT.SignParent(p)
	if err != nil {
		return school.ParentAuthResult{}, err
	}
	out := school.ParentAuthResult{
		AccessToken: tok.AccessToken,
		TokenType:   tok.TokenType,
		ExpiresIn:   tok.ExpiresIn,
		Guardian:    g,
	}
	if s.Refresh != nil {
		ttl := s.RefreshTTL
		if ttl <= 0 {
			ttl = auth.DefaultRefreshTTL
		}
		raw, _, err := s.Refresh.Create(ctx, g.TenantID, auth.RefreshSubjectGuardian, g.ID, ttl, nil)
		if err != nil {
			return school.ParentAuthResult{}, err
		}
		out.RefreshToken = raw
		out.RefreshExpiresIn = int(ttl.Seconds())
	}
	return out, nil
}

func (s *Service) RegisterPushToken(ctx context.Context, tenantID, subjectType, subjectID, appID string, in school.RegisterPushTokenInput) (school.PushToken, error) {
	platform := strings.ToLower(strings.TrimSpace(in.Platform))
	token := strings.TrimSpace(in.Token)
	if platform != school.PushPlatformIOS && platform != school.PushPlatformAndroid {
		return school.PushToken{}, apperr.Validation("platform must be ios or android", apperr.FieldIssue{Field: "platform", Issue: "invalid"})
	}
	if token == "" {
		return school.PushToken{}, apperr.Validation("token is required", apperr.FieldIssue{Field: "token", Issue: "required"})
	}
	if subjectType != school.PushSubjectDriver && subjectType != school.PushSubjectGuardian && subjectType != school.PushSubjectUser {
		return school.PushToken{}, apperr.Validation("subjectType invalid", apperr.FieldIssue{Field: "subjectType", Issue: "invalid"})
	}
	appID = strings.TrimSpace(appID)
	if appID == "" {
		appID = strings.TrimSpace(in.AppID)
	}
	switch appID {
	case school.PushAppOstoulDriver, school.PushAppSchoolParent, school.PushAppFleetManager, school.PushAppOstoulInstall:
	default:
		return school.PushToken{}, apperr.Validation("appId invalid", apperr.FieldIssue{Field: "appId", Issue: "invalid"})
	}
	now := time.Now().UTC()
	id := ids.New("mpt")
	var out school.PushToken
	err := s.Pool.QueryRow(ctx, `
		INSERT INTO mobile_push_tokens (id, tenant_id, subject_type, subject_id, platform, token, app_id, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$8)
		ON CONFLICT (tenant_id, app_id, token) DO UPDATE SET
			subject_type=EXCLUDED.subject_type,
			subject_id=EXCLUDED.subject_id,
			platform=EXCLUDED.platform,
			updated_at=EXCLUDED.updated_at
		RETURNING id, tenant_id, subject_type, subject_id, platform, token, app_id, created_at, updated_at`,
		id, tenantID, subjectType, subjectID, platform, token, appID, now).
		Scan(&out.ID, &out.TenantID, &out.SubjectType, &out.SubjectID, &out.Platform, &out.Token, &out.AppID, &out.CreatedAt, &out.UpdatedAt)
	if err != nil {
		return school.PushToken{}, apperr.Internal("push token upsert", err)
	}
	return out, nil
}

func (s *Service) UnregisterPushToken(ctx context.Context, tenantID, subjectType, subjectID, tokenID string) error {
	tokenID = strings.TrimSpace(tokenID)
	if tokenID == "" {
		return apperr.Validation("id required", apperr.FieldIssue{Field: "id", Issue: "required"})
	}
	tag, err := s.Pool.Exec(ctx, `
		DELETE FROM mobile_push_tokens
		WHERE id=$1 AND tenant_id=$2 AND subject_type=$3 AND subject_id=$4`,
		tokenID, tenantID, subjectType, subjectID)
	if err != nil {
		return apperr.Internal("push token delete", err)
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("push token")
	}
	return nil
}
