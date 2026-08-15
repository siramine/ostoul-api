package postgres

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/billing"
	"github.com/ostoul/ostoul-api/internal/construction"
	"github.com/ostoul/ostoul-api/internal/eventbus"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

const maxEstimateGap = time.Hour

// Service implements construction.Service (O13 CX1 + CX2).
type Service struct {
	Pool *pgxpool.Pool
	Bus  eventbus.Bus
}

func (s *Service) publish(ctx context.Context, typ eventbus.Type, tenantID, idem string, payload map[string]any) {
	if s.Bus == nil {
		return
	}
	_ = s.Bus.Publish(ctx, eventbus.Envelope{
		ID:             ids.New("evt"),
		Type:           typ,
		TenantID:       tenantID,
		OccurredAt:     time.Now().UTC(),
		IdempotencyKey: idem,
		Producer:       "construction",
		Payload:        payload,
	})
}

func (s *Service) TenantHasConstruction(ctx context.Context, tenantID string) (bool, error) {
	var plan string
	err := s.Pool.QueryRow(ctx, `SELECT plan FROM tenants WHERE id=$1`, tenantID).Scan(&plan)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return billing.HasEntitlement(plan, billing.EntitlementConstruction), nil
}

func (s *Service) GetAsset(ctx context.Context, tenantID, vehicleID string) (construction.Asset, error) {
	a, err := s.scanAsset(ctx, `
		SELECT a.tenant_id, a.vehicle_id, a.equipment_class, a.hour_meter_source, a.label,
		       a.current_hours, a.current_source, a.last_sample_at, a.created_at, a.updated_at,
		       COALESCE(v.plate, '')
		FROM construction_assets a
		LEFT JOIN vehicles v ON v.id = a.vehicle_id AND v.tenant_id = a.tenant_id
		WHERE a.tenant_id=$1 AND a.vehicle_id=$2`, tenantID, vehicleID)
	if errors.Is(err, pgx.ErrNoRows) {
		return construction.Asset{}, apperr.NotFound("construction asset")
	}
	return a, err
}

func (s *Service) EnsureAsset(ctx context.Context, tenantID, vehicleID string) (construction.Asset, error) {
	var exists bool
	if err := s.Pool.QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM vehicles WHERE id=$1 AND tenant_id=$2 AND deleted_at IS NULL)`,
		vehicleID, tenantID).Scan(&exists); err != nil {
		return construction.Asset{}, err
	}
	if !exists {
		return construction.Asset{}, apperr.NotFound("vehicle")
	}
	now := time.Now().UTC()
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO construction_assets (tenant_id, vehicle_id, equipment_class, hour_meter_source, label, created_at, updated_at)
		VALUES ($1,$2,'','auto','',$3,$3)
		ON CONFLICT (tenant_id, vehicle_id) DO NOTHING`, tenantID, vehicleID, now)
	if err != nil {
		return construction.Asset{}, err
	}
	return s.GetAsset(ctx, tenantID, vehicleID)
}

func (s *Service) PatchAsset(ctx context.Context, tenantID, vehicleID string, in construction.PatchAssetInput) (construction.Asset, error) {
	a, err := s.EnsureAsset(ctx, tenantID, vehicleID)
	if err != nil {
		return construction.Asset{}, err
	}
	if in.EquipmentClass != nil {
		a.EquipmentClass = strings.TrimSpace(*in.EquipmentClass)
	}
	if in.Label != nil {
		a.Label = strings.TrimSpace(*in.Label)
	}
	if in.HourMeterSource != nil {
		src := strings.ToLower(strings.TrimSpace(*in.HourMeterSource))
		switch src {
		case construction.SourceAuto, construction.SourceCAN, construction.SourceEstimated:
			a.HourMeterSource = src
		default:
			return construction.Asset{}, apperr.Validation("invalid hourMeterSource", apperr.FieldIssue{
				Field: "hourMeterSource", Issue: "must be auto, can, or estimated",
			})
		}
	}
	now := time.Now().UTC()
	_, err = s.Pool.Exec(ctx, `
		UPDATE construction_assets
		SET equipment_class=$3, hour_meter_source=$4, label=$5, updated_at=$6
		WHERE tenant_id=$1 AND vehicle_id=$2`,
		tenantID, vehicleID, a.EquipmentClass, a.HourMeterSource, a.Label, now)
	if err != nil {
		return construction.Asset{}, err
	}
	return s.GetAsset(ctx, tenantID, vehicleID)
}

