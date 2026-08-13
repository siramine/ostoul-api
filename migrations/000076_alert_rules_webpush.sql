-- +goose Up
-- IPC W8: Web Push subscriptions + per-user webpush preference.

ALTER TABLE users
    ADD COLUMN IF NOT EXISTS notify_webpush BOOLEAN NOT NULL DEFAULT false;

CREATE TABLE IF NOT EXISTS web_push_subscriptions (
    id         TEXT PRIMARY KEY,
    tenant_id  TEXT NOT NULL REFERENCES tenants(id),
    user_id    TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    endpoint   TEXT NOT NULL,
    p256dh     TEXT NOT NULL,
    auth       TEXT NOT NULL,
    user_agent TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (endpoint)
);

CREATE INDEX IF NOT EXISTS web_push_subscriptions_user_idx
    ON web_push_subscriptions (tenant_id, user_id);

-- +goose Down
DROP INDEX IF EXISTS web_push_subscriptions_user_idx;
DROP TABLE IF EXISTS web_push_subscriptions;
ALTER TABLE users DROP COLUMN IF EXISTS notify_webpush;
