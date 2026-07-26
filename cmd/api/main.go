package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ostoul/ostoul-api/internal/app/memory"
	"github.com/ostoul/ostoul-api/internal/auth"
	authpg "github.com/ostoul/ostoul-api/internal/auth/postgres"
	alertspg "github.com/ostoul/ostoul-api/internal/alerts/postgres"
	analyticspg "github.com/ostoul/ostoul-api/internal/analytics/postgres"
	catalogpg "github.com/ostoul/ostoul-api/internal/catalog/postgres"
	"github.com/ostoul/ostoul-api/internal/devices"
	devicespg "github.com/ostoul/ostoul-api/internal/devices/postgres"
	membus "github.com/ostoul/ostoul-api/internal/eventbus/memory"
	fleetspg "github.com/ostoul/ostoul-api/internal/fleets/postgres"
	geopg "github.com/ostoul/ostoul-api/internal/geofences/postgres"
	"github.com/ostoul/ostoul-api/internal/ingestion"
	"github.com/ostoul/ostoul-api/internal/outbox"
	"github.com/ostoul/ostoul-api/internal/platform/config"
	"github.com/ostoul/ostoul-api/internal/platform/db"
	"github.com/ostoul/ostoul-api/internal/platform/logx"
	"github.com/ostoul/ostoul-api/internal/platform/migrate"
	"github.com/ostoul/ostoul-api/internal/telemetry"
	telempg "github.com/ostoul/ostoul-api/internal/telemetry/postgres"
	"github.com/ostoul/ostoul-api/internal/traccar"
	tripspg "github.com/ostoul/ostoul-api/internal/trips/postgres"
	v1 "github.com/ostoul/ostoul-api/internal/transport/http/v1"
	vehiclespg "github.com/ostoul/ostoul-api/internal/vehicles/postgres"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("config", "err", err)
		os.Exit(1)
	}
	log := logx.New(cfg.LogLevel)
	slog.SetDefault(log)

	ctx := context.Background()

	var (
		apiDeps v1.Dependencies
		bridge  *traccar.Bridge
		whAudit traccar.AuditStore
	)

	jwtMgr := auth.NewJWTManager(cfg.JWTSecret, 24*time.Hour)
	oidcAuth := auth.NewJWKSAuthenticator(auth.OIDCConfig{Issuer: cfg.OIDC.Issuer, Audience: cfg.OIDC.Audience})
	composers := []auth.Authenticator{jwtMgr}
	if oidcAuth.Enabled() {
		composers = append(composers, oidcAuth)
	}
	composite := auth.Composite{Authns: composers}

	if cfg.Store == "memory" {
		bus := membus.New()
		store := telemetry.NewMemoryStore()
		pipeline := &ingestion.Pipeline{Store: store, Bus: bus}
		mapper := traccar.NewStubMapper()
		bridge = &traccar.Bridge{
			Mapper: mapper, Normalizer: traccar.DefaultNormalizer{}, Pipeline: pipeline, Commands: traccar.NoopCommandClient{},
		}
		apiDeps = v1.Dependencies{
			Auth: composite, AuthSvc: &auth.AppService{JWT: jwtMgr, Authn: composite},
			Fleets: memory.NewFleetService(), Vehicles: memory.NewVehicleService(),
			Devices: memory.NewDeviceService(), Alerts: memory.NewAlertService(),
		}
	} else {
		if cfg.AutoMigrate {
			if err := migrate.Up(cfg.DatabaseURL, cfg.MigrationsDir); err != nil {
				log.Error("migrate", "err", err)
				os.Exit(1)
			}
		}
		pool, err := db.Connect(ctx, cfg.DatabaseURL)
		if err != nil {
			log.Error("db", "err", err)
			os.Exit(1)
		}
		defer pool.Close()

		posStore := &telempg.Store{Pool: pool}
		outBus := &outbox.BusPublisher{Pool: pool}
		pipeline := &ingestion.Pipeline{Store: posStore, Bus: outBus}
		mapper := &devicespg.Mapper{Pool: pool}
		var cmds traccar.CommandClient = traccar.NoopCommandClient{}
		var deviceCmds devices.CommandPort
		if cfg.Traccar.APIToken != "" {
			cmds = traccar.NewHTTPCommandClient(cfg.Traccar.BaseURL, cfg.Traccar.APIToken)
			deviceCmds = &traccar.DeviceCommands{Mapper: mapper, Client: cmds}
		}
		bridge = &traccar.Bridge{
			Mapper: mapper, Normalizer: traccar.DefaultNormalizer{}, Pipeline: pipeline, Commands: cmds,
		}
		whAudit = traccar.PoolAuditor{Exec: func(ctx context.Context, sql string, args ...any) error {
			_, err := pool.Exec(ctx, sql, args...)
			return err
		}}

		users := &authpg.UserRepo{Pool: pool}
		authSvc := &auth.AppService{Users: users, JWT: jwtMgr, Authn: composite}
		apiDeps = v1.Dependencies{
			Auth:       composite,
			AuthSvc:    authSvc,
			Membership: users,
			Fleets:     &fleetspg.FleetService{Repo: &fleetspg.FleetRepo{Pool: pool}},
			Vehicles:   &vehiclespg.VehicleService{Repo: &vehiclespg.VehicleRepo{Pool: pool}},
			Devices:    &devicespg.DeviceService{Repo: &devicespg.DeviceRepo{Pool: pool}, Commands: deviceCmds},
			Alerts:     &alertspg.AlertService{Repo: &alertspg.AlertRepo{Pool: pool}},
			Trips:      &tripspg.TripService{Repo: &tripspg.TripRepo{Pool: pool}},
			Geofences:  &geopg.GeofenceService{Repo: &geopg.GeofenceRepo{Pool: pool}},
			Analytics:  &analyticspg.AnalyticsService{Pool: pool},
			Positions:  posStore,
			TripPlay:   &tripspg.Playback{Pool: pool, Positions: posStore},
			Catalog:    &catalogpg.CatalogService{Repo: &catalogpg.CatalogRepo{Pool: pool}},
		}
	}

	api := v1.NewHandler(apiDeps)
	mux := http.NewServeMux()
	mux.Handle("/", api)
	mux.Handle("/internal/traccar/webhook", &traccar.WebhookHandler{
		Bridge: bridge, Secret: cfg.Traccar.WebhookSecret, Audit: whAudit, Enabled: cfg.Traccar.Enabled,
	})

	srv := &http.Server{Addr: cfg.HTTPAddr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		log.Info("ostoul-api listening", "addr", cfg.HTTPAddr, "env", cfg.Env, "store", cfg.Store)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Error("server failed", "err", err)
			os.Exit(1)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownGrace)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
	log.Info("shutdown complete")
}
