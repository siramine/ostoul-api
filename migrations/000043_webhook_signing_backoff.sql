-- +goose Up
-- Outbound webhook HMAC signing secret + delivery retry backoff schedule.

ALTER TABLE webhooks
    ADD COLUMN IF NOT EXISTS signing_secret TEXT NOT NULL DEFAULT '';

ALTER TABLE webhook_deliveries
    ADD COLUMN IF NOT EXISTS next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT now();

CREATE INDEX IF NOT EXISTS webhook_deliveries_claim_idx
    ON webhook_deliveries (status, next_attempt_at)
    WHERE status = 'pending';

-- +goose Down
DROP INDEX IF EXISTS webhook_deliveries_claim_idx;
ALTER TABLE webhook_deliveries DROP COLUMN IF EXISTS next_attempt_at;
ALTER TABLE webhooks DROP COLUMN IF EXISTS signing_secret;
