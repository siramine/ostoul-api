-- +goose Up
-- Fleet Reliability Center: optional device diagnostic signals + event timeline.

ALTER TABLE vehicle_current_state
    ADD COLUMN IF NOT EXISTS ext_power BOOLEAN,
    ADD COLUMN IF NOT EXISTS battery_pct REAL,
    ADD COLUMN IF NOT EXISTS gsm_signal REAL,
    ADD COLUMN IF NOT EXISTS satellites INTEGER,
    ADD COLUMN IF NOT EXISTS gps_accuracy_m REAL,
    ADD COLUMN IF NOT EXISTS diag_updated_at TIMESTAMPTZ;

ALTER TABLE devices
    ADD COLUMN IF NOT EXISTS expected_interval_sec INTEGER,
    ADD COLUMN IF NOT EXISTS last_config_at TIMESTAMPTZ;

CREATE TABLE IF NOT EXISTS device_diagnostic_events (
    id         TEXT PRIMARY KEY,
    tenant_id  TEXT NOT NULL REFERENCES tenants (id),
    device_id  TEXT NOT NULL DEFAULT '',
    vehicle_id TEXT NOT NULL DEFAULT '',
    at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    kind       TEXT NOT NULL,
    summary    TEXT NOT NULL DEFAULT '',
    attrs      JSONB NOT NULL DEFAULT '{}'
);

CREATE INDEX IF NOT EXISTS device_diagnostic_events_tenant_device_at_idx
    ON device_diagnostic_events (tenant_id, device_id, at DESC);

CREATE INDEX IF NOT EXISTS device_diagnostic_events_tenant_vehicle_at_idx
    ON device_diagnostic_events (tenant_id, vehicle_id, at DESC);

-- +goose Down
DROP INDEX IF EXISTS device_diagnostic_events_tenant_vehicle_at_idx;
DROP INDEX IF EXISTS device_diagnostic_events_tenant_device_at_idx;
DROP TABLE IF EXISTS device_diagnostic_events;

ALTER TABLE devices
    DROP COLUMN IF EXISTS last_config_at,
    DROP COLUMN IF EXISTS expected_interval_sec;

ALTER TABLE vehicle_current_state
    DROP COLUMN IF EXISTS diag_updated_at,
    DROP COLUMN IF EXISTS gps_accuracy_m,
    DROP COLUMN IF EXISTS satellites,
    DROP COLUMN IF EXISTS gsm_signal,
    DROP COLUMN IF EXISTS battery_pct,
    DROP COLUMN IF EXISTS ext_power;
