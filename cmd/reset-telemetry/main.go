// Command reset-telemetry clears trips, alerts, positions, and related
// pipeline state while keeping fleets/vehicles/devices/geofences/rules.
// When Kafka brokers are reachable it also deletes/recreates event topics
// and drops ostoul-* consumer groups so lag cannot refill the DB.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/ostoul/ostoul-api/internal/platform/config"
	"github.com/ostoul/ostoul-api/internal/platform/db"
	"github.com/ostoul/ostoul-api/internal/platform/logx"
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

	ctx := context.Background()
	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Error("db", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	tx, err := pool.Begin(ctx)
	if err != nil {
		log.Error("begin", "err", err)
		os.Exit(1)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	_, err = tx.Exec(ctx, `
		TRUNCATE TABLE
			positions,
			trips,
			alerts,
			geofence_events,
			vehicle_geofence_state,
			vehicle_current_state,
			event_outbox,
			processed_events,
			event_dlq,
			traccar_webhook_audit,
			analytics_distance_day,
			analytics_position_day,
			notifications,
			webhook_deliveries
		RESTART IDENTITY CASCADE`)
	if err != nil {
		log.Error("truncate", "err", err)
		os.Exit(1)
	}

	_, err = tx.Exec(ctx, `
		UPDATE vehicles
		SET status = CASE
			WHEN status IN ('maintenance', 'critical') THEN status
			ELSE 'offline'
		END,
		updated_at = now()`)
	if err != nil {
		log.Error("reset vehicle status", "err", err)
		os.Exit(1)
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO vehicle_current_state (
			vehicle_id, tenant_id, presence, motion, override_status, updated_at
		)
		SELECT
			v.id,
			v.tenant_id,
			'offline',
			'parked',
			CASE WHEN v.status IN ('maintenance', 'critical') THEN v.status ELSE '' END,
			now()
		FROM vehicles v
		ON CONFLICT (vehicle_id) DO UPDATE SET
			presence = 'offline',
			motion = 'parked',
			device_id = '',
			lat = NULL,
			lng = NULL,
			speed_kmh = 0,
			ignition = NULL,
			heading = 0,
			attributes = '{}'::jsonb,
			last_event_at = NULL,
			last_position_at = NULL,
			last_online_at = NULL,
			override_status = EXCLUDED.override_status,
			updated_at = now()`)
	if err != nil {
		log.Error("reseed current-state", "err", err)
		os.Exit(1)
	}

	if err := tx.Commit(ctx); err != nil {
		log.Error("commit", "err", err)
		os.Exit(1)
	}

	type row struct {
		Name  string
		Count int64
	}
	counts := []row{
		{"positions", 0},
		{"trips", 0},
		{"alerts", 0},
		{"event_outbox", 0},
		{"processed_events", 0},
		{"notifications", 0},
		{"vehicle_current_state", 0},
	}
	for i := range counts {
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM `+counts[i].Name).Scan(&counts[i].Count); err != nil {
			log.Error("count", "table", counts[i].Name, "err", err)
			os.Exit(1)
		}
	}

	log.Info("postgres telemetry reset complete")
	for _, c := range counts {
		fmt.Printf("%-24s %d\n", c.Name, c.Count)
	}

	if err := resetKafka(ctx, log, cfg.EventBus); err != nil {
		log.Error("kafka reset", "err", err)
		os.Exit(1)
	}
	log.Info("telemetry reset complete")
}

