package postgres

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/ostoul/ostoul-api/internal/coldchain"
	"github.com/ostoul/ostoul-api/internal/telemetry"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

func normalizeChannelKey(key string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(key)) {
	case telemetry.ChannelTempC, "temp", "temperature":
		return telemetry.ChannelTempC, nil
	case telemetry.ChannelHumidityPct, "humidity", "hum":
		return telemetry.ChannelHumidityPct, nil
	case telemetry.ChannelDoorOpen, "door":
		return telemetry.ChannelDoorOpen, nil
	default:
		return "", apperr.Validation("invalid channelKey", apperr.FieldIssue{
			Field: "channelKey", Issue: "must be temp_c, humidity_pct, or door_open",
		})
	}
}

func defaultUnit(key string) string {
	switch key {
	case telemetry.ChannelTempC:
		return "°C"
	case telemetry.ChannelHumidityPct:
		return "%"
	default:
		return ""
	}
}

func (s *Service) ensureVehicle(ctx context.Context, tenantID, vehicleID string) error {
	var exists bool
	if err := s.Pool.QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM vehicles WHERE id=$1 AND tenant_id=$2 AND deleted_at IS NULL)`,
		vehicleID, tenantID).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return apperr.NotFound("vehicle")
	}
	return nil
}

func scanChannel(row pgx.Row) (coldchain.Channel, error) {
	var c coldchain.Channel
	err := row.Scan(&c.ID, &c.TenantID, &c.VehicleID, &c.ChannelKey, &c.Label, &c.Unit, &c.Enabled, &c.CreatedAt, &c.UpdatedAt)
	return c, err
}

func (s *Service) ListChannels(ctx context.Context, tenantID, vehicleID string) ([]coldchain.Channel, error) {
	vehicleID = strings.TrimSpace(vehicleID)
	if vehicleID == "" {
		return nil, apperr.Validation("vehicleId required", apperr.FieldIssue{Field: "vehicleId", Issue: "required"})
	}
	if err := s.ensureVehicle(ctx, tenantID, vehicleID); err != nil {
		return nil, err
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT id, tenant_id, vehicle_id, channel_key, label, unit, enabled, created_at, updated_at
		FROM coldchain_channels
		WHERE tenant_id=$1 AND vehicle_id=$2
		ORDER BY channel_key`, tenantID, vehicleID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []coldchain.Channel
	for rows.Next() {
		c, err := scanChannel(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	if out == nil {
		out = []coldchain.Channel{}
	}
	return out, rows.Err()
}

func (s *Service) CreateChannel(ctx context.Context, tenantID string, in coldchain.CreateChannelInput) (coldchain.Channel, error) {
	vehicleID := strings.TrimSpace(in.VehicleID)
	if vehicleID == "" {
		return coldchain.Channel{}, apperr.Validation("vehicleId required", apperr.FieldIssue{Field: "vehicleId", Issue: "required"})
	}
	key, err := normalizeChannelKey(in.ChannelKey)
	if err != nil {
		return coldchain.Channel{}, err
	}
	if err := s.ensureVehicle(ctx, tenantID, vehicleID); err != nil {
		return coldchain.Channel{}, err
	}
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	label := strings.TrimSpace(in.Label)
	if label == "" {
		label = key
	}
	unit := strings.TrimSpace(in.Unit)
	if unit == "" {
		unit = defaultUnit(key)
	}
	id := ids.New("ccc")
	_, err = s.Pool.Exec(ctx, `
		INSERT INTO coldchain_channels (id, tenant_id, vehicle_id, channel_key, label, unit, enabled)
		VALUES ($1,$2,$3,$4,$5,$6,$7)
		ON CONFLICT (tenant_id, vehicle_id, channel_key) DO UPDATE SET
			label = EXCLUDED.label,
			unit = EXCLUDED.unit,
			enabled = EXCLUDED.enabled,
			updated_at = now()`,
		id, tenantID, vehicleID, key, label, unit, enabled)
	if err != nil {
		return coldchain.Channel{}, err
	}
	return scanChannel(s.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, vehicle_id, channel_key, label, unit, enabled, created_at, updated_at
		FROM coldchain_channels
		WHERE tenant_id=$1 AND vehicle_id=$2 AND channel_key=$3`, tenantID, vehicleID, key))
}

func (s *Service) PatchChannel(ctx context.Context, tenantID, id string, in coldchain.PatchChannelInput) (coldchain.Channel, error) {
	cur, err := scanChannel(s.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, vehicle_id, channel_key, label, unit, enabled, created_at, updated_at
		FROM coldchain_channels WHERE tenant_id=$1 AND id=$2`, tenantID, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return coldchain.Channel{}, apperr.NotFound("channel")
		}
		return coldchain.Channel{}, err
	}
	if in.Label != nil {
		cur.Label = strings.TrimSpace(*in.Label)
	}
	if in.Unit != nil {
		cur.Unit = strings.TrimSpace(*in.Unit)
	}
	if in.Enabled != nil {
		cur.Enabled = *in.Enabled
	}
	_, err = s.Pool.Exec(ctx, `
		UPDATE coldchain_channels SET label=$3, unit=$4, enabled=$5, updated_at=now()
		WHERE tenant_id=$1 AND id=$2`, tenantID, id, cur.Label, cur.Unit, cur.Enabled)
	if err != nil {
		return coldchain.Channel{}, err
	}
	return scanChannel(s.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, vehicle_id, channel_key, label, unit, enabled, created_at, updated_at
		FROM coldchain_channels WHERE tenant_id=$1 AND id=$2`, tenantID, id))
}

func scanThreshold(row pgx.Row) (coldchain.Threshold, error) {
	var t coldchain.Threshold
	err := row.Scan(&t.ID, &t.TenantID, &t.ChannelID, &t.MinValue, &t.MaxValue, &t.DurationSec, &t.Severity, &t.Active, &t.CreatedAt, &t.UpdatedAt)
	return t, err
}

func (s *Service) GetThreshold(ctx context.Context, tenantID, channelID string) (coldchain.Threshold, error) {
	t, err := scanThreshold(s.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, channel_id, min_value, max_value, duration_sec, severity, active, created_at, updated_at
		FROM coldchain_thresholds WHERE tenant_id=$1 AND channel_id=$2`, tenantID, channelID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return coldchain.Threshold{}, apperr.NotFound("threshold")
		}
		return coldchain.Threshold{}, err
	}
	return t, nil
}

