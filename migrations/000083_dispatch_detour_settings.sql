-- +goose Up
CREATE TABLE IF NOT EXISTS dispatch_tenant_settings (
    tenant_id TEXT PRIMARY KEY REFERENCES tenants (id) ON DELETE CASCADE,
    detour_alert_enabled BOOLEAN NOT NULL DEFAULT false,
    detour_corridor_radius_m INTEGER NOT NULL DEFAULT 300,
    detour_min_minutes INTEGER NOT NULL DEFAULT 5,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Tracks continuous off-corridor dwell for route.deviated (T minutes).
CREATE TABLE IF NOT EXISTS dispatch_detour_off (
    tenant_id TEXT NOT NULL,
    job_id TEXT NOT NULL,
    vehicle_id TEXT NOT NULL,
    off_since TIMESTAMPTZ NOT NULL,
    last_distance_m DOUBLE PRECISION NOT NULL DEFAULT 0,
    PRIMARY KEY (tenant_id, job_id)
);

CREATE INDEX IF NOT EXISTS dispatch_detour_off_vehicle_idx
    ON dispatch_detour_off (tenant_id, vehicle_id);

-- +goose Down
DROP TABLE IF EXISTS dispatch_detour_off;
DROP TABLE IF EXISTS dispatch_tenant_settings;