func resetKafka(ctx context.Context, log *slog.Logger, bus config.EventBusConfig) error {
	if len(bus.Brokers) == 0 || bus.Brokers[0] == "" {
		log.Info("kafka reset skipped (no brokers)")
		return nil
	}

	addr := kafkago.TCP(bus.Brokers[0])
	client := &kafkago.Client{Addr: addr, Timeout: 30 * time.Second}

	topics := uniqueNonEmpty(bus.Topic, bus.DLQTopic, bus.PositionsRawTopic, bus.PositionsRawDLQTopic)
	if len(topics) == 0 {
		log.Info("kafka reset skipped (no topics configured)")
		return nil
	}

	// Probe connectivity; skip cleanly when Kafka is down (e.g. memory-bus local runs).
	if _, err := client.Metadata(ctx, &kafkago.MetadataRequest{Addr: addr, Topics: topics}); err != nil {
		log.Warn("kafka reset skipped (unreachable)", "brokers", bus.Brokers, "err", err)
		return nil
	}

	log.Info("resetting kafka topics", "brokers", bus.Brokers, "topics", topics)

	delRes, err := client.DeleteTopics(ctx, &kafkago.DeleteTopicsRequest{Addr: addr, Topics: topics})
	if err != nil {
		return fmt.Errorf("delete topics: %w", err)
	}
	for name, terr := range delRes.Errors {
		if terr == nil || errors.Is(terr, kafkago.UnknownTopicOrPartition) {
			continue
		}
		if errors.Is(terr, kafkago.GroupSubscribedToTopic) {
			return fmt.Errorf("delete topic %s: %w — stop ingest/worker (active consumers), then re-run", name, terr)
		}
		return fmt.Errorf("delete topic %s: %w", name, terr)
	}

	if err := waitTopicsGone(ctx, client, addr, topics, 30*time.Second); err != nil {
		return err
	}

	eventParts := intEnv("OSTOUL_KAFKA_PARTITIONS", 24)
	dlqParts := intEnv("OSTOUL_KAFKA_DLQ_PARTITIONS", 6)
	create := make([]kafkago.TopicConfig, 0, len(topics))
	for _, name := range topics {
		parts := eventParts
		if name == bus.DLQTopic || name == bus.PositionsRawDLQTopic {
			parts = dlqParts
		}
		create = append(create, kafkago.TopicConfig{
			Topic:             name,
			NumPartitions:     parts,
			ReplicationFactor: 1,
		})
	}
	creRes, err := client.CreateTopics(ctx, &kafkago.CreateTopicsRequest{Addr: addr, Topics: create})
	if err != nil {
		return fmt.Errorf("create topics: %w", err)
	}
	for name, terr := range creRes.Errors {
		if terr == nil || errors.Is(terr, kafkago.TopicAlreadyExists) {
			continue
		}
		return fmt.Errorf("create topic %s: %w", name, terr)
	}

	groups := consumerGroupsToDelete(ctx, client, addr)
	if len(groups) == 0 {
		log.Info("kafka topics recreated", "topics", topics, "groups_deleted", 0)
		return nil
	}
	grpRes, err := client.DeleteGroups(ctx, &kafkago.DeleteGroupsRequest{Addr: addr, GroupIDs: groups})
	if err != nil {
		log.Warn("delete consumer groups", "err", err)
	} else {
		deleted := 0
		for id, gerr := range grpRes.Errors {
			if gerr == nil || errors.Is(gerr, kafkago.GroupIdNotFound) {
				deleted++
				continue
			}
			// NonEmptyGroup means a live consumer re-joined after topic recreate.
			log.Warn("delete consumer group", "group", id, "err", gerr)
		}
		log.Info("kafka topics recreated", "topics", topics, "groups_deleted", deleted)
	}
	return nil
}

func consumerGroupsToDelete(ctx context.Context, client *kafkago.Client, addr net.Addr) []string {
	known := []string{
		"ostoul-alerts",
		"ostoul-analytics",
		"ostoul-vehicle-state",
		"ostoul-trips",
		"ostoul-geofences",
		"ostoul-notifications",
		"ostoul-devices",
		"ostoul-dispatch-odo-wo",
		"ostoul-webhook-raw",
	}
	seen := make(map[string]struct{}, len(known))
	out := make([]string, 0, len(known))
	add := func(id string) {
		id = strings.TrimSpace(id)
		if id == "" {
			return
		}
		if _, ok := seen[id]; ok {
			return
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	for _, id := range known {
		add(id)
	}
	list, err := client.ListGroups(ctx, &kafkago.ListGroupsRequest{Addr: addr})
	if err == nil {
		for _, g := range list.Groups {
			if strings.HasPrefix(g.GroupID, "ostoul-") {
				add(g.GroupID)
			}
		}
	}
	return out
}

func waitTopicsGone(ctx context.Context, client *kafkago.Client, addr net.Addr, topics []string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		meta, err := client.Metadata(ctx, &kafkago.MetadataRequest{Addr: addr, Topics: topics})
		if err != nil {
			return fmt.Errorf("metadata while waiting for topic delete: %w", err)
		}
		stillThere := false
		for _, t := range meta.Topics {
			if t.Error != nil && errors.Is(t.Error, kafkago.UnknownTopicOrPartition) {
				continue
			}
			if t.Name == "" {
				continue
			}
			stillThere = true
			break
		}
		if !stillThere {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(250 * time.Millisecond):
		}
	}
	return fmt.Errorf("timed out waiting for topic deletion: %v", topics)
}

func uniqueNonEmpty(vals ...string) []string {
	seen := make(map[string]struct{}, len(vals))
	out := make([]string, 0, len(vals))
	for _, v := range vals {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return out
}

func intEnv(key string, def int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		return def
	}
	return n
}
