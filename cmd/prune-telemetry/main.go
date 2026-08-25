// Command prune-telemetry deletes old rows from hot tables in small batches
// to bound disk/WAL growth without long locks.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/platform/config"
	"github.com/ostoul/ostoul-api/internal/platform/db"
	"github.com/ostoul/ostoul-api/internal/platform/logx"
)

const batchSize = 5000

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

	defaultPositionDays := durationEnvDays("OSTOUL_RETAIN_POSITIONS", 90)
	tiered := boolEnv("OSTOUL_HISTORY_TIERED", true)
	hotWindow := durationEnvDays("OSTOUL_HISTORY_HOT_WINDOW", 7)

	globalJobs := []struct {
		name   string
		retain time.Duration
		sql    string
	}{
		{
			name:   "processed_events",
			retain: durationEnvDays("OSTOUL_RETAIN_PROCESSED_EVENTS", 3),
			sql: `
				DELETE FROM processed_events
				WHERE ctid IN (
					SELECT ctid FROM processed_events
					WHERE processed_at < $1
					LIMIT $2
				)`,
		},
		{
			name:   "traccar_webhook_audit",
			retain: durationEnvDays("OSTOUL_RETAIN_WEBHOOK_AUDIT", 1),
			sql: `
				DELETE FROM traccar_webhook_audit
				WHERE ctid IN (
					SELECT ctid FROM traccar_webhook_audit
					WHERE received_at < $1
					LIMIT $2
				)`,
		},
		{
			name:   "event_outbox",
			retain: durationEnvDays("OSTOUL_RETAIN_EVENT_OUTBOX", 3),
			sql: `
				DELETE FROM event_outbox
				WHERE ctid IN (
					SELECT ctid FROM event_outbox
					WHERE published_at IS NOT NULL AND published_at < $1
					LIMIT $2
				)`,
		},
		{
			name:   "device_diagnostic_events",
			retain: durationEnvDays("OSTOUL_RETAIN_DEVICE_DIAGNOSTIC_EVENTS", 90),
			sql: `
				DELETE FROM device_diagnostic_events
				WHERE ctid IN (
					SELECT ctid FROM device_diagnostic_events
					WHERE at < $1
					LIMIT $2
				)`,
		},
		{
			name:   "geofence_events",
			retain: durationEnvDays("OSTOUL_RETAIN_GEOFENCE_EVENTS", 90),
			sql: `
				DELETE FROM geofence_events
				WHERE ctid IN (
					SELECT ctid FROM geofence_events
					WHERE occurred_at < $1
					LIMIT $2
				)`,
		},
		{
			name:   "notifications",
			retain: durationEnvDays("OSTOUL_RETAIN_NOTIFICATIONS", 30),
			sql: `
				DELETE FROM notifications
				WHERE ctid IN (
					SELECT ctid FROM notifications
					WHERE created_at < $1
					LIMIT $2
				)`,
		},
	}

	for _, j := range globalJobs {
		total, err := pruneBatched(ctx, pool, j.retain, j.sql)
		if err != nil {
			log.Error("prune", "table", j.name, "err", err)
			os.Exit(1)
		}
		fmt.Printf("%-28s deleted=%d retain=%s\n", j.name, total, j.retain)
	}

	rawRetainNote := "per-tenant retention_days"
	rawHot := time.Duration(0)
	if tiered {
		rawHot = hotWindow
		rawRetainNote = fmt.Sprintf("hot window %s (tiered)", hotWindow)
	}
	positionTotal, err := prunePositionsByTenant(ctx, pool, defaultPositionDays, rawHot)
	if err != nil {
		log.Error("prune", "table", "positions", "err", err)
		os.Exit(1)
	}
	fmt.Printf("%-28s deleted=%d retain=%s (default=%s)\n", "positions", positionTotal, rawRetainNote, defaultPositionDays)

	caggTotal, err := pruneCAGGByTenant(ctx, pool, defaultPositionDays)
	if err != nil {
		log.Error("prune", "table", "positions_1min", "err", err)
		os.Exit(1)
	}
	fmt.Printf("%-28s deleted=%d retain=per-tenant (default=%s)\n", "positions_1min", caggTotal, defaultPositionDays)

	log.Info("prune-telemetry complete")
}

func pruneBatched(ctx context.Context, pool *pgxpool.Pool, retain time.Duration, sql string) (int64, error) {
	cutoff := time.Now().UTC().Add(-retain)
	var total int64
	for {
		tag, err := pool.Exec(ctx, sql, cutoff, batchSize)
		if err != nil {
			return total, err
		}
		n := tag.RowsAffected()
		total += n
		if n < int64(batchSize) {
			break
		}
	}
	return total, nil
}

