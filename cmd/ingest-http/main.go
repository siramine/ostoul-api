// Command ingest-http is the dedicated Traccar webhook listener + raw Kafka consumer.
// Traccar FORWARD_URL should point here so product API CPU is not shared with ingest.
package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	catalogpg "github.com/ostoul/ostoul-api/internal/catalog/postgres"
	"github.com/ostoul/ostoul-api/internal/devices"
	devicespg "github.com/ostoul/ostoul-api/internal/devices/postgres"
	"github.com/ostoul/ostoul-api/internal/eventbus"
	kafkabus "github.com/ostoul/ostoul-api/internal/eventbus/kafka"
	"github.com/ostoul/ostoul-api/internal/ingestion"
	"github.com/ostoul/ostoul-api/internal/outbox"
	"github.com/ostoul/ostoul-api/internal/platform/config"
	"github.com/ostoul/ostoul-api/internal/platform/db"
	"github.com/ostoul/ostoul-api/internal/platform/logx"
	"github.com/ostoul/ostoul-api/internal/platform/observ"
	"github.com/ostoul/ostoul-api/internal/platform/ttlcache"
	"github.com/ostoul/ostoul-api/internal/telemetry"
	telempg "github.com/ostoul/ostoul-api/internal/telemetry/postgres"
	"github.com/ostoul/ostoul-api/internal/traccar"
	vehiclespg "github.com/ostoul/ostoul-api/internal/vehicles/postgres"
	kafkago "github.com/segmentio/kafka-go"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("config", "err", err)
		os.Exit(1)
	}
	log := logx.New(cfg.LogLevel)
	slog.SetDefault(log)

	metrics := observ.NewRegistry("ostoul-ingest-http")
	rootCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	shutdownTracing := observ.InitTracing(rootCtx, "ostoul-ingest-http", cfg.OTelEndpoint, cfg.Env)
	defer func() {
		flushCtx, flushCancel := context.WithTimeout(context.Background(), cfg.ShutdownGrace)
		defer flushCancel()
		_ = shutdownTracing(flushCtx)
	}()

	if cfg.MetricsAddr != "" {
		go func() {
			if err := observ.ServeMetrics(rootCtx, cfg.MetricsAddr, metrics); err != nil {
				log.Error("metrics server", "err", err)
			}
		}()
	}

	concurrency := cfg.EventBus.RawWebhookConsumerConcurrency
	if concurrency < 1 {
		concurrency = 1
	}
	// Size pool with headroom above concurrent Bridge TXs.
	if _, ok := os.LookupEnv("OSTOUL_DB_MAX_CONNS"); !ok {
		_ = os.Setenv("OSTOUL_DB_MAX_CONNS", strconv.Itoa(concurrency+8))
	}

	pool, err := db.Connect(rootCtx, cfg.DatabaseURL)
	if err != nil {
		log.Error("db", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	stateStore := &vehiclespg.StateStore{Pool: pool}
	posStore := &telempg.Store{
		Pool:    pool,
		Metrics: metrics,
		AfterPositionsTx: func(ctx context.Context, tx pgx.Tx, positions []telemetry.Position) error {
			ins := make([]vehiclespg.PositionUpdate, len(positions))
			for i, p := range positions {
				ins[i] = vehiclespg.PositionUpdate{
					VehicleID:  p.VehicleID,
					TenantID:   p.TenantID,
					DeviceID:   p.DeviceID,
					Lat:        p.Lat,
					Lng:        p.Lng,
					SpeedKmh:   p.SpeedKmh,
					Heading:    p.Heading,
					Ignition:   p.Ignition,
					Attributes: p.Attributes,
					OccurredAt: p.RecordedAt,
				}
			}
			return stateStore.ApplyPositionsInTxIngest(ctx, tx, ins)
		},
	}
	outBus := &outbox.BusPublisher{Pool: pool}
	pipeline := &ingestion.Pipeline{
		Store: posStore, Bus: outBus, SlimPositionEvent: cfg.PositionEventSlim,
		HistorySignificantChange: cfg.HistorySignificantChange,
		HistoryGate: telemetry.HistoryGateConfig{
			MoveM: cfg.HistoryMoveM, SpeedDeltaKmh: cfg.HistorySpeedDeltaKmh, Heartbeat: cfg.HistoryHeartbeat,
		},
	}
	if cfg.HistorySignificantChange {
		pipeline.HistoryLookup = &telempg.HistoryGateLookup{
			Pool: pool, ExceptionCache: ttlcache.New[bool](30 * time.Second),
		}
	}

	var mapper devices.Mapper = &devicespg.Mapper{Pool: pool}
	if cfg.Traccar.MappingCacheTTL >= 0 {
		ttl := cfg.Traccar.MappingCacheTTL
		if ttl == 0 {
			ttl = 5 * time.Minute
		}
		mapper = devices.NewCachedMapper(mapper, ttl)
	}

	var cmds traccar.CommandClient = traccar.NoopCommandClient{}
	if cfg.Traccar.APIToken != "" {
		cmds = traccar.NewHTTPCommandClient(cfg.Traccar.BaseURL, cfg.Traccar.APIToken)
	}
	bridge := &traccar.Bridge{
		Mapper: mapper, Normalizer: traccar.DefaultNormalizer{
			AttrAllowlist: cfg.AttrAllowlist,
			Metrics:       metrics,
		}, Pipeline: pipeline, Commands: cmds,
	}
	bridge.OTA = catalogpg.OTAProgressAdapter{Catalog: &catalogpg.CatalogService{Repo: &catalogpg.CatalogRepo{Pool: pool}}}

	var audit traccar.AuditStore = &traccar.SamplingAuditor{
		Inner: traccar.PoolAuditor{Exec: func(ctx context.Context, sql string, args ...any) error {
			_, err := pool.Exec(ctx, sql, args...)
			return err
		}},
		Rate: cfg.Traccar.WebhookAuditRate,
	}

	wh := &traccar.WebhookHandler{
		Bridge:  bridge,
		Secret:  cfg.Traccar.WebhookSecret,
		Audit:   audit,
		Enabled: cfg.Traccar.Enabled,
		Metrics: metrics,
	}

	rawTopic := cfg.EventBus.PositionsRawTopic
	if rawTopic == "" {
		rawTopic = "ostoul.positions.raw"
	}
	rawGroup := cfg.EventBus.RawWebhookConsumerGroup
	if rawGroup == "" {
		rawGroup = "ostoul-webhook-raw"
	}
	rawDLQ := cfg.EventBus.PositionsRawDLQTopic
	if rawDLQ == "" {
		rawDLQ = "ostoul.positions.raw.dlq"
	}

	consumerCtx, cancelConsumers := context.WithCancel(context.Background())
	var waitConsumers func()
	if cfg.EventBus.Driver == "kafka" {
		pub := kafkabus.NewRawWebhookPublisherWithTimeout(cfg.EventBus.Brokers, rawTopic, cfg.EventBus.WriteTimeout)
		defer pub.Close()
		wh.AsyncPublisher = pub
		waitConsumers = kafkabus.StartRawWebhookConsumers(consumerCtx, kafkabus.RawConsumerGroupOptions{
			Brokers:     cfg.EventBus.Brokers,
			Topic:       rawTopic,
			Group:       rawGroup,
			Concurrency: concurrency,
			Process:     wh,
			Policy:      eventbus.DefaultRetry(),
			DLQ:         &outbox.DLQStore{Pool: pool},
			DLQTopic:    rawDLQ,
			Metrics:     metrics,
			Log:         log,
			Classify:    traccar.ClassifyProcessError,
			BatchSize:   cfg.EventBus.RawApplyBatchSize,
			BatchWait:   cfg.EventBus.RawApplyBatchWait,
		})
	} else {
		log.Warn("OSTOUL_EVENTBUS_DRIVER is not kafka — ingest-http will process webhooks synchronously")
	}

	addr := getenv("OSTOUL_INGEST_HTTP_ADDR", getenv("OSTOUL_HTTP_ADDR", ":8083"))
	mux := http.NewServeMux()
	mux.Handle("/internal/traccar/webhook", observ.HTTPHandler("ostoul-ingest-http", observ.HTTPMiddleware(metrics, wh)))
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("/ready", func(w http.ResponseWriter, r *http.Request) {
		readyHandler(w, r, pool, cfg)
	})
	mux.Handle("/metrics", metrics.Handler())

	srv := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		log.Info("ostoul-ingest-http listening",
			"addr", addr,
			"async", cfg.EventBus.Driver == "kafka",
			"rawTopic", rawTopic,
			"rawGroup", rawGroup,
			"concurrency", concurrency,
			"applyBatchSize", cfg.EventBus.RawApplyBatchSize,
			"applyBatchWait", cfg.EventBus.RawApplyBatchWait,
			"rawDLQ", rawDLQ,
		)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Error("server failed", "err", err)
			os.Exit(1)
		}
	}()

	<-rootCtx.Done()
	log.Info("ingest-http shutting down")

	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), cfg.ShutdownGrace)
	defer cancelShutdown()
	_ = srv.Shutdown(shutdownCtx)

	cancelConsumers()
	if waitConsumers != nil {
		done := make(chan struct{})
		go func() {
			waitConsumers()
			close(done)
		}()
		select {
		case <-done:
		case <-shutdownCtx.Done():
			log.Warn("ingest-http consumer drain timed out")
		}
	}
	log.Info("ingest-http shutdown complete")
}

func readyHandler(w http.ResponseWriter, r *http.Request, pool *pgxpool.Pool, cfg config.Config) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := pool.Ping(ctx); err != nil {
		http.Error(w, "db not ready", http.StatusServiceUnavailable)
		return
	}
	if cfg.EventBus.Driver == "kafka" && len(cfg.EventBus.Brokers) > 0 {
		conn, err := kafkago.DialContext(ctx, "tcp", cfg.EventBus.Brokers[0])
		if err != nil {
			http.Error(w, "kafka not ready", http.StatusServiceUnavailable)
			return
		}
		_ = conn.Close()
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ready"))
}

func getenv(k, fallback string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return fallback
}
