-- +goose Up
-- Fuel variance tip columns (added after 000021 was already applied in some envs).

ALTER TABLE fuel_logs
    ADD COLUMN IF NOT EXISTS variance_l DOUBLE PRECISION,
    ADD COLUMN IF NOT EXISTS variance_tip TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE fuel_logs DROP COLUMN IF EXISTS variance_tip;
ALTER TABLE fuel_logs DROP COLUMN IF EXISTS variance_l;
