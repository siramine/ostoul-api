package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/alerts"
	alertspg "github.com/ostoul/ostoul-api/internal/alerts/postgres"
	"github.com/ostoul/ostoul-api/internal/analytics"
	"github.com/ostoul/ostoul-api/internal/trips"
)

type AnalyticsService struct{ Pool *pgxpool.Pool }

func (s *AnalyticsService) Overview(ctx context.Context, tenantID string) (analytics.OverviewStats, error) {
	var st analytics.OverviewStats
	_ = s.Pool.QueryRow(ctx, `
		SELECT count(*) FROM vehicle_current_state cs
		WHERE cs.tenant_id=$1
		  AND COALESCE(NULLIF(cs.override_status,''),
		    CASE
		      WHEN cs.presence IN ('offline','stale') THEN 'offline'
		      WHEN cs.presence = 'online'
		       AND (cs.last_event_at IS NULL OR cs.last_event_at + cs.stale_after < now())
		      THEN 'offline'
		      ELSE cs.motion
		    END
		  ) IN ('moving','idling')`, tenantID).Scan(&st.ActiveVehicles)
	_ = s.Pool.QueryRow(ctx, `SELECT count(*) FROM trips WHERE tenant_id=$1 AND status='active'`, tenantID).Scan(&st.ActiveTrips)
	_ = s.Pool.QueryRow(ctx, `SELECT count(*) FROM alerts WHERE tenant_id=$1 AND status='active'`, tenantID).Scan(&st.OpenAlerts)
	_ = s.Pool.QueryRow(ctx, `
		SELECT COALESCE(sum(distance_km),0) FROM trips
		WHERE tenant_id=$1 AND started_at > now() - interval '24 hours'`, tenantID).Scan(&st.DistanceKm24h)
	return st, nil
}

func (s *AnalyticsService) StatusDistribution(ctx context.Context, tenantID string) ([]analytics.StatusSegment, error) {
	order := []string{"moving", "idling", "parked", "offline", "maintenance", "critical"}
	labels := map[string]string{
		"moving": "Moving", "idling": "Idling", "parked": "Parked",
		"offline": "Offline", "maintenance": "Maintenance", "critical": "Critical",
	}
	counts := map[string]int{}
	rows, err := s.Pool.Query(ctx, `
		SELECT
		  COALESCE(NULLIF(cs.override_status,''),
		    CASE
		      WHEN cs.presence IN ('offline','stale') THEN 'offline'
		      WHEN cs.presence = 'online'
		       AND (cs.last_event_at IS NULL OR cs.last_event_at + cs.stale_after < now())
		      THEN 'offline'
		      ELSE cs.motion
		    END
		  ) AS status,
		  count(*)
		FROM vehicle_current_state cs
		WHERE cs.tenant_id=$1
		GROUP BY 1`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var st string
		var n int
		if err := rows.Scan(&st, &n); err != nil {
			return nil, err
		}
		counts[st] = n
	}
	// Include vehicles that have no current-state row yet (count as offline).
	var orphan int
	_ = s.Pool.QueryRow(ctx, `
		SELECT count(*) FROM vehicles v
		WHERE v.tenant_id=$1
		  AND NOT EXISTS (
		    SELECT 1 FROM vehicle_current_state cs WHERE cs.vehicle_id=v.id AND cs.tenant_id=v.tenant_id
		  )`, tenantID).Scan(&orphan)
	counts["offline"] += orphan

	out := make([]analytics.StatusSegment, 0, len(order))
	for _, st := range order {
		out = append(out, analytics.StatusSegment{Label: labels[st], Count: counts[st]})
	}
	return out, rows.Err()
}

func (s *AnalyticsService) DistanceTrend(ctx context.Context, tenantID string, from, to time.Time) ([]float64, error) {
	if to.IsZero() {
		to = time.Now().UTC()
	}
	if from.IsZero() {
		from = to.Add(-14 * 24 * time.Hour)
	}
	if !to.After(from) {
		to = from.Add(24 * time.Hour)
	}
	byDay, err := s.distanceFromTrips(ctx, tenantID, from, to)
	if err != nil {
		return nil, err
	}
	rollup, err := s.distanceFromRollup(ctx, tenantID, from, to)
	if err != nil {
		return nil, err
	}
	for d, km := range rollup {
		byDay[d] = km
	}
	points := make([]float64, 0)
	for d := from.UTC().Truncate(24 * time.Hour); d.Before(to); d = d.Add(24 * time.Hour) {
		points = append(points, byDay[d])
	}
	if len(points) == 0 {
		points = []float64{0}
	}
	return points, nil
}

