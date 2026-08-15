package simfixture

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"sync"
	"sync/atomic"

	"github.com/jackc/pgx/v5/pgxpool"
	devicespg "github.com/ostoul/ostoul-api/internal/devices/postgres"
	"github.com/ostoul/ostoul-api/internal/platform/config"
	"github.com/ostoul/ostoul-api/internal/traccar"
)

// ResetAndSeed wipes Atlas demo data and inserts world fixtures in one transaction.
func ResetAndSeed(ctx context.Context, pool *pgxpool.Pool) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := Wipe(ctx, tx); err != nil {
		return fmt.Errorf("wipe: %w", err)
	}
	if err := SeedWorld(ctx, tx); err != nil {
		return fmt.Errorf("seed: %w", err)
	}
	return tx.Commit(ctx)
}

// SyncTraccarDevices maps seed hardware devices into Traccar (required for OsmAnd).
func SyncTraccarDevices(ctx context.Context, pool *pgxpool.Pool, cfg config.Config) (int, error) {
	token, err := traccar.ResolveAPIToken(ctx, cfg.Traccar.BaseURL, cfg.Traccar.APIToken, cfg.Traccar.Email, cfg.Traccar.Password, cfg.Env)
	if err != nil {
		return 0, err
	}
	if token == "" {
		return 0, nil
	}
	cfg.Traccar.APIToken = token

	mapper := &devicespg.Mapper{Pool: pool}
	httpClient := traccar.NewHTTPCommandClient(cfg.Traccar.BaseURL, cfg.Traccar.APIToken)
	svc := &devicespg.DeviceService{
		Repo:     &devicespg.DeviceRepo{Pool: pool},
		Mapper:   mapper,
		Commands: &traccar.DeviceCommands{Mapper: mapper, Client: httpClient, Devices: httpClient},
	}
	rows, err := pool.Query(ctx, `
		SELECT d.id, d.tenant_id FROM devices d
		WHERE d.id LIKE 'seed_%' AND COALESCE(d.kind, 'hardware') = 'hardware'
		ORDER BY d.id`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	type item struct{ id, tenant string }
	var list []item
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.id, &it.tenant); err != nil {
			return 0, err
		}
		list = append(list, it)
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}

	workers := 8
	if v := os.Getenv("OSTOUL_SEED_SYNC_WORKERS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			workers = n
		}
	}
	if workers > len(list) {
		workers = len(list)
	}
	if workers < 1 {
		return 0, nil
	}
	jobs := make(chan item, len(list))
	var synced atomic.Int64
	var once sync.Once
	var firstErr error
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for it := range jobs {
				if _, err := svc.EnsureMapping(ctx, it.tenant, it.id); err != nil {
					once.Do(func() { firstErr = fmt.Errorf("%s: %w", it.id, err) })
					continue
				}
				synced.Add(1)
			}
		}()
	}
	for _, it := range list {
		jobs <- it
	}
	close(jobs)
	wg.Wait()
	return int(synced.Load()), firstErr
}
