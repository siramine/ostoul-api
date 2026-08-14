-- +goose Up
-- O13 CC0: shared sensor channels on vehicle_current_state (temp, humidity, door, engine hours).

ALTER TABLE vehicle_current_state
    ADD COLUMN IF NOT EXISTS temp_c REAL,
    ADD COLUMN IF NOT EXISTS temp_updated_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS humidity_pct REAL,
    ADD COLUMN IF NOT EXISTS humidity_updated_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS door_open BOOLEAN,
    ADD COLUMN IF NOT EXISTS door_open_updated_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS engine_hours REAL,
    ADD COLUMN IF NOT EXISTS engine_hours_updated_at TIMESTAMPTZ;

-- +goose Down
ALTER TABLE vehicle_current_state
    DROP COLUMN IF EXISTS engine_hours_updated_at,
    DROP COLUMN IF EXISTS engine_hours,
    DROP COLUMN IF EXISTS door_open_updated_at,
    DROP COLUMN IF EXISTS door_open,
    DROP COLUMN IF EXISTS humidity_updated_at,
    DROP COLUMN IF EXISTS humidity_pct,
    DROP COLUMN IF EXISTS temp_updated_at,
    DROP COLUMN IF EXISTS temp_c;
