package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/ostoul/ostoul-api/internal/coldchain"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

func (s *Service) ListEvalChannels(ctx context.Context, tenantID, vehicleID string) ([]coldchain.EvalChannel, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT c.id, c.tenant_id, c.vehicle_id, c.channel_key, c.label, c.unit, c.enabled, c.created_at, c.updated_at,
			t.id, t.tenant_id, t.channel_id, t.min_value, t.max_value, t.duration_sec, t.severity, t.active, t.created_at, t.updated_at
		FROM coldchain_channels c
		INNER JOIN coldchain_thresholds t ON t.tenant_id = c.tenant_id AND t.channel_id = c.id AND t.active
		WHERE c.tenant_id=$1 AND c.vehicle_id=$2 AND c.enabled
		ORDER BY c.channel_key`, tenantID, vehicleID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []coldchain.EvalChannel
	for rows.Next() {
		var e coldchain.EvalChannel
		if err := rows.Scan(
			&e.ID, &e.TenantID, &e.VehicleID, &e.ChannelKey, &e.Label, &e.Unit, &e.Enabled, &e.CreatedAt, &e.UpdatedAt,
			&e.Threshold.ID, &e.Threshold.TenantID, &e.Threshold.ChannelID, &e.Threshold.MinValue, &e.Threshold.MaxValue,
			&e.Threshold.DurationSec, &e.Threshold.Severity, &e.Threshold.Active, &e.Threshold.CreatedAt, &e.Threshold.UpdatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Service) GetOpenOrForming(ctx context.Context, tenantID, vehicleID, channelKey string) (coldchain.Excursion, bool, error) {
	e, err := scanExcursion(s.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, vehicle_id, channel_id, channel_key, status,
			min_observed, max_observed, threshold_min, threshold_max,
			started_at, opened_at, ended_at, acked_at, acked_by, alert_id, created_at, updated_at
		FROM coldchain_excursions
		WHERE tenant_id=$1 AND vehicle_id=$2 AND channel_key=$3 AND status IN ('forming','open')
		LIMIT 1`, tenantID, vehicleID, channelKey))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return coldchain.Excursion{}, false, nil
		}
		return coldchain.Excursion{}, false, err
	}
	return e, true, nil
}

func (s *Service) UpsertForming(ctx context.Context, tenantID string, e coldchain.Excursion) (coldchain.Excursion, error) {
	if e.ID == "" {
		e.ID = ids.New("cce")
	}
	if e.Status == "" {
		e.Status = coldchain.StatusForming
	}
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO coldchain_excursions (
			id, tenant_id, vehicle_id, channel_id, channel_key, status,
			min_observed, max_observed, threshold_min, threshold_max, started_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
		ON CONFLICT (tenant_id, vehicle_id, channel_key) WHERE status IN ('forming','open') DO NOTHING`,
		e.ID, tenantID, e.VehicleID, e.ChannelID, e.ChannelKey, e.Status,
		e.MinObserved, e.MaxObserved, e.ThresholdMin, e.ThresholdMax, e.StartedAt)
	if err != nil {
		return coldchain.Excursion{}, err
	}
	cur, ok, err := s.GetOpenOrForming(ctx, tenantID, e.VehicleID, e.ChannelKey)
	if err != nil {
		return coldchain.Excursion{}, err
	}
	if !ok {
		return coldchain.Excursion{}, apperr.Conflict("excursion race")
	}
	return cur, nil
}

func (s *Service) PromoteOpen(ctx context.Context, tenantID, id, alertID string, at time.Time, minObs, maxObs *float64) (coldchain.Excursion, error) {
	_, err := s.Pool.Exec(ctx, `
		UPDATE coldchain_excursions SET
			status='open', opened_at=$3, alert_id=$4,
			min_observed=COALESCE($5, min_observed),
			max_observed=COALESCE($6, max_observed),
			updated_at=now()
		WHERE tenant_id=$1 AND id=$2 AND status='forming'`,
		tenantID, id, at, alertID, minObs, maxObs)
	if err != nil {
		return coldchain.Excursion{}, err
	}
	return scanExcursion(s.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, vehicle_id, channel_id, channel_key, status,
			min_observed, max_observed, threshold_min, threshold_max,
			started_at, opened_at, ended_at, acked_at, acked_by, alert_id, created_at, updated_at
		FROM coldchain_excursions WHERE tenant_id=$1 AND id=$2`, tenantID, id))
}

func (s *Service) CloseExcursion(ctx context.Context, tenantID, id string, at time.Time, minObs, maxObs *float64) (coldchain.Excursion, error) {
	_, err := s.Pool.Exec(ctx, `
		UPDATE coldchain_excursions SET
			status=CASE WHEN status='acked' THEN 'acked' ELSE 'closed' END,
			ended_at=$3,
			min_observed=COALESCE($4, min_observed),
			max_observed=COALESCE($5, max_observed),
			updated_at=now()
		WHERE tenant_id=$1 AND id=$2 AND status IN ('forming','open','acked')`,
		tenantID, id, at, minObs, maxObs)
	if err != nil {
		return coldchain.Excursion{}, err
	}
	return scanExcursion(s.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, vehicle_id, channel_id, channel_key, status,
			min_observed, max_observed, threshold_min, threshold_max,
			started_at, opened_at, ended_at, acked_at, acked_by, alert_id, created_at, updated_at
		FROM coldchain_excursions WHERE tenant_id=$1 AND id=$2`, tenantID, id))
}

func (s *Service) CancelForming(ctx context.Context, tenantID, id string) error {
	_, err := s.Pool.Exec(ctx, `
		DELETE FROM coldchain_excursions WHERE tenant_id=$1 AND id=$2 AND status='forming'`, tenantID, id)
	return err
}

func (s *Service) UpdateObserved(ctx context.Context, tenantID, id string, minObs, maxObs *float64) error {
	_, err := s.Pool.Exec(ctx, `
		UPDATE coldchain_excursions SET
			min_observed=COALESCE($3, min_observed),
			max_observed=COALESCE($4, max_observed),
			updated_at=now()
		WHERE tenant_id=$1 AND id=$2`, tenantID, id, minObs, maxObs)
	return err
}
