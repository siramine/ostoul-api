-- +goose Up
CREATE TABLE IF NOT EXISTS trips (
    id          TEXT PRIMARY KEY,
    tenant_id   TEXT NOT NULL,
    vehicle_id  TEXT NOT NULL,
    driver_id   TEXT NOT NULL DEFAULT '',
    status      TEXT NOT NULL DEFAULT 'active',
    started_at  TIMESTAMPTZ NOT NULL,
    ended_at    TIMESTAMPTZ,
    distance_km DOUBLE PRECISION NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS trips_tenant_idx ON trips(tenant_id);
CREATE INDEX IF NOT EXISTS trips_active_idx ON trips(tenant_id, vehicle_id) WHERE status = 'active';

CREATE TABLE IF NOT EXISTS geofences (
    id         TEXT PRIMARY KEY,
    tenant_id  TEXT NOT NULL,
    name       TEXT NOT NULL,
    shape      TEXT NOT NULL,
    active     BOOLEAN NOT NULL DEFAULT true,
    center_lat DOUBLE PRECISION,
    center_lng DOUBLE PRECISION,
    radius_m   DOUBLE PRECISION,
    ring       JSONB NOT NULL DEFAULT '[]'::jsonb
);
CREATE INDEX IF NOT EXISTS geofences_tenant_idx ON geofences(tenant_id);

CREATE TABLE IF NOT EXISTS geofence_events (
    id          TEXT PRIMARY KEY,
    tenant_id   TEXT NOT NULL,
    geofence_id TEXT NOT NULL,
    vehicle_id  TEXT NOT NULL,
    event_type  TEXT NOT NULL,
    occurred_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS alert_rules (
    id         TEXT PRIMARY KEY,
    tenant_id  TEXT NOT NULL,
    name       TEXT NOT NULL,
    rule_type  TEXT NOT NULL DEFAULT 'overspeed',
    threshold  DOUBLE PRECISION NOT NULL DEFAULT 120,
    active     BOOLEAN NOT NULL DEFAULT true
);

CREATE TABLE IF NOT EXISTS traccar_webhook_audit (
    id          TEXT PRIMARY KEY,
    received_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    status      TEXT NOT NULL,
    body        JSONB NOT NULL,
    error       TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS vehicle_geofence_state (
    tenant_id   TEXT NOT NULL,
    vehicle_id  TEXT NOT NULL,
    geofence_id TEXT NOT NULL,
    inside      BOOLEAN NOT NULL DEFAULT false,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, vehicle_id, geofence_id)
);

-- +goose Down
DROP TABLE IF EXISTS vehicle_geofence_state;
DROP TABLE IF EXISTS traccar_webhook_audit;
DROP TABLE IF EXISTS alert_rules;
DROP TABLE IF EXISTS geofence_events;
DROP TABLE IF EXISTS geofences;
DROP TABLE IF EXISTS trips;
