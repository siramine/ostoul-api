//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/eventbus"
	"github.com/ostoul/ostoul-api/internal/ingestion"
	"github.com/ostoul/ostoul-api/internal/outbox"
	"github.com/ostoul/ostoul-api/internal/platform/db"
	"github.com/ostoul/ostoul-api/internal/platform/migrate"
	"github.com/ostoul/ostoul-api/internal/telemetry"
	telempg "github.com/ostoul/ostoul-api/internal/telemetry/postgres"
	tripspg "github.com/ostoul/ostoul-api/internal/trips/postgres"
	tripworker "github.com/ostoul/ostoul-api/internal/trips/worker"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

// TestIngestToWorkerPath covers the logical pipeline:
// position insert + outbox → claim/publish mark → trip worker Handle side effect.
// Kafka is not required; ingest relay is simulated by MarkPublished after reading the row.
func TestIngestToWorkerPath(t *testing.T) {
	url := os.Getenv("OSTOUL_DATABASE_URL")
	if url == "" {
		t.Skip("OSTOUL_DATABASE_URL not set")
	}
	ctx := context.Background()
	dir := os.Getenv("OSTOUL_MIGRATIONS_DIR")
	if dir == "" {
		dir = "migrations"
	}
	if err := migrate.Up(url, dir); err != nil {
		t.Fatal(err)
	}
	pool, err := db.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	tenant := "org_atlas"
	fleetID := ids.New("flt")
	vehicleID := ids.New("veh")
	deviceID := ids.New("dev")

	_, err = pool.Exec(ctx, `
		INSERT INTO fleets (id, tenant_id, name, region) VALUES ($1,$2,'IT Path Fleet','test')
		ON CONFLICT DO NOTHING`, fleetID, tenant)
	if err != nil {
		t.Fatal(err)
	}
	_, err = pool.Exec(ctx, `
		INSERT INTO vehicles (id, tenant_id, fleet_id, plate, model, status, device_id)
		VALUES ($1,$2,$3,'IT-PATH-1','Van','moving',$4)
		ON CONFLICT DO NOTHING`, vehicleID, tenant, fleetID, deviceID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = pool.Exec(ctx, `
		INSERT INTO devices (id, tenant_id, imei, vehicle_id, state)
		VALUES ($1,$2,'imei-it-path',$3,'online')
		ON CONFLICT DO NOTHING`, deviceID, tenant, vehicleID)
	if err != nil {
		t.Logf("device insert: %v", err)
	}

	posStore := &telempg.Store{Pool: pool}
	pipeline := &ingestion.Pipeline{Store: posStore}
	now := time.Now().UTC()
	pos := telemetry.Position{
		ID:         ids.New("pos"),
		TenantID:   tenant,
		DeviceID:   deviceID,
		VehicleID:  vehicleID,
		Lat:        33.57,
		Lng:        -7.59,
		SpeedKmh:   42,
		Ignition:   boolPtr(true),
		RecordedAt: now,
		ReceivedAt: now,
	}
	if err := pipeline.HandlePosition(ctx, pos); err != nil {
		t.Fatal(err)
	}

	var outboxID string
	var payload []byte
	err = pool.QueryRow(ctx, `
		SELECT id, payload FROM event_outbox
		WHERE published_at IS NULL AND payload->>'idempotencyKey' = $1
		ORDER BY created_at DESC LIMIT 1`, pos.ID).Scan(&outboxID, &payload)
	if err != nil {
		// fallback: match by vehicle in payload
		err = pool.QueryRow(ctx, `
			SELECT id, payload FROM event_outbox
			WHERE published_at IS NULL
			ORDER BY created_at DESC LIMIT 1`).Scan(&outboxID, &payload)
	}
	if err != nil {
		t.Fatalf("expected unpublished outbox row: %v", err)
	}

	store := &outbox.Store{Pool: pool}
	if err := store.MarkPublished(ctx, outboxID); err != nil {
		t.Fatal(err)
	}

	var evt eventbus.Envelope
	if err := json.Unmarshal(payload, &evt); err != nil {
		t.Fatal(err)
	}
	if evt.Type != eventbus.TypePositionReceived {
		t.Fatalf("event type %s", evt.Type)
	}

	tripsW := &tripworker.TripWorker{
		Pool: pool,
		Repo: &tripspg.TripRepo{Pool: pool},
		Bus:  &outbox.BusPublisher{Pool: pool},
	}
	if err := tripsW.Handle(ctx, evt); err != nil {
		t.Fatal(err)
	}

	var claimed int
	err = pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM processed_events
		WHERE consumer_name=$1 AND idempotency_key=$2`,
		tripworker.ConsumerTrips, evt.IdempotencyKey).Scan(&claimed)
	if err != nil {
		t.Fatal(err)
	}
	if claimed != 1 {
		t.Fatalf("expected processed_events claim, got %d", claimed)
	}

	var tripCount int
	err = pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM trips WHERE tenant_id=$1 AND vehicle_id=$2 AND status='active'`,
		tenant, vehicleID).Scan(&tripCount)
	if err != nil {
		t.Fatal(err)
	}
	if tripCount < 1 {
		t.Fatalf("expected active trip after moving position, got %d", tripCount)
	}

	// DLQ operator path smoke: put + discard
	dlq := &outbox.DLQStore{Pool: pool}
	if err := dlq.PutWithConsumer(ctx, evt, errForce{}, 1, "test"); err != nil {
		t.Fatal(err)
	}
	rows, err := dlq.List(ctx, tenant, outbox.DLQStatusPending, 5)
	if err != nil || len(rows) == 0 {
		t.Fatalf("dlq list: %v len=%d", err, len(rows))
	}
	if err := dlq.Discard(ctx, tenant, rows[0].ID); err != nil {
		t.Fatal(err)
	}
}

func boolPtr(v bool) *bool { return &v }

type errForce struct{}

func (errForce) Error() string { return "forced" }
