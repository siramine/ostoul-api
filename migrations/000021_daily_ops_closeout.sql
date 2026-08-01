-- +goose Up
-- Daily ops close-out: unique POD per stop, arrive_suggested flag, fuel variance tip.

CREATE UNIQUE INDEX IF NOT EXISTS job_pods_stop_uidx
    ON job_pods (tenant_id, stop_id);

ALTER TABLE job_stops
    ADD COLUMN IF NOT EXISTS arrive_suggested BOOLEAN NOT NULL DEFAULT false;

ALTER TABLE fuel_logs
    ADD COLUMN IF NOT EXISTS variance_l DOUBLE PRECISION,
    ADD COLUMN IF NOT EXISTS variance_tip TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE fuel_logs DROP COLUMN IF EXISTS variance_tip;
ALTER TABLE fuel_logs DROP COLUMN IF EXISTS variance_l;
ALTER TABLE job_stops DROP COLUMN IF EXISTS arrive_suggested;
DROP INDEX IF EXISTS job_pods_stop_uidx;
