package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/fuelanalytics"
)

// Service reads fuel logs and trip/distance rollups.
type Service struct{ Pool *pgxpool.Pool }

func (s *Service) Summary(ctx context.Context, tenantID string, from, to time.Time) (fuelanalytics.Summary, error) {
	from, to = normalizeRange(from, to)
	var out fuelanalytics.Summary
	out.PeriodStart = from
	out.PeriodEnd = to
	_ = s.Pool.QueryRow(ctx, `
		SELECT COALESCE(sum(liters),0), COALESCE(sum(cost_mad),0), count(DISTINCT vehicle_id)
		FROM fuel_logs
		WHERE tenant_id=$1 AND logged_at >= $2 AND logged_at < $3`, tenantID, from, to).
		Scan(&out.Liters, &out.CostMAD, &out.VehicleCount)
	_ = s.Pool.QueryRow(ctx, `
		SELECT COALESCE(sum(distance_km),0) FROM trips
		WHERE tenant_id=$1 AND status='completed' AND ended_at >= $2 AND ended_at < $3`, tenantID, from, to).
		Scan(&out.DistanceKm)
	if out.DistanceKm <= 0 {
		_ = s.Pool.QueryRow(ctx, `
			SELECT COALESCE(sum(distance_km),0) FROM analytics_distance_day
			WHERE tenant_id=$1 AND day >= $2::date AND day < $3::date`, tenantID, from, to).
			Scan(&out.DistanceKm)
		if out.DistanceKm > 0 {
			out.DataQuality = "distance from daily rollup (not trip-matched)"
		}
	}
	if out.DistanceKm > 0 {
		out.LitersPer100Km = out.Liters * 100 / out.DistanceKm
		out.CostPerKm = out.CostMAD / out.DistanceKm
	}
	if out.Liters == 0 {
		out.DataQuality = "no fuel logs in period"
	}
	rows, err := s.Pool.Query(ctx, `
		WITH days AS (
			SELECT generate_series($2::date, ($3::date - 1), interval '1 day')::date AS day
		),
		fuel AS (
			SELECT logged_at::date AS day, sum(liters) AS liters, sum(cost_mad) AS cost_mad
			FROM fuel_logs
			WHERE tenant_id=$1 AND logged_at >= $2 AND logged_at < $3
			GROUP BY logged_at::date
		),
		dist AS (
			SELECT ended_at::date AS day, sum(distance_km) AS distance_km
			FROM trips
			WHERE tenant_id=$1 AND status='completed' AND ended_at >= $2 AND ended_at < $3
			GROUP BY ended_at::date
		)
		SELECT d.day, COALESCE(f.liters,0), COALESCE(dist.distance_km,0), COALESCE(f.cost_mad,0)
		FROM days d
		LEFT JOIN fuel f ON f.day=d.day
		LEFT JOIN dist ON dist.day=d.day
		ORDER BY d.day`, tenantID, from, to)
	if err != nil {
		return fuelanalytics.Summary{}, err
	}
	defer rows.Close()
	out.Daily = make([]fuelanalytics.DailyPoint, 0)
	for rows.Next() {
		var point fuelanalytics.DailyPoint
		if err := rows.Scan(&point.Day, &point.Liters, &point.DistanceKm, &point.CostMAD); err != nil {
			return fuelanalytics.Summary{}, err
		}
		if point.DistanceKm > 0 {
			point.LPer100 = point.Liters * 100 / point.DistanceKm
		}
		out.Daily = append(out.Daily, point)
	}
	if err := rows.Err(); err != nil {
		return fuelanalytics.Summary{}, err
	}
	return out, nil
}

func (s *Service) ByVehicle(ctx context.Context, tenantID string, from, to time.Time) ([]fuelanalytics.VehicleRow, error) {
	from, to = normalizeRange(from, to)
	rows, err := s.Pool.Query(ctx, `
		WITH fuel AS (
			SELECT vehicle_id, sum(liters) AS liters, sum(cost_mad) AS cost_mad
			FROM fuel_logs
			WHERE tenant_id=$1 AND logged_at >= $2 AND logged_at < $3
			GROUP BY vehicle_id
		),
		dist AS (
			SELECT vehicle_id, COALESCE(sum(distance_km),0) AS distance_km
			FROM trips
			WHERE tenant_id=$1 AND status='completed' AND ended_at >= $2 AND ended_at < $3
			GROUP BY vehicle_id
		)
		SELECT f.vehicle_id, COALESCE(v.plate, f.vehicle_id), f.liters, f.cost_mad, COALESCE(d.distance_km,0)
		FROM fuel f
		LEFT JOIN dist d ON d.vehicle_id = f.vehicle_id
		LEFT JOIN vehicles v ON v.id = f.vehicle_id AND v.tenant_id = $1
		ORDER BY f.cost_mad DESC
		LIMIT 100`, tenantID, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]fuelanalytics.VehicleRow, 0)
	for rows.Next() {
		var r fuelanalytics.VehicleRow
		if err := rows.Scan(&r.VehicleID, &r.Plate, &r.Liters, &r.CostMAD, &r.DistanceKm); err != nil {
			return nil, err
		}
		if r.DistanceKm > 0 {
			r.LitersPer100Km = r.Liters * 100 / r.DistanceKm
			r.CostPerKm = r.CostMAD / r.DistanceKm
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func normalizeRange(from, to time.Time) (time.Time, time.Time) {
	if to.IsZero() {
		to = time.Now().UTC()
	}
	if from.IsZero() {
		from = to.Add(-30 * 24 * time.Hour)
	}
	if !to.After(from) {
		to = from.Add(24 * time.Hour)
	}
	return from.UTC(), to.UTC()
}
