package postgres

import (
	"context"
	"encoding/json"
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

// AuditRepo appends and lists platform_audit_entries rows.
type AuditRepo struct{ Pool *pgxpool.Pool }

func (r *AuditRepo) Record(ctx context.Context, in platformcontrol.AuditRecordInput) (platformcontrol.AuditEntry, error) {
	if in.OperatorID == "" || in.Action == "" {
		return platformcontrol.AuditEntry{}, apperr.Validation("operatorId and action are required")
	}
	at := in.OccurredAt
	if at.IsZero() {
		at = time.Now().UTC()
	}
	id := ids.New("pa")
	before, _ := json.Marshal(in.BeforeData)
	after, _ := json.Marshal(in.AfterData)
	if in.BeforeData == nil {
		before = []byte("null")
	}
	if in.AfterData == nil {
		after = []byte("null")
	}
	_, err := r.Pool.Exec(ctx, `
		INSERT INTO platform_audit_entries (
			id, operator_id, operator_email, action, target_tenant_id, target_resource,
			reason, before_data, after_data, ip, user_agent, request_id, occurred_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8::jsonb,$9::jsonb,$10,$11,$12,$13)`,
		id, in.OperatorID, in.OperatorEmail, in.Action, in.TargetTenantID, in.TargetResource,
		in.Reason, string(before), string(after), in.IP, in.UserAgent, in.RequestID, at.UTC())
	if err != nil {
		return platformcontrol.AuditEntry{}, apperr.Internal("platform audit insert", err)
	}
	return platformcontrol.AuditEntry{
		ID:             id,
		OperatorID:     in.OperatorID,
		OperatorEmail:  in.OperatorEmail,
		Action:         in.Action,
		TargetTenantID: in.TargetTenantID,
		TargetResource: in.TargetResource,
		Reason:         in.Reason,
		BeforeData:     in.BeforeData,
		AfterData:      in.AfterData,
		IP:             in.IP,
		UserAgent:      in.UserAgent,
		RequestID:      in.RequestID,
		OccurredAt:     at.UTC(),
	}, nil
}

func (r *AuditRepo) List(ctx context.Context, f platformcontrol.PlatformAuditListFilter) (paging.Result[platformcontrol.AuditEntry], error) {
	f.Params = f.Params.Normalize()
	where := []string{"1=1"}
	args := []any{}
	argn := 1
	add := func(clause string, v any) {
		where = append(where, fmt.Sprintf(clause, argn))
		args = append(args, v)
		argn++
	}
	if a := strings.TrimSpace(f.Action); a != "" {
		add("a.action ILIKE '%%' || $%d || '%%'", a)
	}
	if id := strings.TrimSpace(f.OperatorID); id != "" {
		add("a.operator_id = $%d", id)
	}
	if tid := strings.TrimSpace(f.TargetTenantID); tid != "" {
		add("a.target_tenant_id = $%d", tid)
	}
	if f.From != nil && !f.From.IsZero() {
		add("a.occurred_at >= $%d", f.From.UTC())
	}
	if f.To != nil && !f.To.IsZero() {
		add("a.occurred_at <= $%d", f.To.UTC())
	}
	w := strings.Join(where, " AND ")

	var total int
	if err := r.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM platform_audit_entries a WHERE `+w, args...).Scan(&total); err != nil {
		return paging.Result[platformcontrol.AuditEntry]{}, err
	}

	q := fmt.Sprintf(`
		SELECT a.id, a.operator_id, a.operator_email, a.action, a.target_tenant_id,
		       COALESCE(t.name, ''), a.target_resource,
		       a.reason, a.before_data, a.after_data, a.ip, a.user_agent, a.request_id, a.occurred_at
		FROM platform_audit_entries a
		LEFT JOIN tenants t ON t.id = a.target_tenant_id
		WHERE %s
		ORDER BY a.occurred_at DESC, a.id DESC
		LIMIT $%d OFFSET $%d`, w, argn, argn+1)
	args = append(args, f.PageSize, f.Offset())
	rows, err := r.Pool.Query(ctx, q, args...)
	if err != nil {
		return paging.Result[platformcontrol.AuditEntry]{}, err
	}
	defer rows.Close()

	items := make([]platformcontrol.AuditEntry, 0, f.PageSize)
	for rows.Next() {
		e, err := scanAuditEntryWithTenant(rows)
		if err != nil {
			return paging.Result[platformcontrol.AuditEntry]{}, err
		}
		items = append(items, e)
	}
	if err := rows.Err(); err != nil {
		return paging.Result[platformcontrol.AuditEntry]{}, err
	}
	return paging.NewResult(items, total, f.Params), nil
}

func (r *AuditRepo) Get(ctx context.Context, id string) (platformcontrol.AuditEntry, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return platformcontrol.AuditEntry{}, apperr.NotFound("platform audit entry")
	}
	row := r.Pool.QueryRow(ctx, `
		SELECT a.id, a.operator_id, a.operator_email, a.action, a.target_tenant_id,
		       COALESCE(t.name, ''), a.target_resource,
		       a.reason, a.before_data, a.after_data, a.ip, a.user_agent, a.request_id, a.occurred_at
		FROM platform_audit_entries a
		LEFT JOIN tenants t ON t.id = a.target_tenant_id
		WHERE a.id=$1`, id)
	e, err := scanAuditEntryWithTenant(row)
	if err != nil {
		if err == pgx.ErrNoRows {
			return platformcontrol.AuditEntry{}, apperr.NotFound("platform audit entry")
		}
		return platformcontrol.AuditEntry{}, err
	}
	return e, nil
}

type auditScanner interface {
	Scan(dest ...any) error
}

func scanAuditEntryWithTenant(row auditScanner) (platformcontrol.AuditEntry, error) {
	var e platformcontrol.AuditEntry
	var beforeRaw, afterRaw []byte
	err := row.Scan(
		&e.ID, &e.OperatorID, &e.OperatorEmail, &e.Action, &e.TargetTenantID, &e.TargetTenantName, &e.TargetResource,
		&e.Reason, &beforeRaw, &afterRaw, &e.IP, &e.UserAgent, &e.RequestID, &e.OccurredAt,
	)
	if err != nil {
		return platformcontrol.AuditEntry{}, err
	}
	if len(beforeRaw) > 0 && string(beforeRaw) != "null" {
		_ = json.Unmarshal(beforeRaw, &e.BeforeData)
	}
	if len(afterRaw) > 0 && string(afterRaw) != "null" {
		_ = json.Unmarshal(afterRaw, &e.AfterData)
	}
	return e, nil
}

var _ platformcontrol.Auditor = (*AuditRepo)(nil)
var _ platformcontrol.AuditLog = (*AuditRepo)(nil)
