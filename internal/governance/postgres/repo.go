package postgres

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/governance"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

type Service struct {
	Pool *pgxpool.Pool
}

func (s *Service) CreateGrant(ctx context.Context, tenantID, actorUserID string, in governance.CreateGrantInput) (governance.Grant, error) {
	target := strings.TrimSpace(in.TargetUserID)
	reason := strings.TrimSpace(in.Reason)
	if target == "" {
		return governance.Grant{}, apperr.Validation("targetUserId required", apperr.FieldIssue{Field: "targetUserId", Issue: "required"})
	}
	if reason == "" {
		return governance.Grant{}, apperr.Validation("reason required", apperr.FieldIssue{Field: "reason", Issue: "required"})
	}
	ttl := in.TTLMinutes
	if ttl <= 0 {
		ttl = governance.DefaultTTLMinutes
	}
	if ttl > governance.MaxTTLMinutes {
		return governance.Grant{}, apperr.Validation("ttlMinutes max is 480", apperr.FieldIssue{Field: "ttlMinutes", Issue: "max"})
	}
	email, err := s.memberEmail(ctx, tenantID, target)
	if err != nil {
		return governance.Grant{}, err
	}
	if err := s.expireStale(ctx, tenantID); err != nil {
		return governance.Grant{}, err
	}
	var existing string
	_ = s.Pool.QueryRow(ctx, `
		SELECT id FROM break_glass_grants
		WHERE tenant_id=$1 AND target_user_id=$2 AND status=$3 AND expires_at > now()
		LIMIT 1`, tenantID, target, governance.StatusActive).Scan(&existing)
	if existing != "" {
		return governance.Grant{}, apperr.Conflict("active break-glass grant already exists for user")
	}
	now := time.Now().UTC()
	g := governance.Grant{
		ID:              ids.New("bg"),
		TenantID:        tenantID,
		TargetUserID:    target,
		TargetEmail:     email,
		GrantedByUserID: actorUserID,
		Reason:          reason,
		Status:          governance.StatusActive,
		StartsAt:        now,
		ExpiresAt:       now.Add(time.Duration(ttl) * time.Minute),
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	_, err = s.Pool.Exec(ctx, `
		INSERT INTO break_glass_grants (
			id, tenant_id, target_user_id, granted_by_user_id, reason, status,
			starts_at, expires_at, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		g.ID, g.TenantID, g.TargetUserID, g.GrantedByUserID, g.Reason, g.Status,
		g.StartsAt, g.ExpiresAt, g.CreatedAt, g.UpdatedAt)
	if err != nil {
		return governance.Grant{}, err
	}
	return g, nil
}

func (s *Service) GetGrant(ctx context.Context, tenantID, id string) (governance.Grant, error) {
	if err := s.expireStale(ctx, tenantID); err != nil {
		return governance.Grant{}, err
	}
	return s.load(ctx, tenantID, id)
}

func (s *Service) ListGrants(ctx context.Context, tenantID string, f governance.ListFilter) ([]governance.Grant, error) {
	if err := s.expireStale(ctx, tenantID); err != nil {
		return nil, err
	}
	limit := f.Limit
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	status := strings.TrimSpace(strings.ToLower(f.Status))
	var rows pgx.Rows
	var err error
	if status == governance.StatusActive {
		rows, err = s.Pool.Query(ctx, `
			SELECT g.id, g.tenant_id, g.target_user_id, COALESCE(u.email,''), g.granted_by_user_id,
				g.reason, g.status, g.starts_at, g.expires_at, g.revoked_at, g.revoked_by_user_id,
				g.created_at, g.updated_at
			FROM break_glass_grants g
			LEFT JOIN users u ON u.id = g.target_user_id
			WHERE g.tenant_id=$1 AND g.status=$2 AND g.expires_at > now()
			ORDER BY g.expires_at DESC
			LIMIT $3`, tenantID, governance.StatusActive, limit)
	} else {
		rows, err = s.Pool.Query(ctx, `
			SELECT g.id, g.tenant_id, g.target_user_id, COALESCE(u.email,''), g.granted_by_user_id,
				g.reason, g.status, g.starts_at, g.expires_at, g.revoked_at, g.revoked_by_user_id,
				g.created_at, g.updated_at
			FROM break_glass_grants g
			LEFT JOIN users u ON u.id = g.target_user_id
			WHERE g.tenant_id=$1
			ORDER BY g.created_at DESC
			LIMIT $2`, tenantID, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]governance.Grant, 0)
	for rows.Next() {
		g, err := scanGrant(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

func (s *Service) RevokeGrant(ctx context.Context, tenantID, id, actorUserID string) (governance.Grant, error) {
	if err := s.expireStale(ctx, tenantID); err != nil {
		return governance.Grant{}, err
	}
	g, err := s.load(ctx, tenantID, id)
	if err != nil {
		return governance.Grant{}, err
	}
	if g.Status != governance.StatusActive {
		return governance.Grant{}, apperr.Validation("grant is not active")
	}
	now := time.Now().UTC()
	_, err = s.Pool.Exec(ctx, `
		UPDATE break_glass_grants
		SET status=$3, revoked_at=$4, revoked_by_user_id=$5, updated_at=$4
		WHERE tenant_id=$1 AND id=$2 AND status=$6`,
		tenantID, id, governance.StatusRevoked, now, actorUserID, governance.StatusActive)
	if err != nil {
		return governance.Grant{}, err
	}
	g.Status = governance.StatusRevoked
	g.RevokedAt = &now
	g.RevokedByUserID = actorUserID
	g.UpdatedAt = now
	return g, nil
}

func (s *Service) ActiveGrantForUser(ctx context.Context, tenantID, userID string) (governance.Grant, bool, error) {
	if err := s.expireStale(ctx, tenantID); err != nil {
		return governance.Grant{}, false, err
	}
	g, err := s.loadActive(ctx, tenantID, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return governance.Grant{}, false, nil
		}
		return governance.Grant{}, false, err
	}
	return g, true, nil
}

func (s *Service) TrustSummary(ctx context.Context, tenantID string) (governance.TrustSummary, error) {
	if err := s.expireStale(ctx, tenantID); err != nil {
		return governance.TrustSummary{}, err
	}
	now := time.Now().UTC()
	since := now.Add(-24 * time.Hour)
	out := governance.TrustSummary{
		AsOf:    now,
		Honesty: "Tenant governance counts only — not platform SLO, Kafka lag, or outbox health.",
	}
	_ = s.Pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM break_glass_grants
		WHERE tenant_id=$1 AND status=$2 AND expires_at > now()`,
		tenantID, governance.StatusActive).Scan(&out.BreakGlass.Active)
	_ = s.Pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM break_glass_grants
		WHERE tenant_id=$1 AND created_at >= $2`,
		tenantID, since).Scan(&out.BreakGlass.CreatedLast24h)
	_ = s.Pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM export_jobs
		WHERE tenant_id=$1 AND created_at >= $2`,
		tenantID, since).Scan(&out.Exports.CreatedLast24h)
	_ = s.Pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM immobilize_requests
		WHERE tenant_id=$1 AND created_at >= $2`,
		tenantID, since).Scan(&out.Immobilize.RequestedLast24h)
	_ = s.Pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM immobilize_requests
		WHERE tenant_id=$1 AND approved_at IS NOT NULL AND approved_at >= $2`,
		tenantID, since).Scan(&out.Immobilize.ApprovedLast24h)
	_ = s.Pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM audit_entries
		WHERE tenant_id=$1 AND occurred_at >= $2`,
		tenantID, since).Scan(&out.Audit.MutationsLast24h)
	return out, nil
}

func (s *Service) memberEmail(ctx context.Context, tenantID, userID string) (string, error) {
	var email, status string
	err := s.Pool.QueryRow(ctx, `
		SELECT u.email, COALESCE(ou.status, 'active')
		FROM tenant_memberships m
		JOIN users u ON u.id = m.user_id
		LEFT JOIN org_users ou ON ou.tenant_id = m.tenant_id AND ou.user_id = m.user_id
		WHERE m.tenant_id=$1 AND m.user_id=$2`, tenantID, userID).Scan(&email, &status)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", apperr.NotFound("user")
		}
		return "", err
	}
	if strings.EqualFold(status, "disabled") {
		return "", apperr.Validation("target user is disabled")
	}
	return email, nil
}

func (s *Service) expireStale(ctx context.Context, tenantID string) error {
	_, err := s.Pool.Exec(ctx, `
		UPDATE break_glass_grants
		SET status=$2, updated_at=now()
		WHERE tenant_id=$1 AND status=$3 AND expires_at <= now()`,
		tenantID, governance.StatusExpired, governance.StatusActive)
	return err
}

func (s *Service) load(ctx context.Context, tenantID, id string) (governance.Grant, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT g.id, g.tenant_id, g.target_user_id, COALESCE(u.email,''), g.granted_by_user_id,
			g.reason, g.status, g.starts_at, g.expires_at, g.revoked_at, g.revoked_by_user_id,
			g.created_at, g.updated_at
		FROM break_glass_grants g
		LEFT JOIN users u ON u.id = g.target_user_id
		WHERE g.tenant_id=$1 AND g.id=$2`, tenantID, id)
	g, err := scanGrant(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return governance.Grant{}, apperr.NotFound("break-glass grant")
		}
		return governance.Grant{}, err
	}
	return g, nil
}

