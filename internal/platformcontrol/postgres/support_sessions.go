package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/platformcontrol"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
	"github.com/ostoul/ostoul-api/pkg/paging"
)

// SupportSessionRepo persists platform_support_sessions.
type SupportSessionRepo struct{ Pool *pgxpool.Pool }

func (r *SupportSessionRepo) Create(ctx context.Context, in platformcontrol.CreateSupportSessionInput) (platformcontrol.SupportSession, error) {
	if err := platformcontrol.ValidateCreateSupportSession(in); err != nil {
		return platformcontrol.SupportSession{}, apperr.Validation(err.Error())
	}
	tenantID := strings.TrimSpace(in.TenantID)
	var tenantName string
	err := r.Pool.QueryRow(ctx, `SELECT name FROM tenants WHERE id=$1`, tenantID).Scan(&tenantName)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return platformcontrol.SupportSession{}, apperr.NotFound("tenant")
		}
		return platformcontrol.SupportSession{}, apperr.Internal("lookup tenant", err)
	}

	// Expire any stale active session for this operator before unique-index insert.
	_, _ = r.Pool.Exec(ctx, `
		UPDATE platform_support_sessions
		SET status=$2, updated_at=now()
		WHERE operator_id=$1 AND status=$3 AND expires_at <= now()`,
		in.OperatorID, platformcontrol.SupportSessionExpired, platformcontrol.SupportSessionActive)

	var activeCount int
	if err := r.Pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM platform_support_sessions
		WHERE operator_id=$1 AND status=$2 AND expires_at > now()`,
		in.OperatorID, platformcontrol.SupportSessionActive).Scan(&activeCount); err != nil {
		return platformcontrol.SupportSession{}, apperr.Internal("count active sessions", err)
	}
	if activeCount > 0 {
		return platformcontrol.SupportSession{}, apperr.Conflict("operator already has an active support session")
	}

	now := time.Now().UTC()
	ttl := platformcontrol.NormalizeSupportTTL(in.TTLMinutes)
	id := ids.New("pss")
	sess := platformcontrol.SupportSession{
		ID:                id,
		OperatorID:        in.OperatorID,
		TenantID:          tenantID,
		TenantName:        tenantName,
		Reason:            strings.TrimSpace(in.Reason),
		Status:            platformcontrol.SupportSessionActive,
		StartsAt:          now,
		ExpiresAt:         now.Add(ttl),
		TenantApprovalRef: strings.TrimSpace(in.TenantApprovalRef),
		CreatedAt:         now,
		UpdatedAt:         now,
	}

	_, err = r.Pool.Exec(ctx, `
		INSERT INTO platform_support_sessions (
			id, operator_id, tenant_id, reason, status, starts_at, expires_at,
			tenant_approval_ref, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$9)`,
		sess.ID, sess.OperatorID, sess.TenantID, sess.Reason, sess.Status,
		sess.StartsAt, sess.ExpiresAt, sess.TenantApprovalRef, now)
	if err != nil {
		if isUniqueViolation(err) {
			return platformcontrol.SupportSession{}, apperr.Conflict("operator already has an active support session")
		}
		return platformcontrol.SupportSession{}, apperr.Internal("create support session", err)
	}

	return r.Get(ctx, id)
}

func (r *SupportSessionRepo) List(ctx context.Context, f platformcontrol.SupportSessionListFilter) (paging.Result[platformcontrol.SupportSession], error) {
	_ = r.expireStale(ctx)
	f.Params = f.Params.Normalize()
	where := []string{"1=1"}
	args := []any{}
	argn := 1
	if st := strings.ToLower(strings.TrimSpace(f.Status)); st != "" {
		where = append(where, fmt.Sprintf("s.status = $%d", argn))
		args = append(args, st)
		argn++
	}
	if tid := strings.TrimSpace(f.TenantID); tid != "" {
		where = append(where, fmt.Sprintf("s.tenant_id = $%d", argn))
		args = append(args, tid)
		argn++
	}
	if oid := strings.TrimSpace(f.OperatorID); oid != "" {
		where = append(where, fmt.Sprintf("s.operator_id = $%d", argn))
		args = append(args, oid)
		argn++
	}
	w := strings.Join(where, " AND ")

	var total int
	if err := r.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM platform_support_sessions s WHERE `+w, args...).Scan(&total); err != nil {
		return paging.Result[platformcontrol.SupportSession]{}, err
	}

	q := fmt.Sprintf(`
		SELECT s.id, s.operator_id, COALESCE(o.email, ''), s.tenant_id, COALESCE(t.name, ''),
		       s.reason, s.status, s.starts_at, s.expires_at, s.ended_at, s.ended_by_operator_id,
		       s.tenant_approval_ref, s.start_audit_id, s.end_audit_id, s.created_at, s.updated_at
		FROM platform_support_sessions s
		LEFT JOIN platform_operators o ON o.id = s.operator_id
		LEFT JOIN tenants t ON t.id = s.tenant_id
		WHERE %s
		ORDER BY s.created_at DESC, s.id ASC
		LIMIT $%d OFFSET $%d`, w, argn, argn+1)
	args = append(args, f.PageSize, f.Offset())
	rows, err := r.Pool.Query(ctx, q, args...)
	if err != nil {
		return paging.Result[platformcontrol.SupportSession]{}, err
	}
	defer rows.Close()

	items := make([]platformcontrol.SupportSession, 0, f.PageSize)
	for rows.Next() {
		s, err := scanSupportSession(rows)
		if err != nil {
			return paging.Result[platformcontrol.SupportSession]{}, err
		}
		items = append(items, s)
	}
	if err := rows.Err(); err != nil {
		return paging.Result[platformcontrol.SupportSession]{}, err
	}
	return paging.NewResult(items, total, f.Params), nil
}

