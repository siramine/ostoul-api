package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	alertspg "github.com/ostoul/ostoul-api/internal/alerts/postgres"
	alertworker "github.com/ostoul/ostoul-api/internal/alerts/worker"
	analyticsworker "github.com/ostoul/ostoul-api/internal/analytics/worker"
	devicesworker "github.com/ostoul/ostoul-api/internal/devices/worker"
	"github.com/ostoul/ostoul-api/internal/eventbus"
	kafkabus "github.com/ostoul/ostoul-api/internal/eventbus/kafka"
	geopg "github.com/ostoul/ostoul-api/internal/geofences/postgres"
	geoworker "github.com/ostoul/ostoul-api/internal/geofences/worker"
	notifypg "github.com/ostoul/ostoul-api/internal/notifications/postgres"
	notifyworker "github.com/ostoul/ostoul-api/internal/notifications/worker"
	"github.com/ostoul/ostoul-api/internal/outbox"
	"github.com/ostoul/ostoul-api/internal/platform/config"
	"github.com/ostoul/ostoul-api/internal/platform/db"
	"github.com/ostoul/ostoul-api/internal/platform/logx"
	"github.com/ostoul/ostoul-api/internal/platform/observ"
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
	presenceW := &devicesworker.PresenceWorker{Pool: pool}
	notifyRepo := &notifypg.NotificationRepo{Pool: pool}
	notifySvc := &notifypg.Service{Store: notifyRepo}
	notifyW := &notifyworker.NotificationWorker{Pool: pool, Notif: notifySvc}
	analyticsW := &analyticsworker.AnalyticsWorker{Pool: pool}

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
				eventbus.TypeOverspeed:       {},
				eventbus.TypeAlertCreated:    {},
				eventbus.TypeGeofenceEntered: {},
				eventbus.TypeGeofenceExited:  {},
				eventbus.TypeTripStarted:     {},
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
				if evt.Type != "" {
					if _, ok := h.accept[evt.Type]; !ok {
						_ = cons.Commit(ctx, msg)
						continue
					}
				}
				if err := h.fn(ctx, evt); err != nil {
					log.Error("handle", "consumer", h.name, "err", err, "traceId", evt.TraceID)
					_ = dlq.PutWithConsumer(ctx, evt, err, 1, h.name)
					metrics.Inc("ostoul_worker_handle_errors_total", map[string]string{"consumer": h.name})
				} else {
					metrics.Inc("ostoul_worker_handle_success_total", map[string]string{"consumer": h.name})
				}
				_ = cons.Commit(ctx, msg)
			}
		}()
	}

	<-ctx.Done()
	log.Info("worker shutdown")
}
