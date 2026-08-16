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

	defaultPositionDays := durationEnv("OSTOUL_RETAIN_POSITIONS", 90*24*time.Hour)

	// Ops-table defaults (P0-1): published outbox is short-lived inspection
	// history; processed_events must outlive ostoul.events (24h) plus lag /
	// recovery margin — keep ≥72h when events retain 24h.
	globalJobs := []struct {
		name   string
		retain time.Duration
		sql    string
	}{
		{
			name:   "processed_events",
			retain: durationEnv("OSTOUL_RETAIN_PROCESSED_EVENTS", 72*time.Hour),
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
			retain: durationEnv("OSTOUL_RETAIN_WEBHOOK_AUDIT", 24*time.Hour),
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
			retain: durationEnv("OSTOUL_RETAIN_EVENT_OUTBOX", 12*time.Hour),
			sql: `
				DELETE FROM event_outbox
				WHERE ctid IN (
					SELECT ctid FROM event_outbox
					WHERE published_at IS NOT NULL AND published_at < $1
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
		fmt.Printf("%-24s deleted=%d retain=%s\n", j.name, total, j.retain)
	}

	positionTotal, err := prunePositionsByTenant(ctx, pool, defaultPositionDays)
	if err != nil {
		log.Error("prune", "table", "positions", "err", err)
		os.Exit(1)
	}
	fmt.Printf("%-24s deleted=%d retain=per-tenant (default=%s)\n", "positions", positionTotal, defaultPositionDays)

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

func prunePositionsByTenant(ctx context.Context, pool *pgxpool.Pool, defaultRetain time.Duration) (int64, error) {
	defaultDays := int(defaultRetain / (24 * time.Hour))
	if defaultDays <= 0 {
		defaultDays = 90
	}

	rows, err := pool.Query(ctx, `
		SELECT DISTINCT p.tenant_id, trs.retention_days, COALESCE(trs.legal_hold, false)
		FROM positions p
		LEFT JOIN tenant_retention_settings trs ON trs.tenant_id = p.tenant_id`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	type tenantJob struct {
		tenantID  string
		retain    time.Duration
		legalHold bool
	}
	var jobs []tenantJob
	for rows.Next() {
		var tenantID string
		var retentionDays *int
		var legalHold bool
		if err := rows.Scan(&tenantID, &retentionDays, &legalHold); err != nil {
			return 0, err
		}
		if legalHold {
			continue
		}
		days := defaultDays
		if retentionDays != nil {
			days = *retentionDays
		}
		jobs = append(jobs, tenantJob{
			tenantID: tenantID,
			retain:   time.Duration(days) * 24 * time.Hour,
		})
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}

	const positionSQL = `
		DELETE FROM positions
		WHERE ctid IN (
			SELECT ctid FROM positions
			WHERE tenant_id = $1 AND received_at < $2
			LIMIT $3
		)`

	var total int64
	for _, job := range jobs {
		cutoff := time.Now().UTC().Add(-job.retain)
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

// durationEnv parses OSTOUL_RETAIN_* as a Go duration (e.g. 12h, 72h) or as
// an integer number of days. Empty / invalid values fall back to defaultVal.
func durationEnv(key string, defaultVal time.Duration) time.Duration {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return defaultVal
	}
	if d, err := time.ParseDuration(v); err == nil {
		return d
	}
	if n, err := strconv.Atoi(v); err == nil && n > 0 {
		return time.Duration(n) * 24 * time.Hour
	}
	return defaultVal
}
