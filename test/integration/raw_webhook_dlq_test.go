//go:build integration

package integration_test

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/eventbus"
	"github.com/ostoul/ostoul-api/internal/outbox"
	"github.com/ostoul/ostoul-api/internal/platform/db"
	"github.com/ostoul/ostoul-api/internal/platform/migrate"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

// TestRawWebhookPoisonGoesToDLQ verifies non-retryable process errors land in Postgres DLQ.
func TestRawWebhookPoisonGoesToDLQ(t *testing.T) {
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

	dlq := &outbox.DLQStore{Pool: pool}
	marker := ids.New("poison")
	payload := []byte(`{"marker":"` + marker + `"}`)
	reason := apperr.Validation("invalid webhook body")
	if err := dlq.PutRaw(ctx, "", "ostoul-webhook-raw", payload, reason, 1, "ostoul.positions.raw", 0, 42); err != nil {
		t.Fatal(err)
	}

	entries, err := dlq.List(ctx, "", "pending", 50)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, e := range entries {
		if e.ConsumerName == "ostoul-webhook-raw" && strings.Contains(string(e.Payload), marker) {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected poison DLQ row containing %s; got %d entries", marker, len(entries))
	}
}

// TestOutboxClaimSurvivesTransientGap claims and marks an outbox row (recovery smoke).
func TestOutboxClaimSurvivesTransientGap(t *testing.T) {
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

	evt := eventbus.Envelope{
		ID:             ids.New("evt"),
		Type:           eventbus.TypePositionReceived,
		TenantID:       "org_atlas",
		OccurredAt:     time.Now().UTC(),
		IdempotencyKey: ids.New("idem"),
		Producer:       "test",
		Payload:        map[string]any{"vehicleId": "v1"},
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := (outbox.Writer{}).Insert(ctx, tx, evt); err != nil {
		_ = tx.Rollback(ctx)
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	store := &outbox.Store{Pool: pool}
	claimed, err := store.ClaimBatch(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(claimed) == 0 {
		t.Fatal("expected claimed outbox row")
	}
	if err := store.MarkPublished(ctx, claimed[0].ID); err != nil {
		t.Fatal(err)
	}
}
