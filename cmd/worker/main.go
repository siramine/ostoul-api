package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	alertspg "github.com/ostoul/ostoul-api/internal/alerts/postgres"
	alertworker "github.com/ostoul/ostoul-api/internal/alerts/worker"
	analyticsworker "github.com/ostoul/ostoul-api/internal/analytics/worker"
	catalogpg "github.com/ostoul/ostoul-api/internal/catalog/postgres"
	devicesworker "github.com/ostoul/ostoul-api/internal/devices/worker"
	dispatchpg "github.com/ostoul/ostoul-api/internal/dispatch/postgres"
	dispatchworker "github.com/ostoul/ostoul-api/internal/dispatch/worker"
	"github.com/ostoul/ostoul-api/internal/eventbus"
	kafkabus "github.com/ostoul/ostoul-api/internal/eventbus/kafka"
	geopg "github.com/ostoul/ostoul-api/internal/geofences/postgres"
	geoworker "github.com/ostoul/ostoul-api/internal/geofences/worker"
	"github.com/ostoul/ostoul-api/internal/notifications"
	notifypg "github.com/ostoul/ostoul-api/internal/notifications/postgres"
	notifyworker "github.com/ostoul/ostoul-api/internal/notifications/worker"
	"github.com/ostoul/ostoul-api/internal/outbox"
	"github.com/ostoul/ostoul-api/internal/platform/config"
	"github.com/ostoul/ostoul-api/internal/platform/db"
	"github.com/ostoul/ostoul-api/internal/platform/logx"
	"github.com/ostoul/ostoul-api/internal/platform/observ"
	tripspg "github.com/ostoul/ostoul-api/internal/trips/postgres"
	tripworker "github.com/ostoul/ostoul-api/internal/trips/worker"
	vehiclespg "github.com/ostoul/ostoul-api/internal/vehicles/postgres"
	vehiclestateworker "github.com/ostoul/ostoul-api/internal/vehicles/worker"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("config", "err", err)
		os.Exit(1)
	}
	log := logx.New(cfg.LogLevel)
	slog.SetDefault(log)

	metrics := observ.NewRegistry("ostoul-worker")

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	if cfg.MetricsAddr != "" {
		go func() {
			if err := observ.ServeMetrics(ctx, cfg.MetricsAddr, metrics); err != nil {
				log.Error("metrics server", "err", err)
			}
		}()
	}

	// Cap worker DB pressure; API keeps the shared default of 10.
	if _, ok := os.LookupEnv("OSTOUL_DB_MAX_CONNS"); !ok {
		_ = os.Setenv("OSTOUL_DB_MAX_CONNS", "6")
	}

	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Error("db", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	log.Info("ostoul-worker db pool", "maxConns", pool.Config().MaxConns)

	dlq := &outbox.DLQStore{Pool: pool}
	var publishBus eventbus.Bus = &outbox.BusPublisher{Pool: pool}

	tripsW := &tripworker.TripWorker{Pool: pool, Repo: &tripspg.TripRepo{Pool: pool}, Bus: publishBus}
	geoW := &geoworker.GeofenceWorker{Pool: pool, Repo: &geopg.GeofenceRepo{Pool: pool}, Bus: publishBus}
	alertW := &alertworker.AlertWorker{Pool: pool, Alerts: &alertspg.AlertRepo{Pool: pool}, Bus: publishBus, DefaultLimit: cfg.OverspeedKmh}
	presenceW := &devicesworker.PresenceWorker{Pool: pool}
	notifyRepo := &notifypg.NotificationRepo{Pool: pool}
	notifySvc := &notifypg.Service{Store: notifyRepo, Sender: notifications.NewSenderFromConfig(cfg)}
	notifyW := &notifyworker.NotificationWorker{Pool: pool, Notif: notifySvc}
	analyticsW := &analyticsworker.AnalyticsWorker{Pool: pool}
	vehicleStateW := &vehiclestateworker.Worker{
		Pool:  pool,
		State: &vehiclespg.StateStore{Pool: pool},
		Bus:   publishBus,
	}
	dispatchSvc := &dispatchpg.Service{Repo: &dispatchpg.JobRepo{Pool: pool}, Bus: publishBus}
	etaW := &dispatchworker.ETAWorker{Pool: pool, Svc: dispatchSvc}
	catalogSvc := &catalogpg.CatalogService{Repo: &catalogpg.CatalogRepo{Pool: pool}}
	odoW := &dispatchworker.OdoWOWorker{Pool: pool, Catalog: catalogSvc}

	handlers := []struct {
		name   string
		accept map[eventbus.Type]struct{}
		fn     func(context.Context, eventbus.Envelope) error
	}{
		{
			name: tripworker.ConsumerTrips,
			accept: map[eventbus.Type]struct{}{
				eventbus.TypePositionReceived: {},
			},
			fn: tripsW.Handle,
		},
		{
			name: geoworker.ConsumerGeofences,
			accept: map[eventbus.Type]struct{}{
				eventbus.TypePositionReceived: {},
			},
			fn: geoW.Handle,
		},
		{
			name: alertworker.ConsumerAlerts,
			accept: map[eventbus.Type]struct{}{
				eventbus.TypePositionReceived: {},
				eventbus.TypeGeofenceEntered:  {},
				eventbus.TypeGeofenceExited:   {},
				eventbus.TypeDeviceOffline:    {},
			},
			fn: alertW.Handle,
		},
		{
			name: devicesworker.ConsumerDevices,
			accept: map[eventbus.Type]struct{}{
				eventbus.TypeDeviceOnline:  {},
				eventbus.TypeDeviceOffline: {},
			},
			fn: presenceW.Handle,
		},
		{
			name: notifyworker.ConsumerNotifications,
			accept: map[eventbus.Type]struct{}{
				eventbus.TypeOverspeed:           {},
				eventbus.TypeAlertCreated:        {},
				eventbus.TypeGeofenceEntered:     {},
				eventbus.TypeGeofenceExited:      {},
				eventbus.TypeTripStarted:         {},
				eventbus.TypeJobCreated:          {},
				eventbus.TypeJobAssigned:         {},
				eventbus.TypeJobLate:             {},
				eventbus.TypeJobStatusChanged:    {},
				eventbus.TypeStopArrived:         {},
				eventbus.TypeStopArriveSuggested: {},
				eventbus.TypeStopCompleted:       {},
				eventbus.TypePODSubmitted:        {},
				eventbus.TypeDVIRSubmitted:       {},
				eventbus.TypeDVIRFailed:          {},
			},
			fn: notifyW.Handle,
		},
		{
			name: analyticsworker.ConsumerAnalytics,
			accept: map[eventbus.Type]struct{}{
				eventbus.TypeTripEnded:        {},
				eventbus.TypePositionReceived: {},
			},
			fn: analyticsW.Handle,
		},
		{
			name: vehiclestateworker.ConsumerVehicleState,
			accept: map[eventbus.Type]struct{}{
				eventbus.TypePositionReceived: {},
				eventbus.TypeDeviceOnline:     {},
				eventbus.TypeDeviceOffline:    {},
			},
			fn: vehicleStateW.Handle,
		},
		{
			name: dispatchworker.ConsumerETA,
			accept: map[eventbus.Type]struct{}{
				eventbus.TypePositionReceived: {},
			},
			fn: etaW.Handle,
		},
		{
			name: dispatchworker.ConsumerOdoWO,
			accept: map[eventbus.Type]struct{}{
				eventbus.TypePositionReceived: {},
			},
			fn: odoW.Handle,
		},
	}

	if cfg.EventBus.Driver != "kafka" {
		log.Info("ostoul-worker requires OSTOUL_EVENTBUS_DRIVER=kafka")
		os.Exit(0)
	}

	policy := eventbus.DefaultRetry()
	log.Info("ostoul-worker starting",
		"brokers", cfg.EventBus.Brokers,
		"topic", cfg.EventBus.Topic,
		"dlqTopic", cfg.EventBus.DLQTopic,
		"retry", policy.String(),
	)

	for _, h := range handlers {
		h := h
		cons := kafkabus.NewConsumer(cfg.EventBus.Brokers, cfg.EventBus.Topic, "ostoul-"+h.name)
		go func() {
			defer cons.Close()
			kafkabus.RunHandlerLoop(ctx, cons, kafkabus.HandlerLoopOptions{
				Name:     h.name,
				Accept:   h.accept,
				Handle:   h.fn,
				Policy:   policy,
				DLQ:      dlq,
				DLQTopic: cfg.EventBus.DLQTopic,
				Brokers:  cfg.EventBus.Brokers,
				Metrics:  metrics,
				Log:      log,
			})
		}()
	}

	go vehicleStateW.RunStaleLoop(ctx, 30*time.Second)

	<-ctx.Done()
	log.Info("worker shutdown")
}