func (s *Service) ListAssets(ctx context.Context, tenantID string) ([]construction.Asset, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT a.tenant_id, a.vehicle_id, a.equipment_class, a.hour_meter_source, a.label,
		       a.current_hours, a.current_source, a.last_sample_at, a.created_at, a.updated_at,
		       COALESCE(v.plate, '')
		FROM construction_assets a
		LEFT JOIN vehicles v ON v.id = a.vehicle_id AND v.tenant_id = a.tenant_id
		WHERE a.tenant_id=$1
		ORDER BY COALESCE(v.plate, a.vehicle_id)`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]construction.Asset, 0)
	for rows.Next() {
		a, err := scanAssetRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Service) ListHours(ctx context.Context, tenantID string, opts construction.ListHoursOpts) ([]construction.HourEntry, error) {
	from, to := opts.From, opts.To
	if to.IsZero() {
		to = time.Now().UTC()
	}
	if from.IsZero() {
		from = to.AddDate(0, 0, -30)
	}
	limit := opts.Limit
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	args := []any{tenantID, from.UTC().Truncate(24 * time.Hour), to.UTC()}
	q := `
		SELECT l.id, l.tenant_id, l.vehicle_id, l.day::text, l.hours_start, l.hours_end, l.delta_hours, l.source, l.updated_at,
		       COALESCE(v.plate, '')
		FROM construction_hour_ledger l
		LEFT JOIN vehicles v ON v.id = l.vehicle_id AND v.tenant_id = l.tenant_id
		WHERE l.tenant_id=$1 AND l.day >= $2::date AND l.day <= $3::date`
	if opts.VehicleID != "" {
		args = append(args, opts.VehicleID)
		q += ` AND l.vehicle_id=$4`
	}
	args = append(args, limit)
	if opts.VehicleID != "" {
		q += ` ORDER BY l.day DESC LIMIT $5`
	} else {
		q += ` ORDER BY l.day DESC, COALESCE(v.plate, l.vehicle_id) LIMIT $4`
	}
	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]construction.HourEntry, 0)
	for rows.Next() {
		var e construction.HourEntry
		if err := rows.Scan(&e.ID, &e.TenantID, &e.VehicleID, &e.Day, &e.HoursStart, &e.HoursEnd, &e.DeltaHours, &e.Source, &e.UpdatedAt, &e.Plate); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Service) Utilization(ctx context.Context, tenantID string, opts construction.UtilizationOpts) ([]construction.UtilizationRow, error) {
	from, to := opts.From, opts.To
	if to.IsZero() {
		to = time.Now().UTC()
	}
	if from.IsZero() {
		from = to.AddDate(0, 0, -30)
	}
	args := []any{tenantID, from.UTC().Truncate(24 * time.Hour), to.UTC()}
	q := `
		SELECT l.vehicle_id, COALESCE(v.plate, ''),
		       COALESCE(SUM(l.delta_hours), 0),
		       COUNT(*)::int,
		       CASE
		         WHEN COUNT(DISTINCT l.source) > 1 THEN 'mixed'
		         ELSE MIN(l.source)
		       END
		FROM construction_hour_ledger l
		LEFT JOIN vehicles v ON v.id = l.vehicle_id AND v.tenant_id = l.tenant_id
		WHERE l.tenant_id=$1 AND l.day >= $2::date AND l.day <= $3::date`
	if opts.SiteID != "" {
		args = append(args, opts.SiteID, from.UTC(), to.UTC())
		q += `
		  AND EXISTS (
		    SELECT 1 FROM construction_assignments a
		    WHERE a.tenant_id = l.tenant_id AND a.vehicle_id = l.vehicle_id
		      AND a.worksite_id = $4
		      AND a.starts_at < $6
		      AND (a.ends_at IS NULL OR a.ends_at > $5)
		  )`
	}
	q += `
		GROUP BY l.vehicle_id, v.plate
		ORDER BY COALESCE(v.plate, l.vehicle_id)`
	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]construction.UtilizationRow, 0)
	for rows.Next() {
		var r construction.UtilizationRow
		if err := rows.Scan(&r.VehicleID, &r.Plate, &r.DeltaHours, &r.DayCount, &r.Source); err != nil {
			return nil, err
		}
		r.WorkingHours = r.DeltaHours
		out = append(out, r)
	}
	return out, rows.Err()
}

// AdvanceHours applies CAN or ignition-estimated hours to the daily ledger.
func (s *Service) AdvanceHours(ctx context.Context, tenantID, vehicleID string, at time.Time, canHours *float64, ignition bool) (construction.AdvanceResult, error) {
	at = at.UTC()
	a, err := s.EnsureAsset(ctx, tenantID, vehicleID)
	if err != nil {
		return construction.AdvanceResult{}, err
	}

	preferCAN := a.HourMeterSource == construction.SourceAuto || a.HourMeterSource == construction.SourceCAN
	preferEst := a.HourMeterSource == construction.SourceAuto || a.HourMeterSource == construction.SourceEstimated

	var newHours float64
	var source string
	var delta float64

	switch {
	case preferCAN && canHours != nil:
		h := *canHours
		if a.CurrentHours != nil && h+1e-6 < *a.CurrentHours {
			// Non-decreasing: ignore reverse CAN jumps.
			_ = s.touchSample(ctx, tenantID, vehicleID, at)
			return construction.AdvanceResult{}, nil
		}
		if a.CurrentHours != nil {
			delta = h - *a.CurrentHours
			if delta < 0 {
				delta = 0
			}
		}
		newHours = h
		source = construction.SourceCAN
	case preferEst && ignition:
		prev := 0.0
		if a.CurrentHours != nil {
			prev = *a.CurrentHours
		}
		if a.CurrentSource == construction.SourceCAN && a.HourMeterSource == construction.SourceAuto {
			// Keep CAN meter; do not overwrite with estimates.
			_ = s.touchSample(ctx, tenantID, vehicleID, at)
			return construction.AdvanceResult{}, nil
		}
		add := 0.0
		if a.LastSampleAt != nil {
			gap := at.Sub(*a.LastSampleAt)
			if gap > 0 && gap <= maxEstimateGap {
				add = gap.Hours()
			}
		}
		if add <= 0 {
			_ = s.touchSample(ctx, tenantID, vehicleID, at)
			return construction.AdvanceResult{}, nil
		}
		newHours = prev + add
		delta = add
		source = construction.SourceEstimated
	default:
		_ = s.touchSample(ctx, tenantID, vehicleID, at)
		return construction.AdvanceResult{}, nil
	}

	day := at.Truncate(24 * time.Hour)
	dayStr := day.Format("2006-01-02")
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return construction.AdvanceResult{}, err
	}
	defer tx.Rollback(ctx)

	var hoursStart, hoursEnd float64
	var ledSource string
	var ledID string
	err = tx.QueryRow(ctx, `
		SELECT id, hours_start, hours_end, source FROM construction_hour_ledger
		WHERE tenant_id=$1 AND vehicle_id=$2 AND day=$3::date`,
		tenantID, vehicleID, dayStr).Scan(&ledID, &hoursStart, &hoursEnd, &ledSource)
	if errors.Is(err, pgx.ErrNoRows) {
		ledID = ids.New("chl")
		hoursStart = newHours - delta
		if hoursStart < 0 {
			hoursStart = 0
		}
		hoursEnd = newHours
		ledSource = source
		_, err = tx.Exec(ctx, `
			INSERT INTO construction_hour_ledger (id, tenant_id, vehicle_id, day, hours_start, hours_end, delta_hours, source, updated_at)
			VALUES ($1,$2,$3,$4::date,$5,$6,$7,$8,$9)`,
			ledID, tenantID, vehicleID, dayStr, hoursStart, hoursEnd, hoursEnd-hoursStart, ledSource, at)
		if err != nil {
			return construction.AdvanceResult{}, err
		}
	} else if err != nil {
		return construction.AdvanceResult{}, err
	} else {
		if newHours+1e-6 < hoursEnd && source == construction.SourceCAN {
			_ = s.touchSample(ctx, tenantID, vehicleID, at)
			_ = tx.Rollback(ctx)
			return construction.AdvanceResult{}, nil
		}
		if newHours > hoursEnd {
			hoursEnd = newHours
		}
		if ledSource != source {
			ledSource = construction.SourceMixed
		}
		deltaDay := hoursEnd - hoursStart
		if deltaDay < 0 {
			deltaDay = 0
		}
		_, err = tx.Exec(ctx, `
			UPDATE construction_hour_ledger
			SET hours_end=$4, delta_hours=$5, source=$6, updated_at=$7
			WHERE tenant_id=$1 AND vehicle_id=$2 AND day=$3::date`,
			tenantID, vehicleID, dayStr, hoursEnd, deltaDay, ledSource, at)
		if err != nil {
			return construction.AdvanceResult{}, err
		}
	}

	_, err = tx.Exec(ctx, `
		UPDATE construction_assets
		SET current_hours=$3, current_source=$4, last_sample_at=$5, updated_at=$5
		WHERE tenant_id=$1 AND vehicle_id=$2`,
		tenantID, vehicleID, newHours, source, at)
	if err != nil {
		return construction.AdvanceResult{}, err
	}

	// Estimated path: refresh VCS when no CAN meter is present.
	if source == construction.SourceEstimated {
		_, _ = tx.Exec(ctx, `
			UPDATE vehicle_current_state
			SET engine_hours = CASE
			      WHEN engine_hours IS NULL OR engine_hours_updated_at IS NULL THEN $3
			      WHEN engine_hours <= $3 THEN $3
			      ELSE engine_hours
			    END,
			    engine_hours_updated_at = CASE
			      WHEN engine_hours IS NULL OR engine_hours <= $3 THEN $4
			      ELSE engine_hours_updated_at
			    END
			WHERE tenant_id=$1 AND vehicle_id=$2`, tenantID, vehicleID, newHours, at)
	}

	if err := tx.Commit(ctx); err != nil {
		return construction.AdvanceResult{}, err
	}

	res := construction.AdvanceResult{
		Applied: true, VehicleID: vehicleID, Hours: newHours, Delta: delta, Source: source, Day: dayStr,
	}
	if delta > 0 || source == construction.SourceCAN {
		s.publish(ctx, eventbus.TypeConstructionHoursUpdated, tenantID,
			"cx.hours:"+tenantID+":"+vehicleID+":"+dayStr+":"+at.Format(time.RFC3339Nano),
			map[string]any{
				"vehicleId": vehicleID,
				"hours":     newHours,
				"source":    source,
				"delta":     delta,
				"day":       dayStr,
			})
	}
	return res, nil
}

func (s *Service) touchSample(ctx context.Context, tenantID, vehicleID string, at time.Time) error {
	_, err := s.Pool.Exec(ctx, `
		UPDATE construction_assets SET last_sample_at=$3, updated_at=$3
		WHERE tenant_id=$1 AND vehicle_id=$2`, tenantID, vehicleID, at)
	return err
}

func (s *Service) scanAsset(ctx context.Context, q string, args ...any) (construction.Asset, error) {
	row := s.Pool.QueryRow(ctx, q, args...)
	return scanAssetQuerier(row)
}

type scannable interface {
	Scan(dest ...any) error
}

func scanAssetQuerier(row scannable) (construction.Asset, error) {
	var a construction.Asset
	var cur sql.NullFloat64
	var last sql.NullTime
	err := row.Scan(
		&a.TenantID, &a.VehicleID, &a.EquipmentClass, &a.HourMeterSource, &a.Label,
		&cur, &a.CurrentSource, &last, &a.CreatedAt, &a.UpdatedAt, &a.Plate,
	)
	if err != nil {
		return construction.Asset{}, err
	}
	if cur.Valid {
		v := cur.Float64
		a.CurrentHours = &v
	}
	if last.Valid {
		t := last.Time.UTC()
		a.LastSampleAt = &t
	}
	return a, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanAssetRow(rows rowScanner) (construction.Asset, error) {
	return scanAssetQuerier(rows)
}