func (s *AnalyticsService) distanceFromRollup(ctx context.Context, tenantID string, from, to time.Time) (map[time.Time]float64, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT day, distance_km FROM analytics_distance_day
		WHERE tenant_id=$1 AND day >= $2::date AND day < $3::date
		ORDER BY day`, tenantID, from.Format("2006-01-02"), to.Format("2006-01-02"))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	byDay := map[time.Time]float64{}
	for rows.Next() {
		var day time.Time
		var km float64
		if err := rows.Scan(&day, &km); err != nil {
			return nil, err
		}
		byDay[day.UTC().Truncate(24*time.Hour)] = km
	}
	return byDay, rows.Err()
}

func (s *AnalyticsService) distanceFromTrips(ctx context.Context, tenantID string, from, to time.Time) (map[time.Time]float64, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT date_trunc('day', started_at AT TIME ZONE 'UTC') AS day,
		       COALESCE(sum(distance_km), 0)
		FROM trips
		WHERE tenant_id=$1 AND started_at >= $2 AND started_at < $3
		GROUP BY day
		ORDER BY day`, tenantID, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	byDay := map[time.Time]float64{}
	for rows.Next() {
		var day time.Time
		var km float64
		if err := rows.Scan(&day, &km); err != nil {
			return nil, err
		}
		byDay[day.UTC().Truncate(24*time.Hour)] = km
	}
	return byDay, rows.Err()
}

func (s *AnalyticsService) ActiveTrips(ctx context.Context, tenantID string) ([]analytics.ActiveTrip, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT t.id, COALESCE(v.plate, t.vehicle_id), COALESCE(d.name, ''),
		       t.started_at, t.distance_km,
		       COALESCE((
		         SELECT p.attributes->>'city' FROM positions p
		         WHERE p.tenant_id=t.tenant_id AND p.vehicle_id=t.vehicle_id
		           AND p.recorded_at >= t.started_at
		         ORDER BY p.recorded_at ASC LIMIT 1
		       ), ''),
		       COALESCE((
		         SELECT p.attributes->>'city' FROM positions p
		         WHERE p.tenant_id=t.tenant_id AND p.vehicle_id=t.vehicle_id
		           AND p.recorded_at >= t.started_at
		         ORDER BY p.recorded_at DESC LIMIT 1
		       ), '')
		FROM trips t
		LEFT JOIN vehicles v ON v.id=t.vehicle_id AND v.tenant_id=t.tenant_id
		LEFT JOIN drivers d ON d.id = COALESCE(NULLIF(t.driver_id,''), v.driver_id) AND d.tenant_id=t.tenant_id
		WHERE t.tenant_id=$1 AND t.status='active'
		ORDER BY t.started_at DESC
		LIMIT 12`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]analytics.ActiveTrip, 0)
	now := time.Now().UTC()
	for rows.Next() {
		var id, plate, driver, fromCity, toCity string
		var started time.Time
		var dist float64
		if err := rows.Scan(&id, &plate, &driver, &started, &dist, &fromCity, &toCity); err != nil {
			return nil, err
		}
		if fromCity == "" {
			fromCity = "—"
		}
		if toCity == "" {
			toCity = fromCity
		}
		if driver == "" {
			driver = "—"
		}
		out = append(out, analytics.ActiveTrip{
			ID:     id,
			Plate:  plate,
			Driver: driver,
			From:   fromCity,
			To:     toCity,
			Dist:   fmt.Sprintf("%.1f km", dist),
			Dur:    trips.FormatDuration(now.Sub(started)),
		})
	}
	return out, rows.Err()
}

func (s *AnalyticsService) RecentAlerts(ctx context.Context, tenantID string, limit int) ([]alerts.Alert, error) {
	repo := &alertspg.AlertRepo{Pool: s.Pool}
	return repo.ListRecent(ctx, tenantID, limit)
}
