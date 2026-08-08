package outbox

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/eventbus"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

// Writer inserts outbox rows inside an existing transaction.
type Writer struct{}

func (Writer) Insert(ctx context.Context, tx pgx.Tx, evt eventbus.Envelope) error {
	return (Writer{}).InsertBatch(ctx, tx, []eventbus.Envelope{evt})
}

// InsertBatch inserts many outbox rows in one statement (ON CONFLICT DO NOTHING).
func (Writer) InsertBatch(ctx context.Context, tx pgx.Tx, events []eventbus.Envelope) error {
	if len(events) == 0 {
		return nil
	}
	idsArr := make([]string, len(events))
	topics := make([]string, len(events))
	payloads := make([][]byte, len(events))
	tenants := make([]string, len(events))
	for i := range events {
		evt := events[i]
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
		idsArr[i] = evt.ID
		topics[i] = string(evt.Type)
		payloads[i] = b
		tenants[i] = evt.TenantID
	}
	payloadText := make([]string, len(payloads))
	for i, b := range payloads {
		payloadText[i] = string(b)
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO event_outbox (id, topic, payload, tenant_id, created_at)
		SELECT id, topic, payload::jsonb, tenant_id, now()
		FROM UNNEST($1::text[], $2::text[], $3::text[], $4::text[])
			AS t(id, topic, payload, tenant_id)
		ON CONFLICT (id) DO NOTHING`,
		idsArr, topics, payloadText, tenants)
	return err
}

// Store reads/marks outbox rows for the relay.
type Store struct {
	Pool *pgxpool.Pool
}

type Row struct {
	ID       string
	Topic    string
	Payload  []byte
	TenantID string
}

const claimLease = 5 * time.Minute

// ClaimBatch leases unpublished outbox rows so concurrent ingest processes do not
// double-publish. Leases expire after 5 minutes if MarkPublished never runs.
func (s *Store) ClaimBatch(ctx context.Context, limit int) ([]Row, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.Pool.Query(ctx, `
		UPDATE event_outbox SET claimed_at = now()
		WHERE id IN (
			SELECT id FROM event_outbox
			WHERE published_at IS NULL
			  AND (claimed_at IS NULL OR claimed_at < now() - ($2 * interval '1 second'))
			ORDER BY created_at
			FOR UPDATE SKIP LOCKED
			LIMIT $1
		)
		RETURNING id, topic, payload, COALESCE(tenant_id, '')`,
		limit, int64(claimLease.Seconds()))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Row
	for rows.Next() {
		var r Row
		if err := rows.Scan(&r.ID, &r.Topic, &r.Payload, &r.TenantID); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ReleaseClaim clears a lease so the row can be retried immediately after a publish failure.
func (s *Store) ReleaseClaim(ctx context.Context, id string) error {
	_, err := s.Pool.Exec(ctx, `
		UPDATE event_outbox SET claimed_at = NULL
		WHERE id = $1 AND published_at IS NULL`, id)
	return err
}

func (s *Store) MarkPublished(ctx context.Context, id string) error {
	_, err := s.Pool.Exec(ctx, `
		UPDATE event_outbox
		SET published_at = now(), claimed_at = NULL
		WHERE id = $1`, id)
	return err
}

// MarkPublishedBatch marks many outbox rows published in one statement.
func (s *Store) MarkPublishedBatch(ctx context.Context, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	_, err := s.Pool.Exec(ctx, `
		UPDATE event_outbox
		SET published_at = now(), claimed_at = NULL
		WHERE id = ANY($1)`, ids)
	return err
}

// ReleaseClaimBatch clears leases for many unpublished rows after a failed publish.
func (s *Store) ReleaseClaimBatch(ctx context.Context, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	_, err := s.Pool.Exec(ctx, `
		UPDATE event_outbox SET claimed_at = NULL
		WHERE id = ANY($1) AND published_at IS NULL`, ids)
	return err
}

// PendingCount returns unpublished outbox rows (including currently claimed).
func (s *Store) PendingCount(ctx context.Context) (int64, error) {
	var n int64
	err := s.Pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM event_outbox WHERE published_at IS NULL`).Scan(&n)
	return n, err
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
	TenantID     string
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
	return d.PutWithCoords(ctx, evt, reason, attempts, consumer, "", -1, -1)
}

