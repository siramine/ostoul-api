package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/ostoul/ostoul-api/internal/dispatch"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

func (s *Service) GetSettings(ctx context.Context, tenantID string) (dispatch.TenantSettings, error) {
	var out dispatch.TenantSettings
	err := s.Repo.Pool.QueryRow(ctx, `
		SELECT tenant_id, detour_alert_enabled, detour_corridor_radius_m, detour_min_minutes,
			COALESCE(route_cost_per_km,0), updated_at
		FROM dispatch_tenant_settings WHERE tenant_id=$1`, tenantID).
		Scan(&out.TenantID, &out.DetourAlertEnabled, &out.DetourCorridorRadiusM, &out.DetourMinMinutes,
			&out.RouteCostPerKm, &out.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return dispatch.DefaultSettings(tenantID), nil
	}
	if err != nil {
		return out, err
	}
	return out, nil
}

func (s *Service) PatchSettings(ctx context.Context, tenantID string, in dispatch.PatchSettingsInput) (dispatch.TenantSettings, error) {
	cur, err := s.GetSettings(ctx, tenantID)
	if err != nil {
		return cur, err
	}
	if in.DetourAlertEnabled != nil {
		cur.DetourAlertEnabled = *in.DetourAlertEnabled
	}
	if in.DetourCorridorRadiusM != nil {
		if *in.DetourCorridorRadiusM < 0 {
			return cur, apperr.Validation("detourCorridorRadiusM must be >= 0", apperr.FieldIssue{Field: "detourCorridorRadiusM", Issue: "invalid"})
		}
		cur.DetourCorridorRadiusM = *in.DetourCorridorRadiusM
	}
	if in.DetourMinMinutes != nil {
		if *in.DetourMinMinutes < 1 || *in.DetourMinMinutes > 120 {
			return cur, apperr.Validation("detourMinMinutes must be 1–120", apperr.FieldIssue{Field: "detourMinMinutes", Issue: "invalid"})
		}
		cur.DetourMinMinutes = *in.DetourMinMinutes
	}
	if in.RouteCostPerKm != nil {
		if *in.RouteCostPerKm < 0 {
			return cur, apperr.Validation("routeCostPerKm must be >= 0", apperr.FieldIssue{Field: "routeCostPerKm", Issue: "invalid"})
		}
		cur.RouteCostPerKm = *in.RouteCostPerKm
	}
	cur.TenantID = tenantID
	cur.UpdatedAt = time.Now().UTC()
	_, err = s.Repo.Pool.Exec(ctx, `
		INSERT INTO dispatch_tenant_settings (
			tenant_id, detour_alert_enabled, detour_corridor_radius_m, detour_min_minutes, route_cost_per_km, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6)
		ON CONFLICT (tenant_id) DO UPDATE SET
			detour_alert_enabled = EXCLUDED.detour_alert_enabled,
			detour_corridor_radius_m = EXCLUDED.detour_corridor_radius_m,
			detour_min_minutes = EXCLUDED.detour_min_minutes,
			route_cost_per_km = EXCLUDED.route_cost_per_km,
			updated_at = EXCLUDED.updated_at`,
		tenantID, cur.DetourAlertEnabled, cur.DetourCorridorRadiusM, cur.DetourMinMinutes, cur.RouteCostPerKm, cur.UpdatedAt)
	if err != nil {
		return cur, err
	}
	return cur, nil
}

// DetourOffSince returns when the vehicle first went off corridor for this job, if tracked.
func (s *Service) DetourOffSince(ctx context.Context, tenantID, jobID string) (time.Time, float64, bool, error) {
	var since time.Time
	var dist float64
	err := s.Repo.Pool.QueryRow(ctx, `
		SELECT off_since, last_distance_m FROM dispatch_detour_off
		WHERE tenant_id=$1 AND job_id=$2`, tenantID, jobID).Scan(&since, &dist)
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, 0, false, nil
	}
	if err != nil {
		return time.Time{}, 0, false, err
	}
	return since, dist, true, nil
}

// MarkDetourOff records or refreshes off-corridor state (preserves off_since).
func (s *Service) MarkDetourOff(ctx context.Context, tenantID, jobID, vehicleID string, distanceM float64, at time.Time) error {
	_, err := s.Repo.Pool.Exec(ctx, `
		INSERT INTO dispatch_detour_off (tenant_id, job_id, vehicle_id, off_since, last_distance_m)
		VALUES ($1,$2,$3,$4,$5)
		ON CONFLICT (tenant_id, job_id) DO UPDATE SET
			vehicle_id = EXCLUDED.vehicle_id,
			last_distance_m = EXCLUDED.last_distance_m`,
		tenantID, jobID, vehicleID, at, distanceM)
	return err
}

// ClearDetourOff removes off-corridor state when back on planned path.
func (s *Service) ClearDetourOff(ctx context.Context, tenantID, jobID string) error {
	_, err := s.Repo.Pool.Exec(ctx, `
		DELETE FROM dispatch_detour_off WHERE tenant_id=$1 AND job_id=$2`, tenantID, jobID)
	return err
}

// VehiclePayloadCapacity returns payload_capacity_kg for a vehicle (0 when missing).
func (s *Service) VehiclePayloadCapacity(ctx context.Context, tenantID, vehicleID string) (float64, error) {
	if vehicleID == "" {
		return 0, nil
	}
	var capacity float64
	err := s.Repo.Pool.QueryRow(ctx, `
		SELECT COALESCE(payload_capacity_kg,0) FROM vehicles WHERE id=$1 AND tenant_id=$2`,
		vehicleID, tenantID).Scan(&capacity)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	return capacity, err
}
