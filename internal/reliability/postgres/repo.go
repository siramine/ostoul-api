package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/reliability"
	"github.com/ostoul/ostoul-api/internal/vehicles"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/paging"
)

// Service reads fleet reliability from vehicle_current_state + devices.
type Service struct{ Pool *pgxpool.Pool }

func (s *Service) Summary(ctx context.Context, tenantID string) (reliability.Summary, error) {
	var out reliability.Summary
	err := s.Pool.QueryRow(ctx, `
		WITH states AS (
			SELECT
				v.id AS vehicle_id,
				cs.device_id,
				CASE
					WHEN cs.vehicle_id IS NULL THEN 'offline'
					WHEN cs.presence = 'offline' THEN 'offline'
					WHEN cs.presence = 'stale' THEN 'stale'
					WHEN cs.presence = 'online'
					 AND cs.updated_at + cs.stale_after < now() THEN 'stale'
					WHEN cs.presence = 'online' THEN 'online'
					ELSE 'offline'
				END AS eff_presence
			FROM vehicles v
			LEFT JOIN vehicle_current_state cs
			  ON cs.vehicle_id = v.id AND cs.tenant_id = v.tenant_id
			WHERE v.tenant_id = $1
		)
		SELECT
			count(*)::int,
			count(*) FILTER (WHERE eff_presence = 'online')::int,
			count(*) FILTER (WHERE eff_presence = 'stale')::int,
			count(*) FILTER (WHERE eff_presence = 'offline')::int,
			count(*) FILTER (WHERE COALESCE(device_id, '') <> '')::int,
			count(*) FILTER (WHERE COALESCE(device_id, '') = '')::int
		FROM states`, tenantID).Scan(
		&out.TotalVehicles,
		&out.Online,
		&out.Stale,
		&out.Offline,
		&out.WithDevice,
		&out.WithoutDevice,
	)
	if err != nil {
		return reliability.Summary{}, err
	}
	out.StaleOrOffline = out.Stale + out.Offline
	return out, nil
}

