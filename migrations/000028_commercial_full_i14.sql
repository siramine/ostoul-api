-- +goose Up
-- I14 CommercialFull: Stripe subscription metadata + GDPR export artifacts.

ALTER TABLE subscriptions
    ADD COLUMN IF NOT EXISTS provider TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS provider_customer_id TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS provider_subscription_id TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS current_period_end TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS cancel_at_period_end BOOLEAN NOT NULL DEFAULT false;

CREATE INDEX IF NOT EXISTS subscriptions_provider_customer_idx
    ON subscriptions (provider_customer_id)
    WHERE provider_customer_id <> '';

CREATE INDEX IF NOT EXISTS subscriptions_provider_sub_idx
    ON subscriptions (provider_subscription_id)
    WHERE provider_subscription_id <> '';

ALTER TABLE gdpr_requests
    ADD COLUMN IF NOT EXISTS artifact_key TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS artifact_content_type TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS artifact_file_name TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE gdpr_requests
    DROP COLUMN IF EXISTS artifact_file_name,
    DROP COLUMN IF EXISTS artifact_content_type,
    DROP COLUMN IF EXISTS artifact_key;
DROP INDEX IF EXISTS subscriptions_provider_sub_idx;
DROP INDEX IF EXISTS subscriptions_provider_customer_idx;
ALTER TABLE subscriptions
    DROP COLUMN IF EXISTS cancel_at_period_end,
    DROP COLUMN IF EXISTS current_period_end,
    DROP COLUMN IF EXISTS provider_subscription_id,
    DROP COLUMN IF EXISTS provider_customer_id,
    DROP COLUMN IF EXISTS provider;
