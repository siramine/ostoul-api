package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	alertspg "github.com/ostoul/ostoul-api/internal/alerts/postgres"
	alertworker "github.com/ostoul/ostoul-api/internal/alerts/worker"
	"github.com/ostoul/ostoul-api/internal/eventbus"
	kafkabus "github.com/ostoul/ostoul-api/internal/eventbus/kafka"
	geopg "github.com/ostoul/ostoul-api/internal/geofences/postgres"
	geoworker "github.com/ostoul/ostoul-api/internal/geofences/worker"
	"github.com/ostoul/ostoul-api/internal/outbox"
	"github.com/ostoul/ostoul-api/internal/platform/config"
	"github.com/ostoul/ostoul-api/internal/platform/db"
	"github.com/ostoul/ostoul-api/internal/platform/logx"
	tripspg "github.com/ostoul/ostoul-api/internal/trips/postgres"
	tripworker "github.com/ostoul/ostoul-api/internal/trips/worker"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("config", "err", err)
		os.Exit(1)
	}
	log := logx.New(cfg.LogLevel)
	slog.SetDefault(log)

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Error("db", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	dlq := &outbox.DLQStore{Pool: pool}
	var publishBus eventbus.Bus = &outbox.BusPublisher{Pool: pool}

	tripsW := &tripworker.TripWorker{Pool: pool, Repo: &tripspg.TripRepo{Pool: pool}, Bus: publishBus}
	geoW := &geoworker.GeofenceWorker{Pool: pool, Repo: &geopg.GeofenceRepo{Pool: pool}, Bus: publishBus}
	alertW := &alertworker.AlertWorker{Pool: pool, Alerts: &alertspg.AlertRepo{Pool: pool}, Bus: publishBus, DefaultLimit: cfg.OverspeedKmh}

	handlers := []struct {
		name string
		fn   func(context.Context, eventbus.Envelope) error
	}{
		{tripworker.ConsumerTrips, tripsW.Handle},
		{geoworker.ConsumerGeofences, geoW.Handle},
		{alertworker.ConsumerAlerts, alertW.Handle},
	}

	if cfg.EventBus.Driver != "kafka" {
		log.Info("ostoul-worker requires OSTOUL_EVENTBUS_DRIVER=kafka")
		os.Exit(0)
	}

	log.Info("ostoul-worker starting", "brokers", cfg.EventBus.Brokers)
	for _, h := range handlers {
		h := h
		cons := kafkabus.NewConsumer(cfg.EventBus.Brokers, cfg.EventBus.Topic, "ostoul-"+h.name)
		go func() {
			defer cons.Close()
			for {
				evt, msg, err := cons.Fetch(ctx)
				if err != nil {
					if ctx.Err() != nil {
						return
					}
					log.Error("fetch", "consumer", h.name, "err", err)
					continue
				}
				if evt.Type != "" && evt.Type != eventbus.TypePositionReceived {
					_ = cons.Commit(ctx, msg)
					continue
				}
				if err := h.fn(ctx, evt); err != nil {
					log.Error("handle", "consumer", h.name, "err", err)
					_ = dlq.Put(ctx, evt, err, 1)
				}
				_ = cons.Commit(ctx, msg)
			}
		}()
	}

	<-ctx.Done()
	log.Info("worker shutdown")
}
