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
	coldchainpg "github.com/ostoul/ostoul-api/internal/coldchain/postgres"
	coldchainworker "github.com/ostoul/ostoul-api/internal/coldchain/worker"
	constructionpg "github.com/ostoul/ostoul-api/internal/construction/postgres"
	cxworker "github.com/ostoul/ostoul-api/internal/construction/worker"
	"github.com/ostoul/ostoul-api/internal/devices"
	devicespg "github.com/ostoul/ostoul-api/internal/devices/postgres"
	devicesworker "github.com/ostoul/ostoul-api/internal/devices/worker"
	dispatchpg "github.com/ostoul/ostoul-api/internal/dispatch/postgres"
	dispatchworker "github.com/ostoul/ostoul-api/internal/dispatch/worker"
	driversafetypg "github.com/ostoul/ostoul-api/internal/driversafety/postgres"
	driversafetyworker "github.com/ostoul/ostoul-api/internal/driversafety/worker"
	"github.com/ostoul/ostoul-api/internal/eventbus"
	kafkabus "github.com/ostoul/ostoul-api/internal/eventbus/kafka"
	fieldservicepg "github.com/ostoul/ostoul-api/internal/fieldservice/postgres"
	fsworker "github.com/ostoul/ostoul-api/internal/fieldservice/worker"
	"github.com/ostoul/ostoul-api/internal/geofences"
	geopg "github.com/ostoul/ostoul-api/internal/geofences/postgres"
	geoworker "github.com/ostoul/ostoul-api/internal/geofences/worker"
	immobilizepg "github.com/ostoul/ostoul-api/internal/immobilize/postgres"
	immobilizeworker "github.com/ostoul/ostoul-api/internal/immobilize/worker"
	maintenancepg "github.com/ostoul/ostoul-api/internal/maintenance/postgres"
	maintworker "github.com/ostoul/ostoul-api/internal/maintenance/worker"
	"github.com/ostoul/ostoul-api/internal/mobilepush"
	"github.com/ostoul/ostoul-api/internal/notifications"
	notifypg "github.com/ostoul/ostoul-api/internal/notifications/postgres"
	notifyworker "github.com/ostoul/ostoul-api/internal/notifications/worker"
	"github.com/ostoul/ostoul-api/internal/outbox"
	"github.com/ostoul/ostoul-api/internal/platform/config"
	"github.com/ostoul/ostoul-api/internal/platform/db"
	"github.com/ostoul/ostoul-api/internal/platform/logx"
	"github.com/ostoul/ostoul-api/internal/platform/observ"
	"github.com/ostoul/ostoul-api/internal/platform/ttlcache"
	"github.com/ostoul/ostoul-api/internal/platform/verticalfilter"
	rentalpg "github.com/ostoul/ostoul-api/internal/rental/postgres"
	rentalworker "github.com/ostoul/ostoul-api/internal/rental/worker"
	"github.com/ostoul/ostoul-api/internal/routing"
	schoolpg "github.com/ostoul/ostoul-api/internal/school/postgres"
	schoolworker "github.com/ostoul/ostoul-api/internal/school/worker"
	"github.com/ostoul/ostoul-api/internal/traccar"
	tripspg "github.com/ostoul/ostoul-api/internal/trips/postgres"
	tripworker "github.com/ostoul/ostoul-api/internal/trips/worker"
	vehiclespg "github.com/ostoul/ostoul-api/internal/vehicles/postgres"
	vehiclestateworker "github.com/ostoul/ostoul-api/internal/vehicles/worker"
	wastepg "github.com/ostoul/ostoul-api/internal/waste/postgres"
	wasteworker "github.com/ostoul/ostoul-api/internal/waste/worker"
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

	shutdownTracing := observ.InitTracing(ctx, "ostoul-worker", cfg.OTelEndpoint, cfg.Env)
	defer func() {
		flushCtx, flushCancel := context.WithTimeout(context.Background(), cfg.ShutdownGrace)
		defer flushCancel()
		_ = shutdownTracing(flushCtx)
	}()

	if cfg.MetricsAddr != "" {
		go func() {
			if err := observ.ServeMetrics(ctx, cfg.MetricsAddr, metrics); err != nil {
				log.Error("metrics server", "err", err)
			}
		}()
	}

	// Prefer higher pool under load; compose may still override.
	if _, ok := os.LookupEnv("OSTOUL_DB_MAX_CONNS"); !ok {
		_ = os.Setenv("OSTOUL_DB_MAX_CONNS", "12")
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
	geoW := &geoworker.GeofenceWorker{
		Pool: pool, Repo: &geopg.GeofenceRepo{Pool: pool}, Bus: publishBus,
		FenceCache:           ttlcache.New[[]geofences.Geofence](2 * time.Minute),
		TransitionUpsertOnly: cfg.GeofenceTransitionUpsert,
	}
	alertW := &alertworker.AlertWorker{Pool: pool, Alerts: &alertspg.AlertRepo{Pool: pool}, Bus: publishBus, DefaultLimit: cfg.OverspeedKmh}
	alertW.EnableRulesCache(2 * time.Second)
	presenceW := &devicesworker.PresenceWorker{Pool: pool}
	notifyRepo := &notifypg.NotificationRepo{Pool: pool}
	notifySender := notifications.NewSenderFromConfig(cfg)
	notifications.AttachWebPushGoneHandler(notifySender, notifyRepo.DeleteWebPushByEndpoint)
	notifySvc := &notifypg.Service{Store: notifyRepo, Sender: notifySender}
	notifyW := &notifyworker.NotificationWorker{Pool: pool, Notif: notifySvc}
	analyticsW := &analyticsworker.AnalyticsWorker{Pool: pool}
	vehicleStateW := &vehiclestateworker.Worker{
		Pool:              pool,
		State:             &vehiclespg.StateStore{Pool: pool},
		Bus:               publishBus,
		SkipPositionApply: true, // ingest dual-writes vehicle_current_state
	}
	dispatchSvc := &dispatchpg.Service{Repo: &dispatchpg.JobRepo{Pool: pool}, Bus: publishBus}
	router := routing.New(routing.Config{
		BaseURL: cfg.OSRM.URL,
		Timeout: cfg.OSRM.Timeout,
		Profile: cfg.OSRM.Profile,
	})
	if routing.Enabled(router) {
		log.Info("osrm routing enabled", "url", cfg.OSRM.URL, "profile", cfg.OSRM.Profile, "timeout", cfg.OSRM.Timeout.String())
	} else {
		log.Info("osrm routing disabled (set OSTOUL_OSRM_URL)")
	}
	tripsW.Routing = router
	etaW := &dispatchworker.ETAWorker{Pool: pool, Svc: dispatchSvc, Routing: router, Metrics: metrics, Log: log}
	detourW := &dispatchworker.DetourWorker{
		Pool: pool, Store: dispatchSvc, Alerts: &alertspg.AlertRepo{Pool: pool}, Bus: publishBus, Log: log,
	}
	rentalSvc := &rentalpg.Service{Pool: pool, Bus: publishBus, Alerts: &alertspg.AlertRepo{Pool: pool}}
	var vertFilter *verticalfilter.Gate
	if cfg.VerticalFanoutFilter {
		vertFilter = verticalfilter.New(pool, cfg.VerticalFanoutFilterTTL)
		log.Info("vertical fan-out filter enabled", "ttl", cfg.VerticalFanoutFilterTTL.String())
	}
	rentalLimitsW := &rentalworker.LimitsWorker{
		Pool: pool, Rental: rentalSvc, Alerts: &alertspg.AlertRepo{Pool: pool},
		Geo: &geopg.GeofenceRepo{Pool: pool}, Bus: publishBus, Log: log, Filter: vertFilter,
	}
	coldchainSvc := &coldchainpg.Service{Pool: pool}
	coldchainW := &coldchainworker.Worker{
		Pool: pool, CC: coldchainSvc, Alerts: &alertspg.AlertRepo{Pool: pool}, Bus: publishBus, Log: log,
		Filter: vertFilter,
	}
	constructionSvc := &constructionpg.Service{Pool: pool, Bus: publishBus}
	constructionHoursW := &cxworker.Worker{Pool: pool, Svc: constructionSvc, Log: log, Filter: vertFilter}
	constructionSiteW := &cxworker.SiteWorker{
		Pool: pool, Svc: constructionSvc, Alerts: &alertspg.AlertRepo{Pool: pool}, Bus: publishBus, Log: log,
		Filter: vertFilter,
	}
	maintenanceSvc := &maintenancepg.Service{Pool: pool, Log: log}
	constructionMaintW := &maintworker.Worker{
		Pool: pool, Svc: maintenanceSvc, Alerts: &alertspg.AlertRepo{Pool: pool}, Bus: publishBus, Log: log,
	}
	rentalOverdueW := &rentalworker.OverdueWorker{
		Pool: pool, Rental: rentalSvc, Alerts: &alertspg.AlertRepo{Pool: pool}, Bus: publishBus, Log: log,
	}
	fieldServiceSvc := &fieldservicepg.Service{Pool: pool, Bus: publishBus}
	fieldServiceSLAW := &fsworker.SLAWorker{
		Pool: pool, FS: fieldServiceSvc, Alerts: &alertspg.AlertRepo{Pool: pool}, Bus: publishBus, Log: log,
	}
	wasteSvc := &wastepg.Service{Pool: pool, Bus: publishBus, Alerts: &alertspg.AlertRepo{Pool: pool}}
	wasteProgressW := &wasteworker.ProgressWorker{
		Pool: pool, Svc: wasteSvc, Geofences: &geopg.GeofenceService{Repo: &geopg.GeofenceRepo{Pool: pool}}, Log: log,
		Filter: vertFilter,
	}
	driverSafetySvc := &driversafetypg.Service{Pool: pool, Bus: publishBus}
	driverSafetyW := &driversafetyworker.ScoringWorker{Pool: pool, Svc: driverSafetySvc, Log: log}
	immobilizeSvc := &immobilizepg.Service{Pool: pool, Bus: publishBus}
	var immobilizeCmds devices.CommandPort
	if cfg.Traccar.APIToken != "" {
		var mapper devices.Mapper = &devicespg.Mapper{Pool: pool}
		if cfg.Traccar.MappingCacheTTL >= 0 {
			ttl := cfg.Traccar.MappingCacheTTL
			if ttl == 0 {
				ttl = 5 * time.Minute
			}
			mapper = devices.NewCachedMapper(mapper, ttl)
		}
		httpClient := traccar.NewHTTPCommandClient(cfg.Traccar.BaseURL, cfg.Traccar.APIToken)
		immobilizeCmds = &traccar.DeviceCommands{Mapper: mapper, Client: httpClient, Devices: httpClient}
		log.Info("immobilize worker Traccar commands enabled")
	} else {
		log.Warn("immobilize worker Traccar API token not set; commands will fail until configured")
	}
	alertRepo := &alertspg.AlertRepo{Pool: pool}
	immobilizeW := &immobilizeworker.Worker{
		Pool: pool, Svc: immobilizeSvc, Commands: immobilizeCmds,
		Alerts: alertRepo, Bus: publishBus, Log: log,
	}
	schoolSvc := &schoolpg.Service{Pool: pool, Bus: publishBus, Alerts: alertRepo}
	schoolPush := &schoolworker.SchoolPushHook{
		Tokens: schoolSvc, Sender: mobilepush.NewSenderFromConfig(cfg, log), Log: log,
	}
	schoolBoardingW := &schoolworker.BoardingWorker{
		Pool: pool, Store: schoolSvc, Alerts: alertRepo, Bus: publishBus, Push: schoolPush, Log: log,
	}
	schoolDeviationW := &schoolworker.DeviationWorker{
		Pool: pool, Store: schoolSvc, Alerts: alertRepo, Bus: publishBus, Push: schoolPush, Log: log,
		Filter: vertFilter,
	}
	schoolArrivalW := &schoolworker.ArrivalWorker{
		Pool: pool, Store: schoolSvc, Bus: publishBus, Push: schoolPush, Log: log, Routing: router,
		Filter: vertFilter,
	}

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
				eventbus.TypePositionReceived:  {},
				eventbus.TypeGeofenceEntered:   {},
				eventbus.TypeGeofenceExited:    {},
				eventbus.TypeDeviceOffline:     {},
				eventbus.TypeAlertRulesChanged: {},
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
				eventbus.TypeOverspeed:             {},
				eventbus.TypeAlertCreated:          {},
				eventbus.TypeGeofenceEntered:       {},
				eventbus.TypeGeofenceExited:        {},
				eventbus.TypeTripStarted:           {},
				eventbus.TypeJobCreated:            {},
				eventbus.TypeJobAssigned:           {},
				eventbus.TypeJobLate:               {},
				eventbus.TypeJobStatusChanged:      {},
				eventbus.TypeStopArrived:           {},
				eventbus.TypeStopArriveSuggested:   {},
				eventbus.TypeStopCompleted:         {},
				eventbus.TypePODSubmitted:          {},
				eventbus.TypeDVIRSubmitted:         {},
				eventbus.TypeDVIRFailed:            {},
				eventbus.TypeRouteDeviated:         {},
				eventbus.TypeSchoolMissedPickup:    {},
				eventbus.TypeSchoolArrivalImminent: {},
				eventbus.TypeSchoolRouteDeviated:   {},
				eventbus.TypeSchoolSOS:             {},
				eventbus.TypeSchoolStudentBoarded:  {},
				eventbus.TypeSchoolStudentAlighted: {},
			},
			fn: notifyW.Handle,
		},
		{
			name: analyticsworker.ConsumerAnalytics,
			accept: map[eventbus.Type]struct{}{
				eventbus.TypeTripEnded: {},
			},
			fn: analyticsW.Handle,
		},
		{
			name: vehiclestateworker.ConsumerVehicleState,
			accept: map[eventbus.Type]struct{}{
				// position.received skipped — dual-write at ingest; presence still applied
				eventbus.TypeDeviceOnline:  {},
				eventbus.TypeDeviceOffline: {},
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
			name: dispatchworker.ConsumerDetour,
			accept: map[eventbus.Type]struct{}{
				eventbus.TypePositionReceived: {},
			},
			fn: detourW.Handle,
		},
		{
			name: rentalworker.ConsumerRentalLimits,
			accept: map[eventbus.Type]struct{}{
				eventbus.TypeTripEnded:        {},
				eventbus.TypeGeofenceExited:   {},
				eventbus.TypePositionReceived: {},
			},
			fn: rentalLimitsW.Handle,
		},
		{
			name: fsworker.ConsumerFieldServiceSLA,
			accept: map[eventbus.Type]struct{}{
				eventbus.TypeJobStatusChanged: {},
			},
			fn: fieldServiceSLAW.Handle,
		},
		{
			name: wasteworker.ConsumerWasteProgress,
			accept: map[eventbus.Type]struct{}{
				eventbus.TypeGeofenceEntered:  {},
				eventbus.TypePositionReceived: {},
			},
			fn: wasteProgressW.Handle,
		},
		{
			name: coldchainworker.ConsumerColdChain,
			accept: map[eventbus.Type]struct{}{
				eventbus.TypePositionReceived: {},
			},
			fn: coldchainW.Handle,
		},
		{
			name: cxworker.ConsumerConstructionHours,
			accept: map[eventbus.Type]struct{}{
				eventbus.TypePositionReceived: {},
			},
			fn: constructionHoursW.Handle,
		},
		{
			name: cxworker.ConsumerConstructionSite,
			accept: map[eventbus.Type]struct{}{
				eventbus.TypeGeofenceExited:   {},
				eventbus.TypePositionReceived: {},
			},
			fn: constructionSiteW.Handle,
		},
		{
			name: maintworker.ConsumerConstructionMaintenance,
			accept: map[eventbus.Type]struct{}{
				eventbus.TypeConstructionHoursUpdated: {},
			},
			fn: constructionMaintW.Handle,
		},
		{
			name: immobilizeworker.ConsumerImmobilize,
			accept: map[eventbus.Type]struct{}{
				eventbus.TypeImmobilizeApproved:         {},
				eventbus.TypeImmobilizeRestoreRequested: {},
			},
			fn: immobilizeW.Handle,
		},
		{
			name: schoolworker.ConsumerSchoolBoarding,
			accept: map[eventbus.Type]struct{}{
				eventbus.TypeSchoolStopDeparted: {},
			},
			fn: schoolBoardingW.Handle,
		},
		{
			name: schoolworker.ConsumerSchoolDeviation,
			accept: map[eventbus.Type]struct{}{
				eventbus.TypeSchoolStopArrived: {},
				eventbus.TypePositionReceived:  {},
			},
			fn: schoolDeviationW.Handle,
		},
		{
			name: schoolworker.ConsumerSchoolArrival,
			accept: map[eventbus.Type]struct{}{
				eventbus.TypePositionReceived: {},
			},
			fn: schoolArrivalW.Handle,
		},
		{
			name: driversafetyworker.ConsumerDriverSafety,
			accept: map[eventbus.Type]struct{}{
				eventbus.TypeAlertCreated: {},
				eventbus.TypeOverspeed:    {},
			},
			fn: driverSafetyW.Handle,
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
	go rentalOverdueW.Run(ctx, 60*time.Second)
	go fieldServiceSLAW.Run(ctx, 60*time.Second)
	go wasteProgressW.Run(ctx, 60*time.Second)
	go driverSafetyW.RunNightlyReconcile(ctx, time.Hour)

	<-ctx.Done()
	log.Info("worker shutdown")
}
