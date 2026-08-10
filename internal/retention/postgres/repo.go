package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/retention"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

const (
	defaultRetentionDays = 90
	minRetentionDays     = 7
	maxRetentionDays     = 365
)

type Service struct {
	Pool *pgxpool.Pool
}

func (s *Service) Get(ctx context.Context, tenantID string) (retention.Settings, error) {
	var out retention.Settings
	err := s.Pool.QueryRow(ctx, `
		SELECT tenant_id, retention_days, legal_hold, updated_at
		FROM tenant_retention_settings WHERE tenant_id=$1`, tenantID).
		Scan(&out.TenantID, &out.RetentionDays, &out.LegalHold, &out.UpdatedAt)
	if err == nil {
		return out, nil
	}
	if err != pgx.ErrNoRows {
		return retention.Settings{}, err
	}
	return retention.Settings{
		TenantID:      tenantID,
		RetentionDays: defaultRetentionDays,
		LegalHold:     false,
		UpdatedAt:     time.Now().UTC(),
	}, nil
}

func (s *Service) Patch(ctx context.Context, tenantID string, in retention.PatchInput) (retention.Settings, error) {
	cur, err := s.Get(ctx, tenantID)
	if err != nil {
		return retention.Settings{}, err
	}
	days := cur.RetentionDays
	hold := cur.LegalHold
	if in.RetentionDays != nil {
		days = *in.RetentionDays
		if days < minRetentionDays || days > maxRetentionDays {
			return retention.Settings{}, apperr.Validation("retentionDays must be between 7 and 365",
				apperr.FieldIssue{Field: "retentionDays", Issue: "out_of_range"})
		}
	}
	if in.LegalHold != nil {
		hold = *in.LegalHold
	}
	now := time.Now().UTC()
	_, err = s.Pool.Exec(ctx, `
		INSERT INTO tenant_retention_settings (tenant_id, retention_days, legal_hold, updated_at)
		VALUES ($1,$2,$3,$4)
		ON CONFLICT (tenant_id) DO UPDATE SET
			retention_days=EXCLUDED.retention_days,
			legal_hold=EXCLUDED.legal_hold,
			updated_at=EXCLUDED.updated_at`,
		tenantID, days, hold, now)
	if err != nil {
		return retention.Settings{}, err
	}
	return retention.Settings{
		TenantID: tenantID, RetentionDays: days, LegalHold: hold, UpdatedAt: now,
	}, nil
}