// PutWithCoords stores a DLQ row with optional Kafka coordinates.
func (d *DLQStore) PutWithCoords(ctx context.Context, evt eventbus.Envelope, reason error, attempts int, consumer, topic string, partition int, offset int64) error {
	b, err := json.Marshal(evt)
	if err != nil {
		return err
	}
	msg := ""
	if reason != nil {
		msg = reason.Error()
	}
	_, err = d.Pool.Exec(ctx, `
		INSERT INTO event_dlq (
			id, tenant_id, payload, reason, attempts, status, consumer_name,
			kafka_topic, kafka_partition, kafka_offset
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		ids.New("dlq"), evt.TenantID, b, msg, attempts, DLQStatusPending, consumer,
		topic, partition, offset)
	return err
}

// PutRaw stores an undecodable Kafka payload in the Postgres DLQ.
func (d *DLQStore) PutRaw(ctx context.Context, tenantID, consumer string, payload []byte, reason error, attempts int, topic string, partition int, offset int64) error {
	msg := ""
	if reason != nil {
		msg = reason.Error()
	}
	wrap, err := json.Marshal(map[string]any{
		"type":    "poison.decode",
		"payload": map[string]any{"raw": string(payload)},
	})
	if err != nil {
		return err
	}
	_, err = d.Pool.Exec(ctx, `
		INSERT INTO event_dlq (
			id, tenant_id, payload, reason, attempts, status, consumer_name,
			kafka_topic, kafka_partition, kafka_offset
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		ids.New("dlq"), tenantID, wrap, msg, attempts, DLQStatusPending, consumer,
		topic, partition, offset)
	return err
}

// List returns DLQ rows. When tenantID is non-empty, results are scoped to that tenant.
func (d *DLQStore) List(ctx context.Context, tenantID, status string, limit int) ([]DLQEntry, error) {
	if limit <= 0 {
		limit = 50
	}
	var rows pgx.Rows
	var err error
	switch {
	case tenantID != "" && (status == "" || status == "all"):
		rows, err = d.Pool.Query(ctx, `
			SELECT id, COALESCE(tenant_id,''), payload, reason, attempts, COALESCE(status,'pending'), COALESCE(consumer_name,''), created_at, resolved_at
			FROM event_dlq WHERE tenant_id=$1 ORDER BY created_at DESC LIMIT $2`, tenantID, limit)
	case tenantID != "":
		rows, err = d.Pool.Query(ctx, `
			SELECT id, COALESCE(tenant_id,''), payload, reason, attempts, COALESCE(status,'pending'), COALESCE(consumer_name,''), created_at, resolved_at
			FROM event_dlq WHERE tenant_id=$1 AND status=$2 ORDER BY created_at DESC LIMIT $3`, tenantID, status, limit)
	case status == "" || status == "all":
		rows, err = d.Pool.Query(ctx, `
			SELECT id, COALESCE(tenant_id,''), payload, reason, attempts, COALESCE(status,'pending'), COALESCE(consumer_name,''), created_at, resolved_at
			FROM event_dlq ORDER BY created_at DESC LIMIT $1`, limit)
	default:
		rows, err = d.Pool.Query(ctx, `
			SELECT id, COALESCE(tenant_id,''), payload, reason, attempts, COALESCE(status,'pending'), COALESCE(consumer_name,''), created_at, resolved_at
			FROM event_dlq WHERE status=$1 ORDER BY created_at DESC LIMIT $2`, status, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DLQEntry
	for rows.Next() {
		var e DLQEntry
		if err := rows.Scan(&e.ID, &e.TenantID, &e.Payload, &e.Reason, &e.Attempts, &e.Status, &e.ConsumerName, &e.CreatedAt, &e.ResolvedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (d *DLQStore) Get(ctx context.Context, id string) (DLQEntry, error) {
	var e DLQEntry
	err := d.Pool.QueryRow(ctx, `
		SELECT id, COALESCE(tenant_id,''), payload, reason, attempts, COALESCE(status,'pending'), COALESCE(consumer_name,''), created_at, resolved_at
		FROM event_dlq WHERE id=$1`, id).
		Scan(&e.ID, &e.TenantID, &e.Payload, &e.Reason, &e.Attempts, &e.Status, &e.ConsumerName, &e.CreatedAt, &e.ResolvedAt)
	return e, err
}

// Discard marks a pending DLQ row as discarded. When tenantID is set, the row must match.
func (d *DLQStore) Discard(ctx context.Context, tenantID, id string) error {
	var tag interface{ RowsAffected() int64 }
	var err error
	if tenantID == "" {
		res, e := d.Pool.Exec(ctx, `
			UPDATE event_dlq SET status=$2, resolved_at=now()
			WHERE id=$1 AND status=$3`, id, DLQStatusDiscarded, DLQStatusPending)
		tag, err = res, e
	} else {
		res, e := d.Pool.Exec(ctx, `
			UPDATE event_dlq SET status=$3, resolved_at=now()
			WHERE id=$1 AND tenant_id=$2 AND status=$4`, id, tenantID, DLQStatusDiscarded, DLQStatusPending)
		tag, err = res, e
	}
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		if tenantID != "" {
			if _, getErr := d.getPendingForTenant(ctx, tenantID, id); getErr != nil {
				return getErr
			}
		}
		return errDLQNotPending
	}
	return nil
}

// Replay re-inserts the envelope into event_outbox, clears matching processed_events,
// and marks the DLQ row replayed. When tenantID is set, the row must match.
func (d *DLQStore) Replay(ctx context.Context, tenantID, id string) error {
	tx, err := d.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var e DLQEntry
	err = tx.QueryRow(ctx, `
		SELECT id, COALESCE(tenant_id,''), payload, reason, attempts, COALESCE(status,'pending'), COALESCE(consumer_name,''), created_at, resolved_at
		FROM event_dlq WHERE id=$1 FOR UPDATE`, id).
		Scan(&e.ID, &e.TenantID, &e.Payload, &e.Reason, &e.Attempts, &e.Status, &e.ConsumerName, &e.CreatedAt, &e.ResolvedAt)
	if err != nil {
		return err
	}
	if tenantID != "" && e.TenantID != tenantID {
		return apperr.NotFound("dlq entry")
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
	if evt.TenantID == "" {
		evt.TenantID = e.TenantID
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
		INSERT INTO event_outbox (id, topic, payload, tenant_id, created_at)
		VALUES ($1, $2, $3, $4, now())
		ON CONFLICT (id) DO UPDATE SET published_at = NULL, payload = EXCLUDED.payload, topic = EXCLUDED.topic, tenant_id = EXCLUDED.tenant_id`,
		evt.ID, topic, b, evt.TenantID); err != nil {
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

func (d *DLQStore) getPendingForTenant(ctx context.Context, tenantID, id string) (DLQEntry, error) {
	e, err := d.Get(ctx, id)
	if err != nil {
		return DLQEntry{}, apperr.NotFound("dlq entry")
	}
	if e.TenantID != tenantID {
		return DLQEntry{}, apperr.NotFound("dlq entry")
	}
	return e, nil
}

var errDLQNotPending = &dlqNotPendingError{}

type dlqNotPendingError struct{}

func (e *dlqNotPendingError) Error() string { return "dlq entry not pending" }

// IsDLQNotPending reports whether err is a not-pending DLQ state error.
func IsDLQNotPending(err error) bool {
	return err == errDLQNotPending
}
