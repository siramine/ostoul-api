// Command seed wipes Atlas demo data and inserts world fixtures for local/dev.
// For a full operational day (jobs, waste, telemetry), use: make simday
package main

import (
	"context"
	"log/slog"
	"os"

	"github.com/ostoul/ostoul-api/internal/platform/config"
	"github.com/ostoul/ostoul-api/internal/platform/db"
	"github.com/ostoul/ostoul-api/internal/platform/logx"
	"github.com/ostoul/ostoul-api/internal/platformcontrol"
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

	ctx := context.Background()
	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Error("db", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	log.Info("wiping + seeding world fixtures", "tenant", simfixture.TenantID, "vehicles", simfixture.SeedCount())
	if err := simfixture.ResetAndSeed(ctx, pool); err != nil {
		log.Error("seed failed", "err", err)
		os.Exit(1)
	}
	n, err := simfixture.SyncTraccarDevices(ctx, pool, cfg)
	if err != nil {
		log.Warn("traccar sync incomplete", "err", err, "synced", n)
	} else if n > 0 {
		log.Info("synced traccar devices", "count", n)
	} else {
		log.Info("traccar sync skipped (no API token) — run with Traccar credentials before simulate/simday")
	}
	log.Info("seed complete",
		"controlLogin", platformcontrol.DevPlatformOperatorEmail+"/"+platformcontrol.DevPlatformOperatorPassword,
		"fleetLogin", "dispatcher@atlas-transport.ma/password",
	)
}
