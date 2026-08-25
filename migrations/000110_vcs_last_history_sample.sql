-- +goose Up
-- TSO S5: last history sample on VCS for significant-change gate (live VCS still every fix).

ALTER TABLE vehicle_current_state
    ADD COLUMN IF NOT EXISTS last_history_sample_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS last_history_lat DOUBLE PRECISION,
    ADD COLUMN IF NOT EXISTS last_history_lng DOUBLE PRECISION,
    ADD COLUMN IF NOT EXISTS last_history_speed_kmh REAL,
    ADD COLUMN IF NOT EXISTS last_history_ignition BOOLEAN,
    ADD COLUMN IF NOT EXISTS last_history_attrs JSONB NOT NULL DEFAULT '{}'::jsonb;

-- +goose Down
ALTER TABLE vehicle_current_state
    DROP COLUMN IF EXISTS last_history_attrs,
    DROP COLUMN IF EXISTS last_history_ignition,
    DROP COLUMN IF EXISTS last_history_speed_kmh,
    DROP COLUMN IF EXISTS last_history_lng,
    DROP COLUMN IF EXISTS last_history_lat,
    DROP COLUMN IF EXISTS last_history_sample_at;
