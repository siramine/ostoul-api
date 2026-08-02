package telemetry

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// IsStaleVsCurrentState reports whether vehicle_current_state already has a newer fix.
// Prefer this over scanning the positions history table under high ingest rates.
func IsStaleVsCurrentState(ctx context.Context, pool *pgxpool.Pool, tenantID, vehicleID string, at time.Time) (bool, error) {
	if pool == nil || at.IsZero() || vehicleID == "" {
		return false, nil
	}
	var newer bool
	err := pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM vehicle_current_state
			WHERE tenant_id=$1 AND vehicle_id=$2
			  AND last_position_at IS NOT NULL AND last_position_at > $3
		)`, tenantID, vehicleID, at).Scan(&newer)
	return newer, err
}
