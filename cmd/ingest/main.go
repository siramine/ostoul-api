package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ostoul/ostoul-api/internal/eventbus"
	kafkabus "github.com/ostoul/ostoul-api/internal/eventbus/kafka"
	"github.com/ostoul/ostoul-api/internal/outbox"
	"github.com/ostoul/ostoul-api/internal/platform/config"
	"github.com/ostoul/ostoul-api/internal/platform/db"
	"github.com/ostoul/ostoul-api/internal/platform/logx"
	"github.com/ostoul/ostoul-api/internal/platform/observ"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("config", "err", err)
		os.Exit(1)
	}
	log := logx.New(cfg.LogLevel)
	slog.SetDefault(log)

	metrics := observ.NewRegistry("ostoul-ingest")

	if cfg.EventBus.Driver != "kafka" {
		log.Info("ostoul-ingest idle (set OSTOUL_EVENTBUS_DRIVER=kafka)")
		select {}
	}

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	if cfg.MetricsAddr != "" {
		go func() {
			if err := observ.ServeMetrics(ctx, cfg.MetricsAddr, metrics); err != nil {
				log.Error("metrics server", "err", err)
			}
		}()
	}

	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Error("db", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	store := &outbox.Store{Pool: pool}
	writer := kafkabus.NewWriter(cfg.EventBus.Brokers, cfg.EventBus.Topic)
	defer writer.Close()

	log.Info("ostoul-ingest relay starting", "brokers", cfg.EventBus.Brokers, "topic", cfg.EventBus.Topic)
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			log.Info("ingest shutdown")
			return
		case <-ticker.C:
			if n, err := store.PendingCount(ctx); err == nil {
				metrics.Set("ostoul_ingest_outbox_pending", float64(n), nil)
				if n > 500 {
					log.Warn("outbox backlog", "pending", n)
				}
			}
			rows, err := store.ClaimBatch(ctx, 200)
			if err != nil {
				metrics.Inc("ostoul_ingest_claim_errors_total", nil)
				log.Error("claim outbox", "err", err)
				continue
			}
			for _, row := range rows {
				start := time.Now()
				var evt eventbus.Envelope
				_ = json.Unmarshal(row.Payload, &evt)
				key := eventbus.PartitionKey(evt)
				if key == "unknown" || key == "" {
					if row.TenantID != "" {
						key = row.TenantID
					} else {
						key = row.ID
					}
				}
				pubCtx := observ.WithTraceID(ctx, evt.TraceID)
				if err := kafkabus.PublishRaw(pubCtx, writer, key, row.Payload); err != nil {
					metrics.Inc("ostoul_ingest_publish_errors_total", nil)
					log.Error("publish", "id", row.ID, "err", err, "traceId", evt.TraceID)
					_ = store.ReleaseClaim(ctx, row.ID)
					continue
				}
				if err := store.MarkPublished(ctx, row.ID); err != nil {
					log.Error("mark published", "id", row.ID, "err", err)
					// Leave claimed; lease expiry allows retry. Avoid ReleaseClaim after
					// a successful publish to reduce duplicate Kafka risk.
					continue
				}
				metrics.Inc("ostoul_ingest_published_total", nil)
				metrics.Observe("ostoul_ingest_publish_duration", time.Since(start).Seconds(), nil)
			}
		}
	}
}