func (s *Service) PutThreshold(ctx context.Context, tenantID string, in coldchain.PutThresholdInput) (coldchain.Threshold, error) {
	channelID := strings.TrimSpace(in.ChannelID)
	if channelID == "" {
		return coldchain.Threshold{}, apperr.Validation("channelId required", apperr.FieldIssue{Field: "channelId", Issue: "required"})
	}
	var chKey string
	err := s.Pool.QueryRow(ctx, `
		SELECT channel_key FROM coldchain_channels WHERE tenant_id=$1 AND id=$2`, tenantID, channelID).Scan(&chKey)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return coldchain.Threshold{}, apperr.NotFound("channel")
		}
		return coldchain.Threshold{}, err
	}
	if chKey == telemetry.ChannelDoorOpen {
		return coldchain.Threshold{}, apperr.Validation("door_open uses presence alerts, not min/max thresholds", apperr.FieldIssue{Field: "channelId", Issue: "unsupported"})
	}
	if in.MinValue == nil && in.MaxValue == nil {
		return coldchain.Threshold{}, apperr.Validation("minValue or maxValue required", apperr.FieldIssue{Field: "minValue", Issue: "required"})
	}
	if in.MinValue != nil && in.MaxValue != nil && *in.MinValue > *in.MaxValue {
		return coldchain.Threshold{}, apperr.Validation("minValue must be <= maxValue", apperr.FieldIssue{Field: "minValue", Issue: "invalid"})
	}
	dur := in.DurationSec
	if dur <= 0 {
		dur = coldchain.DefaultDurationSec
	}
	sev := strings.ToLower(strings.TrimSpace(in.Severity))
	if sev == "" {
		sev = "warning"
	}
	switch sev {
	case "info", "warning", "critical":
	default:
		return coldchain.Threshold{}, apperr.Validation("invalid severity", apperr.FieldIssue{Field: "severity", Issue: "invalid"})
	}
	active := true
	if in.Active != nil {
		active = *in.Active
	}
	id := ids.New("cct")
	_, err = s.Pool.Exec(ctx, `
		INSERT INTO coldchain_thresholds (id, tenant_id, channel_id, min_value, max_value, duration_sec, severity, active)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
		ON CONFLICT (tenant_id, channel_id) DO UPDATE SET
			min_value = EXCLUDED.min_value,
			max_value = EXCLUDED.max_value,
			duration_sec = EXCLUDED.duration_sec,
			severity = EXCLUDED.severity,
			active = EXCLUDED.active,
			updated_at = now()`,
		id, tenantID, channelID, in.MinValue, in.MaxValue, dur, sev, active)
	if err != nil {
		return coldchain.Threshold{}, err
	}
	return s.GetThreshold(ctx, tenantID, channelID)
}

