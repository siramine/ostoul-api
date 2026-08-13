-- +goose Up
-- IPC W10: explicit trial period on subscriptions.

ALTER TABLE subscriptions
    ADD COLUMN IF NOT EXISTS trial_ends_at TIMESTAMPTZ;

-- +goose Down
ALTER TABLE subscriptions
    DROP COLUMN IF EXISTS trial_ends_at;
