// Command simulate emits OsmAnd telemetry for seeded vehicles (load-only).
// Prefer `make simday` for full operational days (wipe+seed+HTTP packs+telemetry).
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ostoul/ostoul-api/internal/platform/config"
	"github.com/ostoul/ostoul-api/internal/platform/db"
	"github.com/ostoul/ostoul-api/internal/platform/logx"
	"github.com/ostoul/ostoul-api/internal/simday/telemetry"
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

	osrmURL := telemetry.Getenv("OSTOUL_SIM_OSRM_URL", "")
	if osrmURL == "" {
		osrmURL = cfg.OSRM.URL
	}
	eng := telemetry.NewEngine(log, pool, telemetry.Config{
		Interval:    telemetry.DurationEnv("OSTOUL_SIM_INTERVAL", 5*time.Second),
		OsmAndURL:   telemetry.Getenv("OSTOUL_SIM_OSMAND_URL", "http://localhost:5055"),
		Workers:     telemetry.IntEnv("OSTOUL_SIM_WORKERS", 64),
		Heavy:       telemetry.EnvBool("OSTOUL_SIM_HEAVY", false),
		ParkedRatio: telemetry.FloatEnv("OSTOUL_SIM_PARKED_RATIO", 0),
		OSRMURL:     osrmURL,
		OSRMTimeout: cfg.OSRM.Timeout,
		OSRMProfile: cfg.OSRM.Profile,
	})
	n, err := eng.SyncMappings(ctx, cfg)
	if err != nil {
		log.Error("traccar sync failed", "err", err, "synced", n)
		os.Exit(1)
	}
	if n > 0 {
		log.Info("synced traccar device ids", "count", n)
	}
	if err := eng.LoadDevices(ctx); err != nil {
		log.Error("load devices", "err", err)
		os.Exit(1)
	}
	if len(eng.Devices()) == 0 {
		log.Error("no seed devices — run make seed or make simday first")
		os.Exit(1)
	}
	unmapped := 0
	for _, d := range eng.Devices() {
		if d.TraccarDeviceID == "" {
			unmapped++
		}
	}
	if unmapped > 0 {
		log.Error("devices missing traccar mapping — set OSTOUL_TRACCAR_API_TOKEN and run make seed", "unmapped", unmapped)
		os.Exit(1)
	}
	eng.Run(ctx)
}
