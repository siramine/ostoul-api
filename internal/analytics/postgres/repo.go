package postgres

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/analytics"
)

type AnalyticsService struct{ Pool *pgxpool.Pool }

func (s *AnalyticsService) Overview(ctx context.Context, tenantID string) (analytics.OverviewStats, error) {
	var st analytics.OverviewStats
	_ = s.Pool.QueryRow(ctx, `SELECT count(*) FROM vehicles WHERE tenant_id=$1 AND status IN ('moving','idling')`, tenantID).Scan(&st.ActiveVehicles)
	_ = s.Pool.QueryRow(ctx, `SELECT count(*) FROM trips WHERE tenant_id=$1 AND status='active'`, tenantID).Scan(&st.ActiveTrips)
	_ = s.Pool.QueryRow(ctx, `SELECT count(*) FROM alerts WHERE tenant_id=$1 AND status='active'`, tenantID).Scan(&st.OpenAlerts)
	_ = s.Pool.QueryRow(ctx, `
		SELECT COALESCE(sum(distance_km),0) FROM trips
		WHERE tenant_id=$1 AND started_at > now() - interval '24 hours'`, tenantID).Scan(&st.DistanceKm24h)
	return st, nil
}