func scanExcursion(row pgx.Row) (coldchain.Excursion, error) {
	var e coldchain.Excursion
	err := row.Scan(
		&e.ID, &e.TenantID, &e.VehicleID, &e.ChannelID, &e.ChannelKey, &e.Status,
		&e.MinObserved, &e.MaxObserved, &e.ThresholdMin, &e.ThresholdMax,
		&e.StartedAt, &e.OpenedAt, &e.EndedAt, &e.AckedAt, &e.AckedBy, &e.AlertID,
		&e.CreatedAt, &e.UpdatedAt,
	)
	return e, err
}

func (s *Service) ListExcursions(ctx context.Context, tenantID string, opts coldchain.ListExcursionsOpts) ([]coldchain.Excursion, error) {
	limit := opts.Limit
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	to := opts.To
	if to.IsZero() {
		to = time.Now().UTC()
	}
	from := opts.From
	if from.IsZero() {
		from = to.Add(-7 * 24 * time.Hour)
	}
	q := `
		SELECT id, tenant_id, vehicle_id, channel_id, channel_key, status,
			min_observed, max_observed, threshold_min, threshold_max,
			started_at, opened_at, ended_at, acked_at, acked_by, alert_id, created_at, updated_at
		FROM coldchain_excursions
		WHERE tenant_id=$1 AND started_at >= $2 AND started_at < $3`
	args := []any{tenantID, from, to}
	n := 4
	if opts.VehicleID != "" {
		q += ` AND vehicle_id=$` + strconv.Itoa(n)
		args = append(args, opts.VehicleID)
		n++
	}
	if opts.Status != "" {
		q += ` AND status=$` + strconv.Itoa(n)
		args = append(args, opts.Status)
		n++
	}
	q += ` ORDER BY started_at DESC LIMIT $` + strconv.Itoa(n)
	args = append(args, limit)

	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []coldchain.Excursion
	for rows.Next() {
		e, err := scanExcursion(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	if out == nil {
		out = []coldchain.Excursion{}
	}
	return out, rows.Err()
}

func (s *Service) AckExcursion(ctx context.Context, tenantID, id, userID string) (coldchain.Excursion, error) {
	now := time.Now().UTC()
	tag, err := s.Pool.Exec(ctx, `
		UPDATE coldchain_excursions
		SET status='acked', acked_at=$3, acked_by=$4, updated_at=now()
		WHERE tenant_id=$1 AND id=$2 AND status IN ('open','closed','acked')`,
		tenantID, id, now, strings.TrimSpace(userID))
	if err != nil {
		return coldchain.Excursion{}, err
	}
	if tag.RowsAffected() == 0 {
		return coldchain.Excursion{}, apperr.NotFound("excursion")
	}
	return scanExcursion(s.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, vehicle_id, channel_id, channel_key, status,
			min_observed, max_observed, threshold_min, threshold_max,
			started_at, opened_at, ended_at, acked_at, acked_by, alert_id, created_at, updated_at
		FROM coldchain_excursions WHERE tenant_id=$1 AND id=$2`, tenantID, id))
}
