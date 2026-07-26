package outbox

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/eventbus"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

// Writer inserts outbox rows inside an existing transaction.
type Writer struct{}

func (Writer) Insert(ctx context.Context, tx pgx.Tx, evt eventbus.Envelope) error {
	if evt.ID == "" {
		evt.ID = ids.New("evt")
	}
	if evt.OccurredAt.IsZero() {
		evt.OccurredAt = time.Now().UTC()
	}
	b, err := json.Marshal(evt)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO event_outbox (id, topic, payload, created_at)
		VALUES ($1, $2, $3, now())
		ON CONFLICT (id) DO NOTHING`,
		evt.ID, string(evt.Type), b)
	return err
}

// Store reads/marks outbox rows for the relay.
type Store struct {
	Pool *pgxpool.Pool
}

type Row struct {
	ID      string
	Topic   string
	Payload []byte
}

func (s *Store) ClaimBatch(ctx context.Context, limit int) ([]Row, error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	rows, err := tx.Query(ctx, `
		SELECT id, topic, payload
		FROM event_outbox
		WHERE published_at IS NULL
		ORDER BY created_at
		FOR UPDATE SKIP LOCKED
		LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Row
	for rows.Next() {
		var r Row
		if err := rows.Scan(&r.ID, &r.Topic, &r.Payload); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Store) MarkPublished(ctx context.Context, id string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE event_outbox SET published_at = now() WHERE id = $1`, id)
	return err
}

// Idempotency marks an event as processed for a consumer. Returns false if already seen.
func ClaimIdempotency(ctx context.Context, pool *pgxpool.Pool, consumer, key string) (bool, error) {
	if key == "" {
		return true, nil
	}
	tag, err := pool.Exec(ctx, `
		INSERT INTO processed_events (consumer_name, idempotency_key)
		VALUES ($1, $2)
		ON CONFLICT DO NOTHING`, consumer, key)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// DLQStore implements eventbus.DeadLetterStore.
type DLQStore struct {
	Pool *pgxpool.Pool
}

func (d *DLQStore) Put(ctx context.Context, evt eventbus.Envelope, reason error, attempts int) error {
	b, err := json.Marshal(evt)
	if err != nil {
		return err
	}
	msg := ""
	if reason != nil {
		msg = reason.Error()
	}
	_, err = d.Pool.Exec(ctx, `
		INSERT INTO event_dlq (id, payload, reason, attempts)
		VALUES ($1, $2, $3, $4)`, ids.New("dlq"), b, msg, attempts)
	return err
}
