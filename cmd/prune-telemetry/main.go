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

	jobs := []struct {
		name   string
		retain time.Duration
		sql    string
	}{
		{
			name:   "positions",
			retain: durationEnvDays("OSTOUL_RETAIN_POSITIONS", 90),
			sql: `
				DELETE FROM positions
				WHERE ctid IN (
					SELECT ctid FROM positions
					WHERE received_at < $1
					LIMIT $2
				)`,
		},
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
	}

	for _, j := range jobs {
		cutoff := time.Now().UTC().Add(-j.retain)
		var total int64
		for {
			tag, err := pool.Exec(ctx, j.sql, cutoff, batchSize)
			if err != nil {
				log.Error("prune", "table", j.name, "err", err)
				os.Exit(1)
			}
			n := tag.RowsAffected()
			total += n
			if n < int64(batchSize) {
				break
			}
		}
		fmt.Printf("%-24s deleted=%d retain=%s\n", j.name, total, j.retain)
	}
	log.Info("prune-telemetry complete")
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
