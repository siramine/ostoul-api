package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	kafkabus "github.com/ostoul/ostoul-api/internal/eventbus/kafka"
	"github.com/ostoul/ostoul-api/internal/outbox"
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

	if cfg.EventBus.Driver != "kafka" {
		log.Info("ostoul-ingest idle (set OSTOUL_EVENTBUS_DRIVER=kafka)")
		select {}
	}

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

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
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			log.Info("ingest shutdown")
			return
		case <-ticker.C:
			rows, err := store.ClaimBatch(ctx, 50)
			if err != nil {
				log.Error("claim outbox", "err", err)
				continue
			}
			for _, row := range rows {
				key := row.ID
				var meta struct {
					TenantID string `json:"tenantId"`
				}
				_ = json.Unmarshal(row.Payload, &meta)
				if meta.TenantID != "" {
					key = meta.TenantID
				}
				if err := kafkabus.PublishRaw(ctx, writer, key, row.Payload); err != nil {
					log.Error("publish", "id", row.ID, "err", err)
					continue
				}
				if err := store.MarkPublished(ctx, row.ID); err != nil {
					log.Error("mark published", "id", row.ID, "err", err)
				}
			}
		}
	}
}
