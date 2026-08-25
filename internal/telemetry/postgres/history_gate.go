package postgres

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/platform/ttlcache"
	"github.com/ostoul/ostoul-api/internal/telemetry"
)

// HistoryGateLookup loads last history samples and D7/D8 exceptions for S5.
type HistoryGateLookup struct {
	Pool *pgxpool.Pool
	// ExceptionCache TTL-caches active-trip / cold-channel flags (nil = query every batch).
	ExceptionCache *ttlcache.Cache[bool]
}

func (l *HistoryGateLookup) cacheKey(kind, tenantID, vehicleID string) string {
	return kind + ":" + tenantID + ":" + vehicleID
}

func vehicleMapKey(tenantID, vehicleID string) string {
	return tenantID + "\x00" + vehicleID
}

// LastHistorySamples returns last history gate state for vehicles (missing = first sample).
func (l *HistoryGateLookup) LastHistorySamples(ctx context.Context, positions []telemetry.Position) (map[string]telemetry.HistorySample, error) {
	out := make(map[string]telemetry.HistorySample)
	if l == nil || l.Pool == nil || len(positions) == 0 {
		return out, nil
	}
	tenants := make([]string, 0, len(positions))
	vehicles := make([]string, 0, len(positions))
	seen := map[string]struct{}{}
	for _, p := range positions {
		if p.TenantID == "" || p.VehicleID == "" {
			continue
		}
		k := vehicleMapKey(p.TenantID, p.VehicleID)
		if _, ok := seen[k]; ok {
			continue
		}
		seen[k] = struct{}{}
		tenants = append(tenants, p.TenantID)
		vehicles = append(vehicles, p.VehicleID)
	}
	if len(vehicles) == 0 {
		return out, nil
	}
	rows, err := l.Pool.Query(ctx, `
		SELECT tenant_id, vehicle_id,
		       last_history_lat, last_history_lng, last_history_speed_kmh,
		       last_history_ignition, last_history_sample_at, last_history_attrs
		FROM vehicle_current_state
		WHERE (tenant_id, vehicle_id) IN (
			SELECT * FROM UNNEST($1::text[], $2::text[]) AS t(tenant_id, vehicle_id)
		)
		  AND last_history_sample_at IS NOT NULL
		  AND last_history_lat IS NOT NULL
		  AND last_history_lng IS NOT NULL`, tenants, vehicles)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var tenantID, vehicleID string
		var lat, lng *float64
		var speed *float32
		var ign *bool
		var at *time.Time
		var attrs []byte
		if err := rows.Scan(&tenantID, &vehicleID, &lat, &lng, &speed, &ign, &at, &attrs); err != nil {
			return nil, err
		}
		if lat == nil || lng == nil || at == nil {
			continue
		}
		s := telemetry.HistorySample{Lat: *lat, Lng: *lng, Ignition: ign, At: at.UTC()}
		if speed != nil {
			s.SpeedKmh = float64(*speed)
		}
		_ = json.Unmarshal(attrs, &s.Attrs)
		out[vehicleMapKey(tenantID, vehicleID)] = s
	}
	return out, rows.Err()
}

// ActiveTripVehicles returns vehicles with an active trip (D8).
func (l *HistoryGateLookup) ActiveTripVehicles(ctx context.Context, positions []telemetry.Position) (map[string]bool, error) {
	return l.boolFlags(ctx, positions, "trip", `
		SELECT tenant_id, vehicle_id FROM trips
		WHERE status = 'active'
		  AND (tenant_id, vehicle_id) IN (
			SELECT * FROM UNNEST($1::text[], $2::text[]) AS t(tenant_id, vehicle_id)
		)`)
}

