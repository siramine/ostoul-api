-- +goose Up
-- I11 NotifyOut: per-user outbound notification preferences.

ALTER TABLE users
    ADD COLUMN IF NOT EXISTS notify_email BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN IF NOT EXISTS notify_sms BOOLEAN NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE users
    DROP COLUMN IF EXISTS notify_sms,
    DROP COLUMN IF EXISTS notify_email;
