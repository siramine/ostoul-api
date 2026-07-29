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

const (
	DLQStatusPending   = "pending"
	DLQStatusReplayed  = "replayed"
	DLQStatusDiscarded = "discarded"
)

// DLQEntry is a row in event_dlq.
type DLQEntry struct {
	ID           string
	Payload      []byte
	Reason       string
	Attempts     int
	Status       string
	ConsumerName string
	CreatedAt    time.Time
	ResolvedAt   *time.Time
}

func (d *DLQStore) Put(ctx context.Context, evt eventbus.Envelope, reason error, attempts int) error {
	return d.PutWithConsumer(ctx, evt, reason, attempts, "")
}

func (d *DLQStore) PutWithConsumer(ctx context.Context, evt eventbus.Envelope, reason error, attempts int, consumer string) error {
	b, err := json.Marshal(evt)
	if err != nil {
		return err
	}
	msg := ""
	if reason != nil {
		msg = reason.Error()
	}
	_, err = d.Pool.Exec(ctx, `
		INSERT INTO event_dlq (id, payload, reason, attempts, status, consumer_name)
		VALUES ($1, $2, $3, $4, $5, $6)`,
		ids.New("dlq"), b, msg, attempts, DLQStatusPending, consumer)
	return err
}

func (d *DLQStore) List(ctx context.Context, status string, limit int) ([]DLQEntry, error) {
	if limit <= 0 {
		limit = 50
	}
	var rows pgx.Rows
	var err error
	if status == "" || status == "all" {
		rows, err = d.Pool.Query(ctx, `
			SELECT id, payload, reason, attempts, COALESCE(status,'pending'), COALESCE(consumer_name,''), created_at, resolved_at
			FROM event_dlq ORDER BY created_at DESC LIMIT $1`, limit)
	} else {
		rows, err = d.Pool.Query(ctx, `
			SELECT id, payload, reason, attempts, COALESCE(status,'pending'), COALESCE(consumer_name,''), created_at, resolved_at
			FROM event_dlq WHERE status=$1 ORDER BY created_at DESC LIMIT $2`, status, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DLQEntry
	for rows.Next() {
		var e DLQEntry
		if err := rows.Scan(&e.ID, &e.Payload, &e.Reason, &e.Attempts, &e.Status, &e.ConsumerName, &e.CreatedAt, &e.ResolvedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (d *DLQStore) Get(ctx context.Context, id string) (DLQEntry, error) {
	var e DLQEntry
	err := d.Pool.QueryRow(ctx, `
		SELECT id, payload, reason, attempts, COALESCE(status,'pending'), COALESCE(consumer_name,''), created_at, resolved_at
		FROM event_dlq WHERE id=$1`, id).
		Scan(&e.ID, &e.Payload, &e.Reason, &e.Attempts, &e.Status, &e.ConsumerName, &e.CreatedAt, &e.ResolvedAt)
	return e, err
}

// Discard marks a pending DLQ row as discarded.
func (d *DLQStore) Discard(ctx context.Context, id string) error {
	tag, err := d.Pool.Exec(ctx, `
		UPDATE event_dlq SET status=$2, resolved_at=now()
		WHERE id=$1 AND status=$3`, id, DLQStatusDiscarded, DLQStatusPending)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errDLQNotPending
	}
	return nil
}

// Replay re-inserts the envelope into event_outbox, clears matching processed_events,
// and marks the DLQ row replayed.
func (d *DLQStore) Replay(ctx context.Context, id string) error {
	tx, err := d.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var e DLQEntry
	err = tx.QueryRow(ctx, `
		SELECT id, payload, reason, attempts, COALESCE(status,'pending'), COALESCE(consumer_name,''), created_at, resolved_at
		FROM event_dlq WHERE id=$1 FOR UPDATE`, id).
		Scan(&e.ID, &e.Payload, &e.Reason, &e.Attempts, &e.Status, &e.ConsumerName, &e.CreatedAt, &e.ResolvedAt)
	if err != nil {
		return err
	}
	if e.Status != DLQStatusPending {
		return errDLQNotPending
	}

	var evt eventbus.Envelope
	if err := json.Unmarshal(e.Payload, &evt); err != nil {
		return err
	}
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
	topic := string(evt.Type)
	if topic == "" {
		topic = "unknown"
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO event_outbox (id, topic, payload, created_at)
		VALUES ($1, $2, $3, now())
		ON CONFLICT (id) DO UPDATE SET published_at = NULL, payload = EXCLUDED.payload, topic = EXCLUDED.topic`,
		evt.ID, topic, b); err != nil {
		return err
	}
	if evt.IdempotencyKey != "" {
		if e.ConsumerName != "" {
			_, _ = tx.Exec(ctx, `
				DELETE FROM processed_events WHERE consumer_name=$1 AND idempotency_key=$2`,
				e.ConsumerName, evt.IdempotencyKey)
		} else {
			_, _ = tx.Exec(ctx, `
				DELETE FROM processed_events WHERE idempotency_key=$1`, evt.IdempotencyKey)
		}
	}
	tag, err := tx.Exec(ctx, `
		UPDATE event_dlq SET status=$2, resolved_at=now() WHERE id=$1 AND status=$3`,
		id, DLQStatusReplayed, DLQStatusPending)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errDLQNotPending
	}
	return tx.Commit(ctx)
}

var errDLQNotPending = &dlqNotPendingError{}

type dlqNotPendingError struct{}

func (e *dlqNotPendingError) Error() string { return "dlq entry not pending" }

// IsDLQNotPending reports whether err is a not-pending DLQ state error.
func IsDLQNotPending(err error) bool {
	return err == errDLQNotPending
}
