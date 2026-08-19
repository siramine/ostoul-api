package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/webhooks"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

type DeliveryRepo struct {
	Pool *pgxpool.Pool
}

func (r *DeliveryRepo) ClaimPending(ctx context.Context, limit int) ([]webhooks.PendingClaim, error) {
	if limit <= 0 {
		limit = 20
	}
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	rows, err := tx.Query(ctx, `
		SELECT d.id, d.tenant_id, d.webhook_id, d.event_type, d.payload, d.status, d.attempts, d.created_at,
		       COALESCE(w.endpoint, ''), COALESCE(w.signing_secret, '')
		FROM webhook_deliveries d
		JOIN webhooks w ON w.id = d.webhook_id
		WHERE d.status = 'pending' AND d.next_attempt_at <= now()
		ORDER BY d.next_attempt_at, d.created_at
		FOR UPDATE OF d SKIP LOCKED
		LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []webhooks.PendingClaim
	var ids []string
	for rows.Next() {
		var c webhooks.PendingClaim
		if err := rows.Scan(
			&c.ID, &c.TenantID, &c.WebhookID, &c.Event, &c.Payload, &c.Status, &c.Attempts, &c.CreatedAt,
			&c.Endpoint, &c.SigningSecret,
		); err != nil {
			return nil, err
		}
		out = append(out, c)
		ids = append(ids, c.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return nil, tx.Commit(ctx)
	}
	// Mark in-flight so concurrent pollers skip; final status set in MarkResult.
	_, err = tx.Exec(ctx, `
		UPDATE webhook_deliveries
		SET status = 'delivering', attempts = attempts + 1
		WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return out, nil
}

func (r *DeliveryRepo) MarkResult(ctx context.Context, id, status string, httpStatus int, lastErr string, nextAttemptAt time.Time) error {
	_, err := r.Pool.Exec(ctx, `
		UPDATE webhook_deliveries
		SET status = $2,
		    http_status = $3,
		    last_error = $4,
		    delivered_at = CASE WHEN $2 = 'success' THEN now() ELSE delivered_at END,
		    next_attempt_at = CASE
		      WHEN $2 = 'pending' AND $5::timestamptz IS NOT NULL THEN $5::timestamptz
		      WHEN $2 = 'pending' THEN now()
		      ELSE next_attempt_at
		    END
		WHERE id = $1`, id, status, httpStatus, lastErr, nullableTime(nextAttemptAt))
	return err
}

func nullableTime(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

func (r *DeliveryRepo) BumpWebhookStats(ctx context.Context, webhookID string, success bool) error {
	_, err := r.Pool.Exec(ctx, `
		UPDATE webhooks SET
			deliveries = deliveries + 1,
			last_delivery = $2,
			success_rate = CASE
				WHEN deliveries <= 0 THEN CASE WHEN $3 THEN 100 ELSE 0 END
				ELSE ROUND(
					((success_rate * deliveries / 100.0) + CASE WHEN $3 THEN 1 ELSE 0 END)
					/ (deliveries + 1) * 100.0
				, 1)
			END
		WHERE id = $1`,
		webhookID, time.Now().UTC().Format(time.RFC3339), success)
	return err
}

func (r *DeliveryRepo) ListByWebhook(ctx context.Context, tenantID, webhookID string, limit int) ([]webhooks.Delivery, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := r.Pool.Query(ctx, `
		SELECT id, tenant_id, webhook_id, event_type, status, http_status, attempts,
		       COALESCE(last_error, ''), created_at, delivered_at
		FROM webhook_deliveries
		WHERE tenant_id = $1 AND webhook_id = $2
		ORDER BY created_at DESC
		LIMIT $3`, tenantID, webhookID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []webhooks.Delivery
	for rows.Next() {
		var d webhooks.Delivery
		var httpStatus *int
		var deliveredAt *time.Time
		if err := rows.Scan(
			&d.ID, &d.TenantID, &d.WebhookID, &d.Event, &d.Status, &httpStatus, &d.Attempts,
			&d.LastError, &d.CreatedAt, &deliveredAt,
		); err != nil {
			return nil, err
		}
		d.HTTPStatus = httpStatus
		d.DeliveredAt = deliveredAt
		if deliveredAt != nil {
			d.AttemptedAt = deliveredAt.UTC().Format(time.RFC3339)
		} else {
			d.AttemptedAt = d.CreatedAt.UTC().Format(time.RFC3339)
		}
		// Map internal delivering → pending for API consumers.
		if d.Status == "delivering" {
			d.Status = "pending"
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (r *DeliveryRepo) GetDelivery(ctx context.Context, tenantID, webhookID, deliveryID string) (webhooks.Delivery, error) {
	row := r.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, webhook_id, event_type, status, http_status, attempts,
		       COALESCE(last_error, ''), created_at, delivered_at
		FROM webhook_deliveries
		WHERE tenant_id = $1 AND webhook_id = $2 AND id = $3`,
		tenantID, webhookID, deliveryID)
	return scanDelivery(row)
}

func (r *DeliveryRepo) RetryDelivery(ctx context.Context, tenantID, webhookID, deliveryID string) (webhooks.Delivery, error) {
	tag, err := r.Pool.Exec(ctx, `
		UPDATE webhook_deliveries
		SET status = 'pending',
		    attempts = 0,
		    http_status = NULL,
		    last_error = '',
		    next_attempt_at = now(),
		    delivered_at = NULL
		WHERE tenant_id = $1 AND webhook_id = $2 AND id = $3 AND status = 'failed'`,
		tenantID, webhookID, deliveryID)
	if err != nil {
		return webhooks.Delivery{}, err
	}
	if tag.RowsAffected() == 0 {
		if _, getErr := r.GetDelivery(ctx, tenantID, webhookID, deliveryID); getErr != nil {
			return webhooks.Delivery{}, getErr
		}
		return webhooks.Delivery{}, apperr.Conflict("delivery is not failed")
	}
	return r.GetDelivery(ctx, tenantID, webhookID, deliveryID)
}

func (r *DeliveryRepo) ListRecentFailed(ctx context.Context, tenantID string, limit int) ([]webhooks.Delivery, error) {
	if limit <= 0 {
		limit = 20
	}
	rows, err := r.Pool.Query(ctx, `
		SELECT id, tenant_id, webhook_id, event_type, status, http_status, attempts,
		       COALESCE(last_error, ''), created_at, delivered_at
		FROM webhook_deliveries
		WHERE tenant_id = $1 AND status = 'failed'
		ORDER BY COALESCE(delivered_at, created_at) DESC
		LIMIT $2`, tenantID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanDeliveries(rows)
}

func (r *DeliveryRepo) CountRecentFailed(ctx context.Context, tenantID string, since time.Time) (int, error) {
	var n int
	err := r.Pool.QueryRow(ctx, `
		SELECT COUNT(*)::int
		FROM webhook_deliveries
		WHERE tenant_id = $1 AND status = 'failed'
		  AND COALESCE(delivered_at, created_at) >= $2`,
		tenantID, since).Scan(&n)
	return n, err
}

type deliveryScanner interface {
	Scan(dest ...any) error
}

func scanDelivery(row deliveryScanner) (webhooks.Delivery, error) {
	var d webhooks.Delivery
	var httpStatus *int
	var deliveredAt *time.Time
	if err := row.Scan(
		&d.ID, &d.TenantID, &d.WebhookID, &d.Event, &d.Status, &httpStatus, &d.Attempts,
		&d.LastError, &d.CreatedAt, &deliveredAt,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return webhooks.Delivery{}, apperr.NotFound("delivery")
		}
		return webhooks.Delivery{}, err
	}
	d.HTTPStatus = httpStatus
	d.DeliveredAt = deliveredAt
	if deliveredAt != nil {
		d.AttemptedAt = deliveredAt.UTC().Format(time.RFC3339)
	} else {
		d.AttemptedAt = d.CreatedAt.UTC().Format(time.RFC3339)
	}
	if d.Status == "delivering" {
		d.Status = "pending"
	}
	return d, nil
}

func scanDeliveries(rows interface {
	Next() bool
	Scan(dest ...any) error
	Err() error
	Close()
}) ([]webhooks.Delivery, error) {
	defer rows.Close()
	var out []webhooks.Delivery
	for rows.Next() {
		d, err := scanDelivery(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}