func (r *SupportSessionRepo) Get(ctx context.Context, id string) (platformcontrol.SupportSession, error) {
	_ = r.expireOne(ctx, id)
	row := r.Pool.QueryRow(ctx, `
		SELECT s.id, s.operator_id, COALESCE(o.email, ''), s.tenant_id, COALESCE(t.name, ''),
		       s.reason, s.status, s.starts_at, s.expires_at, s.ended_at, s.ended_by_operator_id,
		       s.tenant_approval_ref, s.start_audit_id, s.end_audit_id, s.created_at, s.updated_at
		FROM platform_support_sessions s
		LEFT JOIN platform_operators o ON o.id = s.operator_id
		LEFT JOIN tenants t ON t.id = s.tenant_id
		WHERE s.id=$1`, id)
	s, err := scanSupportSession(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return platformcontrol.SupportSession{}, apperr.NotFound("support session")
		}
		return platformcontrol.SupportSession{}, err
	}
	return s, nil
}

func (r *SupportSessionRepo) RequireActive(ctx context.Context, id, operatorID string) (platformcontrol.SupportSession, error) {
	s, err := r.Get(ctx, id)
	if err != nil {
		return platformcontrol.SupportSession{}, err
	}
	if operatorID != "" && s.OperatorID != operatorID {
		// Owners may inspect any session's proxies; callers pass "" for elevated, or matching id.
		return platformcontrol.SupportSession{}, apperr.Forbidden("support session belongs to another operator")
	}
	if !platformcontrol.IsSupportSessionUsable(s, time.Now().UTC()) {
		return platformcontrol.SupportSession{}, apperr.Forbidden("support session is not active")
	}
	return s, nil
}

