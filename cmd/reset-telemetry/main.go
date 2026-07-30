// Command reset-telemetry clears trips, alerts, positions, and related
// pipeline state while keeping fleets/vehicles/devices/geofences/rules.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	"github.com/ostoul/ostoul-api/internal/platform/config"
	"github.com/ostoul/ostoul-api/internal/platform/db"
	"github.com/ostoul/ostoul-api/internal/platform/logx"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("config", "err", err)
		os.Exit(1)
	}
	log := logx.New(cfg.LogLevel)
	slog.SetDefault(log)

	ctx := context.Background()
	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Error("db", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	tx, err := pool.Begin(ctx)
	if err != nil {
		log.Error("begin", "err", err)
		os.Exit(1)
	}
	defer tx.Rollback(ctx)

	_, err = tx.Exec(ctx, `
		TRUNCATE TABLE
			positions,
			trips,
			alerts,
			geofence_events,
			vehicle_geofence_state,
			vehicle_current_state,
			event_outbox,
			processed_events,
			event_dlq,
			traccar_webhook_audit,
			analytics_distance_day,
			analytics_position_day,
			notifications,
			webhook_deliveries
		RESTART IDENTITY CASCADE`)
	if err != nil {
		log.Error("truncate", "err", err)
		os.Exit(1)
	}

	_, err = tx.Exec(ctx, `
		UPDATE vehicles
		SET status = CASE
			WHEN status IN ('maintenance', 'critical') THEN status
			ELSE 'offline'
		END,
		updated_at = now()`)
	if err != nil {
		log.Error("reset vehicle status", "err", err)
		os.Exit(1)
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO vehicle_current_state (
			vehicle_id, tenant_id, presence, motion, override_status, updated_at
		)
		SELECT
			v.id,
			v.tenant_id,
			'offline',
			'parked',
			CASE WHEN v.status IN ('maintenance', 'critical') THEN v.status ELSE '' END,
			now()
		FROM vehicles v
		ON CONFLICT (vehicle_id) DO UPDATE SET
			presence = 'offline',
			motion = 'parked',
			lat = NULL,
			lng = NULL,
			speed_kmh = 0,
			ignition = NULL,
			heading = 0,
			last_event_at = NULL,
			last_position_at = NULL,
			last_online_at = NULL,
			override_status = EXCLUDED.override_status,
			updated_at = now()`)
	if err != nil {
		log.Error("reseed current-state", "err", err)
		os.Exit(1)
	}

	if err := tx.Commit(ctx); err != nil {
		log.Error("commit", "err", err)
		os.Exit(1)
	}

	type row struct {
		Name  string
		Count int64
	}
	counts := []row{
		{"positions", 0},
		{"trips", 0},
		{"alerts", 0},
		{"event_outbox", 0},
		{"processed_events", 0},
		{"notifications", 0},
		{"vehicle_current_state", 0},
	}
	for i := range counts {
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM `+counts[i].Name).Scan(&counts[i].Count); err != nil {
			log.Error("count", "table", counts[i].Name, "err", err)
			os.Exit(1)
		}
	}

	log.Info("telemetry reset complete")
	for _, c := range counts {
		fmt.Printf("%-24s %d\n", c.Name, c.Count)
	}
}
