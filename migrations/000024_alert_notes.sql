-- +goose Up
-- I10 OpsPolish: persist dispatcher notes on alerts (replaces web localStorage).

ALTER TABLE alerts
    ADD COLUMN IF NOT EXISTS notes TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE alerts
    DROP COLUMN IF EXISTS notes;
