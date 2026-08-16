// Command simday wipes Atlas demo data, seeds world fixtures, then drives a full
// operational day from outside Ostoul: OsmAnd→Traccar telemetry + HTTP as real users.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ostoul/ostoul-api/internal/bootstrap"
	"github.com/ostoul/ostoul-api/internal/platform/config"
	"github.com/ostoul/ostoul-api/internal/platform/db"
	"github.com/ostoul/ostoul-api/internal/platform/logx"
	"github.com/ostoul/ostoul-api/internal/simday"
	"github.com/ostoul/ostoul-api/internal/simday/telemetry"
	"github.com/ostoul/ostoul-api/internal/simfixture"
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

	apiURL := telemetry.Getenv("OSTOUL_API_URL", "http://localhost:8080")
	packs := simday.ParsePacks(telemetry.Getenv("OSTOUL_SIMDAY_PACKS", "all"))
	duration := telemetry.DurationEnv("OSTOUL_SIMDAY_DURATION", 25*time.Minute)

	log.Info("simday: wipe + seed world", "tenant", simfixture.TenantID)
	if err := simfixture.ResetAndSeed(ctx, pool); err != nil {
		log.Error("seed failed", "err", err)
		os.Exit(1)
	}

	n, err := simfixture.SyncTraccarDevices(ctx, pool, cfg)
	if err != nil {
		log.Error("traccar sync failed — OsmAnd will 400 without mappings", "err", err, "synced", n)
		os.Exit(1)
	}
	log.Info("traccar devices synced", "count", n)

	osrmURL := telemetry.Getenv("OSTOUL_SIM_OSRM_URL", "")
	if osrmURL == "" {
		osrmURL = cfg.OSRM.URL
	}
	telCfg := telemetry.Config{
		Interval:    telemetry.DurationEnv("OSTOUL_SIM_INTERVAL", 5*time.Second),
		OsmAndURL:   telemetry.Getenv("OSTOUL_SIM_OSMAND_URL", "http://localhost:5055"),
		Workers:     telemetry.IntEnv("OSTOUL_SIM_WORKERS", 16),
		Heavy:       telemetry.EnvBool("OSTOUL_SIM_HEAVY", false),
		OSRMURL:     osrmURL,
		OSRMTimeout: cfg.OSRM.Timeout,
		OSRMProfile: cfg.OSRM.Profile,
	}
	eng := telemetry.NewEngine(log, pool, telCfg)
	if err := eng.LoadDevices(ctx); err != nil {
		log.Error("load devices", "err", err)
		os.Exit(1)
	}
	if len(eng.Devices()) == 0 {
		log.Error("no devices after seed")
		os.Exit(1)
	}
	unmapped := 0
	for _, d := range eng.Devices() {
		if d.TraccarDeviceID == "" {
			unmapped++
		}
	}
	if unmapped > 0 {
		log.Error("devices missing traccar mapping", "unmapped", unmapped)
		os.Exit(1)
	}

	disp := &simday.Client{Base: apiURL, Log: log, Actor: "dispatcher"}
	drv1 := &simday.Client{Base: apiURL, Log: log, Actor: "driver1"}
	drv2 := &simday.Client{Base: apiURL, Log: log, Actor: "driver2"}
	admin := &simday.Client{Base: apiURL, Log: log, Actor: "admin"}
	if err := disp.Login(ctx, bootstrap.DevDispatcherMail, "password"); err != nil {
		log.Error("dispatcher login", "err", err)
		os.Exit(1)
	}
	if err := drv1.Login(ctx, "driver@atlas-transport.ma", "password"); err != nil {
		log.Error("driver1 login", "err", err)
		os.Exit(1)
	}
	if err := drv2.Login(ctx, "driver2@atlas-transport.ma", "password"); err != nil {
		log.Error("driver2 login", "err", err)
		os.Exit(1)
	}
	if err := admin.Login(ctx, bootstrap.DevAdminMail, "password"); err != nil {
		log.Error("admin login", "err", err)
		os.Exit(1)
	}

	day := &simday.Day{
		Log: log, API: apiURL,
		Actors:  simday.Actors{Dispatcher: disp, Driver1: drv1, Driver2: drv2, Admin: admin},
		Tel:     eng,
		Packs:   packs,
		Started: time.Now().UTC(),
	}

	telCtx, telCancel := context.WithCancel(ctx)
	defer telCancel()
	go eng.Run(telCtx)

	log.Info("simday: packs running — watch ostoul-web",
		"api", apiURL,
		"duration", duration.String(),
		"login", bootstrap.DevDispatcherMail+"/password",
	)

	packDone := make(chan struct{})
	go func() {
		defer close(packDone)
		_ = day.RunPacks(ctx)
	}()

	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		log.Info("simday interrupted")
	case <-packDone:
		log.Info("all packs finished — keeping telemetry until duration/interrupt")
		select {
		case <-ctx.Done():
		case <-timer.C:
		}
	case <-timer.C:
		log.Info("simday duration elapsed")
	}
	telCancel()

	// Automated §5.4 simday acceptance (DB assertions after worker settle).
	// Set OSTOUL_SIMDAY_ACCEPT=0 to skip (visual-only runs).
	if telemetry.EnvBool("OSTOUL_SIMDAY_ACCEPT", true) {
		settle := telemetry.DurationEnv("OSTOUL_SIMDAY_SETTLE", 45*time.Second)
		log.Info("simday: acceptance checks", "settle", settle.String())
		checks, err := simday.Accept(ctx, pool, simday.AcceptOpts{
			TenantID: simfixture.TenantID,
			Since:    day.Started,
			Packs:    packs,
			Settle:   settle,
		})
		if err != nil {
			log.Error("simday accept query failed", "err", err)
			os.Exit(1)
		}
		fmt.Print(simday.FormatChecks(checks))
		if failed := simday.FailedNames(checks); len(failed) > 0 {
			log.Error("simday acceptance FAILED", "failed", failed)
			os.Exit(1)
		}
		log.Info("simday acceptance PASS")
	}

	log.Info("simday complete")
}
