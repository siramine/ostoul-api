package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/ostoul/ostoul-api/internal/eventbus"
	kafkabus "github.com/ostoul/ostoul-api/internal/eventbus/kafka"
	"github.com/ostoul/ostoul-api/internal/outbox"
	"github.com/ostoul/ostoul-api/internal/platform/config"
	"github.com/ostoul/ostoul-api/internal/platform/db"
	"github.com/ostoul/ostoul-api/internal/platform/logx"
	"github.com/ostoul/ostoul-api/internal/platform/observ"
	kafkago "github.com/segmentio/kafka-go"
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

	batchSize := envInt("OSTOUL_INGEST_BATCH", 500)
	idleWait := envDuration("OSTOUL_INGEST_IDLE", 100*time.Millisecond)
	metricsEvery := envDuration("OSTOUL_INGEST_METRICS_EVERY", 5*time.Second)

	log.Info("ostoul-ingest relay starting",
		"brokers", cfg.EventBus.Brokers,
		"topic", cfg.EventBus.Topic,
		"batch", batchSize,
		"idle", idleWait.String(),
	)

	var lastMetrics time.Time
	for {
		if ctx.Err() != nil {
			log.Info("ingest shutdown")
			return
		}
		if time.Since(lastMetrics) >= metricsEvery {
			if n, err := store.PendingCount(ctx); err == nil {
				metrics.Set("ostoul_ingest_outbox_pending", float64(n), nil)
				if n > 1000 {
					log.Warn("outbox backlog", "pending", n)
					metrics.Set("ostoul_ingest_outbox_backlog_alarm", 1, nil)
				} else {
					metrics.Set("ostoul_ingest_outbox_backlog_alarm", 0, nil)
				}
			}
			lastMetrics = time.Now()
		}

		published, err := relayBatch(ctx, log, metrics, store, writer, batchSize)
		if err != nil {
			metrics.Inc("ostoul_ingest_claim_errors_total", nil)
			log.Error("relay batch", "err", err)
			select {
			case <-ctx.Done():
				log.Info("ingest shutdown")
				return
			case <-time.After(idleWait):
			}
			continue
		}
		if published == 0 {
			select {
			case <-ctx.Done():
				log.Info("ingest shutdown")
				return
			case <-time.After(idleWait):
			}
			continue
		}
		// Drain while busy — claim again immediately.
	}
}

func relayBatch(
	ctx context.Context,
	log *slog.Logger,
	metrics *observ.Registry,
	store *outbox.Store,
	writer *kafkago.Writer,
	batchSize int,
) (int, error) {
	start := time.Now()
	rows, err := store.ClaimBatch(ctx, batchSize)
	if err != nil {
		return 0, err
	}
	if len(rows) == 0 {
		return 0, nil
	}

	msgs := make([]kafkago.Message, 0, len(rows))
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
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
		msgs = append(msgs, kafkabus.RawMessage(key, row.Payload))
		ids = append(ids, row.ID)
	}

	if err := kafkabus.PublishRawBatch(ctx, writer, msgs); err != nil {
		metrics.Inc("ostoul_ingest_publish_errors_total", nil)
		log.Error("publish batch", "n", len(msgs), "err", err)
		_ = store.ReleaseClaimBatch(ctx, ids)
		return 0, err
	}
	if err := store.MarkPublishedBatch(ctx, ids); err != nil {
		log.Error("mark published batch", "n", len(ids), "err", err)
		// Leave claimed; lease expiry allows retry without double-release after
		// a successful Kafka publish.
		return 0, err
	}

	for range ids {
		metrics.Inc("ostoul_ingest_published_total", nil)
	}
	metrics.Observe("ostoul_ingest_publish_duration", time.Since(start).Seconds(), nil)
	metrics.Observe("ostoul_ingest_batch_size", float64(len(ids)), nil)
	return len(ids), nil
}

func envInt(k string, def int) int {
	v := os.Getenv(k)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		return def
	}
	return n
}

func envDuration(k string, def time.Duration) time.Duration {
	v := os.Getenv(k)
	if v == "" {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil || d <= 0 {
		return def
	}
	return d
}
