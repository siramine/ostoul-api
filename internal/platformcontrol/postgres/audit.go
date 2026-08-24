package postgres

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/platformcontrol"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

// AuditRepo appends platform_audit_entries rows.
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

var _ platformcontrol.Auditor = (*AuditRepo)(nil)