func (r *SupportSessionRepo) End(ctx context.Context, id string, in platformcontrol.EndSupportSessionInput) (platformcontrol.SupportSession, error) {
	s, err := r.Get(ctx, id)
	if err != nil {
		return platformcontrol.SupportSession{}, err
	}
	if !strings.EqualFold(s.Status, platformcontrol.SupportSessionActive) {
		return platformcontrol.SupportSession{}, apperr.Conflict("support session is not active")
	}
	now := time.Now().UTC()
	tag, err := r.Pool.Exec(ctx, `
		UPDATE platform_support_sessions
		SET status=$2, ended_at=$3, ended_by_operator_id=$4, updated_at=$3
		WHERE id=$1 AND status=$5`,
		id, platformcontrol.SupportSessionEnded, now, in.OperatorID, platformcontrol.SupportSessionActive)
	if err != nil {
		return platformcontrol.SupportSession{}, apperr.Internal("end support session", err)
	}
	if tag.RowsAffected() == 0 {
		return platformcontrol.SupportSession{}, apperr.Conflict("support session is not active")
	}
	return r.Get(ctx, id)
}

func (r *SupportSessionRepo) SetStartAuditID(ctx context.Context, id, auditID string) error {
	_, err := r.Pool.Exec(ctx, `
		UPDATE platform_support_sessions SET start_audit_id=$2, updated_at=now() WHERE id=$1`, id, auditID)
	return err
}

func (r *SupportSessionRepo) SetEndAuditID(ctx context.Context, id, auditID string) error {
	_, err := r.Pool.Exec(ctx, `
		UPDATE platform_support_sessions SET end_audit_id=$2, updated_at=now() WHERE id=$1`, id, auditID)
	return err
}

func (r *SupportSessionRepo) ActiveForOperator(ctx context.Context, operatorID string) (platformcontrol.SupportSession, error) {
	_ = r.expireStale(ctx)
	row := r.Pool.QueryRow(ctx, `
		SELECT s.id, s.operator_id, COALESCE(o.email, ''), s.tenant_id, COALESCE(t.name, ''),
		       s.reason, s.status, s.starts_at, s.expires_at, s.ended_at, s.ended_by_operator_id,
		       s.tenant_approval_ref, s.start_audit_id, s.end_audit_id, s.created_at, s.updated_at
		FROM platform_support_sessions s
		LEFT JOIN platform_operators o ON o.id = s.operator_id
		LEFT JOIN tenants t ON t.id = s.tenant_id
		WHERE s.operator_id=$1 AND s.status=$2 AND s.expires_at > now()
		ORDER BY s.created_at DESC
		LIMIT 1`, operatorID, platformcontrol.SupportSessionActive)
	s, err := scanSupportSession(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return platformcontrol.SupportSession{}, apperr.NotFound("support session")
		}
		return platformcontrol.SupportSession{}, err
	}
	return s, nil
}

func (r *SupportSessionRepo) expireStale(ctx context.Context) error {
	_, err := r.Pool.Exec(ctx, `
		UPDATE platform_support_sessions
		SET status=$1, updated_at=now()
		WHERE status=$2 AND expires_at <= now()`,
		platformcontrol.SupportSessionExpired, platformcontrol.SupportSessionActive)
	return err
}

func (r *SupportSessionRepo) expireOne(ctx context.Context, id string) error {
	_, err := r.Pool.Exec(ctx, `
		UPDATE platform_support_sessions
		SET status=$2, updated_at=now()
		WHERE id=$1 AND status=$3 AND expires_at <= now()`,
		id, platformcontrol.SupportSessionExpired, platformcontrol.SupportSessionActive)
	return err
}

type supportSessionScanner interface {
	Scan(dest ...any) error
}

func scanSupportSession(row supportSessionScanner) (platformcontrol.SupportSession, error) {
	var s platformcontrol.SupportSession
	var endedAt *time.Time
	err := row.Scan(
		&s.ID, &s.OperatorID, &s.OperatorEmail, &s.TenantID, &s.TenantName,
		&s.Reason, &s.Status, &s.StartsAt, &s.ExpiresAt, &endedAt, &s.EndedByOperatorID,
		&s.TenantApprovalRef, &s.StartAuditID, &s.EndAuditID, &s.CreatedAt, &s.UpdatedAt,
	)
	if err != nil {
		return platformcontrol.SupportSession{}, err
	}
	s.EndedAt = endedAt
	return s, nil
}

var _ platformcontrol.SupportSessions = (*SupportSessionRepo)(nil)