// ColdChannelVehicles returns vehicles with enabled cold-chain channels (D7).
func (l *HistoryGateLookup) ColdChannelVehicles(ctx context.Context, positions []telemetry.Position) (map[string]bool, error) {
	return l.boolFlags(ctx, positions, "cold", `
		SELECT DISTINCT c.tenant_id, c.vehicle_id
		FROM coldchain_channels c
		INNER JOIN coldchain_thresholds t
		  ON t.tenant_id = c.tenant_id AND t.channel_id = c.id AND t.active
		WHERE c.enabled
		  AND (c.tenant_id, c.vehicle_id) IN (
			SELECT * FROM UNNEST($1::text[], $2::text[]) AS t(tenant_id, vehicle_id)
		)`)
}

func (l *HistoryGateLookup) boolFlags(ctx context.Context, positions []telemetry.Position, kind, sql string) (map[string]bool, error) {
	out := make(map[string]bool)
	if l == nil || l.Pool == nil || len(positions) == 0 {
		return out, nil
	}
	tenants := make([]string, 0, len(positions))
	vehicles := make([]string, 0, len(positions))
	needQuery := false
	seen := map[string]struct{}{}
	for _, p := range positions {
		if p.TenantID == "" || p.VehicleID == "" {
			continue
		}
		k := vehicleMapKey(p.TenantID, p.VehicleID)
		if _, ok := seen[k]; ok {
			continue
		}
		seen[k] = struct{}{}
		if l.ExceptionCache != nil {
			if v, ok := l.ExceptionCache.Get(l.cacheKey(kind, p.TenantID, p.VehicleID)); ok {
				if v {
					out[k] = true
				}
				continue
			}
		}
		needQuery = true
		tenants = append(tenants, p.TenantID)
		vehicles = append(vehicles, p.VehicleID)
	}
	if !needQuery {
		return out, nil
	}
	rows, err := l.Pool.Query(ctx, sql, tenants, vehicles)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := map[string]bool{}
	for rows.Next() {
		var tenantID, vehicleID string
		if err := rows.Scan(&tenantID, &vehicleID); err != nil {
			return nil, err
		}
		k := vehicleMapKey(tenantID, vehicleID)
		found[k] = true
		out[k] = true
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if l.ExceptionCache != nil {
		for i := range tenants {
			k := vehicleMapKey(tenants[i], vehicles[i])
			v := found[k]
			l.ExceptionCache.Set(l.cacheKey(kind, tenants[i], vehicles[i]), v)
			if v {
				out[k] = true
			}
		}
	}
	return out, nil
}

// StampHistorySamples updates VCS last_history_* for positions that became history rows.
func StampHistorySamples(ctx context.Context, tx pgx.Tx, positions []telemetry.Position) error {
	if len(positions) == 0 {
		return nil
	}
	b := &pgx.Batch{}
	n := 0
	for _, p := range positions {
		if p.VehicleID == "" || p.TenantID == "" {
			continue
		}
		at := p.RecordedAt
		if at.IsZero() {
			at = p.ReceivedAt
		}
		attrs := []byte("{}")
		if p.Attributes != nil {
			if raw, err := json.Marshal(p.Attributes); err == nil && len(raw) > 0 && string(raw) != "null" {
				attrs = raw
			}
		}
		b.Queue(`
			UPDATE vehicle_current_state SET
				last_history_sample_at = $3,
				last_history_lat = $4,
				last_history_lng = $5,
				last_history_speed_kmh = $6,
				last_history_ignition = $7,
				last_history_attrs = $8::jsonb
			WHERE vehicle_id = $1 AND tenant_id = $2
			  AND (last_history_sample_at IS NULL OR last_history_sample_at <= $3)`,
			p.VehicleID, p.TenantID, at, p.Lat, p.Lng, p.SpeedKmh, p.Ignition, string(attrs),
		)
		n++
	}
	if n == 0 {
		return nil
	}
	br := tx.SendBatch(ctx, b)
	for i := 0; i < n; i++ {
		if _, err := br.Exec(); err != nil {
			_ = br.Close()
			return err
		}
	}
	return br.Close()
}