func listTenantRetentionJobs(ctx context.Context, pool *pgxpool.Pool, sourceSQL string, defaultDays int) ([]tenantJob, error) {
	rows, err := pool.Query(ctx, sourceSQL)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var jobs []tenantJob
	for rows.Next() {
		var tenantID string
		var retentionDays *int
		var legalHold bool
		if err := rows.Scan(&tenantID, &retentionDays, &legalHold); err != nil {
			return nil, err
		}
		retain, skip := tenantPositionRetain(defaultDays, retentionDays, legalHold)
		if skip {
			continue
		}
		jobs = append(jobs, tenantJob{
			tenantID: tenantID,
			retain:   retain,
		})
	}
	return jobs, rows.Err()
}

// tenantPositionRetain returns how long to keep position/CAGG rows for a tenant.
// legal_hold tenants are skipped entirely (Timescale global drop removed in 000111).
func tenantPositionRetain(defaultDays int, retentionDays *int, legalHold bool) (retain time.Duration, skip bool) {
	if legalHold {
		return 0, true
	}
	days := defaultDays
	if retentionDays != nil {
		days = *retentionDays
	}
	if days <= 0 {
		days = defaultDays
	}
	return time.Duration(days) * 24 * time.Hour, false
}

type tenantJob struct {
	tenantID string
	retain   time.Duration
}

// prunePositionsByTenant deletes raw positions older than each tenant's retention
// (or hotWindow when >0 for TSO S6 tiered). Uses recorded_at (hypertable time).
func prunePositionsByTenant(ctx context.Context, pool *pgxpool.Pool, defaultRetain, hotWindow time.Duration) (int64, error) {
	defaultDays := int(defaultRetain / (24 * time.Hour))
	if defaultDays <= 0 {
		defaultDays = 90
	}

	jobs, err := listTenantRetentionJobs(ctx, pool, `
		SELECT DISTINCT p.tenant_id, trs.retention_days, COALESCE(trs.legal_hold, false)
		FROM positions p
		LEFT JOIN tenant_retention_settings trs ON trs.tenant_id = p.tenant_id`, defaultDays)
	if err != nil {
		return 0, err
	}

	const positionSQL = `
		DELETE FROM positions
		WHERE ctid IN (
			SELECT ctid FROM positions
			WHERE tenant_id = $1 AND recorded_at < $2
			LIMIT $3
		)`

	var total int64
	for _, job := range jobs {
		retain := job.retain
		if hotWindow > 0 && (retain == 0 || hotWindow < retain) {
			retain = hotWindow
		}
		cutoff := time.Now().UTC().Add(-retain)
		for {
			tag, err := pool.Exec(ctx, positionSQL, job.tenantID, cutoff, batchSize)
			if err != nil {
				return total, err
			}
			n := tag.RowsAffected()
			total += n
			if n < int64(batchSize) {
				break
			}
		}
	}
	return total, nil
}

func pruneCAGGByTenant(ctx context.Context, pool *pgxpool.Pool, defaultRetain time.Duration) (int64, error) {
	defaultDays := int(defaultRetain / (24 * time.Hour))
	if defaultDays <= 0 {
		defaultDays = 90
	}

	var exists bool
	if err := pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM pg_matviews WHERE matviewname = 'positions_1min'
		)`).Scan(&exists); err != nil {
		return 0, err
	}
	if !exists {
		return 0, nil
	}

	jobs, err := listTenantRetentionJobs(ctx, pool, `
		SELECT DISTINCT p.tenant_id, trs.retention_days, COALESCE(trs.legal_hold, false)
		FROM positions_1min p
		LEFT JOIN tenant_retention_settings trs ON trs.tenant_id = p.tenant_id`, defaultDays)
	if err != nil {
		return 0, err
	}

	const caggSQL = `
		DELETE FROM positions_1min
		WHERE ctid IN (
			SELECT ctid FROM positions_1min
			WHERE tenant_id = $1 AND bucket < $2
			LIMIT $3
		)`

	var total int64
	for _, job := range jobs {
		cutoff := time.Now().UTC().Add(-job.retain)
		for {
			tag, err := pool.Exec(ctx, caggSQL, job.tenantID, cutoff, batchSize)
			if err != nil {
				return total, err
			}
			n := tag.RowsAffected()
			total += n
			if n < int64(batchSize) {
				break
			}
		}
	}
	return total, nil
}

func durationEnvDays(key string, defaultDays int) time.Duration {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return time.Duration(defaultDays) * 24 * time.Hour
	}
	if d, err := time.ParseDuration(v); err == nil {
		return d
	}
	if n, err := strconv.Atoi(v); err == nil && n > 0 {
		return time.Duration(n) * 24 * time.Hour
	}
	return time.Duration(defaultDays) * 24 * time.Hour
}

func boolEnv(key string, def bool) bool {
	v := strings.TrimSpace(strings.ToLower(os.Getenv(key)))
	if v == "" {
		return def
	}
	return v == "1" || v == "true" || v == "yes" || v == "on"
}