func (s *Service) ListVehicles(ctx context.Context, tenantID string, f reliability.ListFilter) (paging.Result[reliability.VehicleHealth], error) {
	f.Params = f.Params.Normalize()
	presence := strings.ToLower(strings.TrimSpace(f.Presence))
	q := strings.TrimSpace(f.Query)

	args := []any{tenantID}
	where := []string{"v.tenant_id = $1"}
	argN := 2

	if f.VehicleID != "" {
		where = append(where, fmt.Sprintf("v.id = $%d", argN))
		args = append(args, f.VehicleID)
		argN++
	}

	if q != "" {
		where = append(where, fmt.Sprintf("(v.plate ILIKE $%d OR v.id ILIKE $%d)", argN, argN))
		args = append(args, "%"+q+"%")
		argN++
	}

	presenceExpr := `
		CASE
			WHEN cs.vehicle_id IS NULL THEN 'offline'
			WHEN cs.presence = 'offline' THEN 'offline'
			WHEN cs.presence = 'stale' THEN 'stale'
			WHEN cs.presence = 'online'
			 AND cs.updated_at + cs.stale_after < now() THEN 'stale'
			WHEN cs.presence = 'online' THEN 'online'
			ELSE 'offline'
		END`

	if presence == string(vehicles.PresenceOnline) ||
		presence == string(vehicles.PresenceStale) ||
		presence == string(vehicles.PresenceOffline) {
		where = append(where, fmt.Sprintf("(%s) = $%d", presenceExpr, argN))
		args = append(args, presence)
		argN++
	}

	whereSQL := strings.Join(where, " AND ")

	var total int
	countSQL := fmt.Sprintf(`
		SELECT count(*)
		FROM vehicles v
		LEFT JOIN vehicle_current_state cs
		  ON cs.vehicle_id = v.id AND cs.tenant_id = v.tenant_id
		WHERE %s`, whereSQL)
	if err := s.Pool.QueryRow(ctx, countSQL, args...).Scan(&total); err != nil {
		return paging.Result[reliability.VehicleHealth]{}, err
	}

	listArgs := append(append([]any{}, args...), f.PageSize, f.Offset())
	listSQL := fmt.Sprintf(`
		SELECT
			v.id,
			v.plate,
			%s AS eff_presence,
			COALESCE(cs.motion, 'parked'),
			COALESCE(NULLIF(cs.override_status, ''),
				CASE
					WHEN (%s) IN ('offline', 'stale') THEN 'offline'
					ELSE COALESCE(cs.motion, 'parked')
				END
			) AS eff_status,
			COALESCE(NULLIF(cs.device_id, ''), NULLIF(v.device_id, ''), ''),
			COALESCE(d.state, ''),
			COALESCE(d.firmware, ''),
			d.last_message_at,
			cs.last_position_at,
			cs.last_online_at,
			cs.updated_at,
			cs.ignition,
			cs.ext_power,
			cs.battery_pct,
			cs.gsm_signal,
			cs.satellites,
			cs.gps_accuracy_m,
			cs.diag_updated_at,
			COALESCE(cs.fault_codes, '[]'::jsonb),
			cs.lat,
			cs.lng
		FROM vehicles v
		LEFT JOIN vehicle_current_state cs
		  ON cs.vehicle_id = v.id AND cs.tenant_id = v.tenant_id
		LEFT JOIN devices d
		  ON d.tenant_id = v.tenant_id
		 AND d.id = COALESCE(NULLIF(cs.device_id, ''), NULLIF(v.device_id, ''))
		WHERE %s
		ORDER BY
			CASE (%s)
				WHEN 'stale' THEN 0
				WHEN 'offline' THEN 1
				ELSE 2
			END,
			v.plate ASC
		LIMIT $%d OFFSET $%d`,
		presenceExpr, presenceExpr, whereSQL, presenceExpr, argN, argN+1)

	rows, err := s.Pool.Query(ctx, listSQL, listArgs...)
	if err != nil {
		return paging.Result[reliability.VehicleHealth]{}, err
	}
	defer rows.Close()

	items := make([]reliability.VehicleHealth, 0, f.PageSize)
	for rows.Next() {
		var row reliability.VehicleHealth
		var deviceID, deviceState, firmware string
		var faultRaw []byte
		if err := rows.Scan(
			&row.VehicleID,
			&row.Plate,
			&row.Presence,
			&row.Motion,
			&row.Status,
			&deviceID,
			&deviceState,
			&firmware,
			&row.LastMessageAt,
			&row.LastPositionAt,
			&row.LastOnlineAt,
			&row.UpdatedAt,
			&row.Ignition,
			&row.ExtPower,
			&row.BatteryPct,
			&row.GsmSignal,
			&row.Satellites,
			&row.GpsAccuracyM,
			&row.DiagUpdatedAt,
			&faultRaw,
			&row.Lat,
			&row.Lng,
		); err != nil {
			return paging.Result[reliability.VehicleHealth]{}, err
		}
		_ = json.Unmarshal(faultRaw, &row.ActiveFaultCodes)
		if len(row.ActiveFaultCodes) == 0 {
			row.ActiveFaultCodes = nil
		}
		row.DeviceID = deviceID
		row.DeviceState = deviceState
		row.Firmware = firmware
		row.Recommendations = reliability.RecommendationCodes(row)
		items = append(items, row)
	}
	if err := rows.Err(); err != nil {
		return paging.Result[reliability.VehicleHealth]{}, err
	}
	return paging.NewResult(items, total, f.Params), nil
}

func (s *Service) VehicleTimeline(ctx context.Context, tenantID, vehicleID string, f reliability.TimelineFilter) (reliability.VehicleTimeline, error) {
	limit := f.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	res, err := s.ListVehicles(ctx, tenantID, reliability.ListFilter{
		VehicleID: vehicleID,
		Params:    paging.Params{Page: 1, PageSize: 1},
	})
	if err != nil {
		return reliability.VehicleTimeline{}, err
	}
	if len(res.Items) == 0 {
		return reliability.VehicleTimeline{}, apperr.NotFound("vehicle")
	}
	out := reliability.VehicleTimeline{Vehicle: res.Items[0], Events: []reliability.DiagnosticEvent{}}
	rows, err := s.Pool.Query(ctx, `
		SELECT id, at, kind, summary, attrs
		FROM device_diagnostic_events
		WHERE tenant_id=$1 AND vehicle_id=$2
		ORDER BY at DESC
		LIMIT $3`, tenantID, vehicleID, limit)
	if err != nil {
		return reliability.VehicleTimeline{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var event reliability.DiagnosticEvent
		var raw []byte
		if err := rows.Scan(&event.ID, &event.At, &event.Kind, &event.Summary, &raw); err != nil {
			return reliability.VehicleTimeline{}, err
		}
		_ = json.Unmarshal(raw, &event.Attrs)
		out.Events = append(out.Events, event)
	}
	if err := rows.Err(); err != nil {
		return reliability.VehicleTimeline{}, err
	}
	return out, nil
}