func (s *Service) loadActive(ctx context.Context, tenantID, userID string) (governance.Grant, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT g.id, g.tenant_id, g.target_user_id, COALESCE(u.email,''), g.granted_by_user_id,
			g.reason, g.status, g.starts_at, g.expires_at, g.revoked_at, g.revoked_by_user_id,
			g.created_at, g.updated_at
		FROM break_glass_grants g
		LEFT JOIN users u ON u.id = g.target_user_id
		WHERE g.tenant_id=$1 AND g.target_user_id=$2 AND g.status=$3 AND g.expires_at > now()
		LIMIT 1`, tenantID, userID, governance.StatusActive)
	return scanGrant(row)
}

type scannable interface {
	Scan(dest ...any) error
}

func scanGrant(row scannable) (governance.Grant, error) {
	var g governance.Grant
	var revokedAt *time.Time
	var revokedBy string
	err := row.Scan(
		&g.ID, &g.TenantID, &g.TargetUserID, &g.TargetEmail, &g.GrantedByUserID,
		&g.Reason, &g.Status, &g.StartsAt, &g.ExpiresAt, &revokedAt, &revokedBy,
		&g.CreatedAt, &g.UpdatedAt,
	)
	if err != nil {
		return governance.Grant{}, err
	}
	g.RevokedAt = revokedAt
	g.RevokedByUserID = revokedBy
	return g, nil
}
