-- +goose Up
-- IPC W7: normalize fuel probe level onto vehicle_current_state.

ALTER TABLE vehicle_current_state
    ADD COLUMN IF NOT EXISTS fuel_level_pct REAL,
    ADD COLUMN IF NOT EXISTS fuel_level_updated_at TIMESTAMPTZ;

-- +goose Down
ALTER TABLE vehicle_current_state
    DROP COLUMN IF EXISTS fuel_level_updated_at,
    DROP COLUMN IF EXISTS fuel_level_pct;
