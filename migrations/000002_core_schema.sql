-- +goose Up
CREATE TABLE IF NOT EXISTS tenants (
    id          TEXT PRIMARY KEY,
    name        TEXT NOT NULL,
    plan        TEXT NOT NULL DEFAULT 'enterprise',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS users (
    id            TEXT PRIMARY KEY,
    email         TEXT NOT NULL UNIQUE,
    name          TEXT NOT NULL,
    password_hash TEXT NOT NULL DEFAULT '',
    mfa           BOOLEAN NOT NULL DEFAULT false,
    status        TEXT NOT NULL DEFAULT 'active',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS tenant_memberships (
    tenant_id TEXT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    user_id   TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role      TEXT NOT NULL DEFAULT 'Dispatcher',
    PRIMARY KEY (tenant_id, user_id)
);

CREATE TABLE IF NOT EXISTS fleets (
    id         TEXT PRIMARY KEY,
    tenant_id  TEXT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    name       TEXT NOT NULL,
    region     TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS fleets_tenant_idx ON fleets(tenant_id);

CREATE TABLE IF NOT EXISTS vehicles (
    id         TEXT PRIMARY KEY,
    tenant_id  TEXT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    fleet_id   TEXT NOT NULL DEFAULT '',
    plate      TEXT NOT NULL,
    model      TEXT NOT NULL DEFAULT '',
    status     TEXT NOT NULL DEFAULT 'offline',
    device_id  TEXT NOT NULL DEFAULT '',
    driver_id  TEXT NOT NULL DEFAULT '',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, plate)
);
CREATE INDEX IF NOT EXISTS vehicles_tenant_idx ON vehicles(tenant_id);

CREATE TABLE IF NOT EXISTS devices (
    id                TEXT PRIMARY KEY,
    tenant_id         TEXT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    imei              TEXT NOT NULL,
    serial            TEXT NOT NULL DEFAULT '',
    model             TEXT NOT NULL DEFAULT '',
    vehicle_id        TEXT NOT NULL DEFAULT '',
    state             TEXT NOT NULL DEFAULT 'unassigned',
    firmware          TEXT NOT NULL DEFAULT '',
    last_message_at   TIMESTAMPTZ,
    UNIQUE (tenant_id, imei)
);
CREATE INDEX IF NOT EXISTS devices_tenant_idx ON devices(tenant_id);

CREATE TABLE IF NOT EXISTS device_mappings (
    ostoul_device_id  TEXT NOT NULL,
    traccar_device_id TEXT NOT NULL,
    tenant_id         TEXT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    PRIMARY KEY (ostoul_device_id),
    UNIQUE (traccar_device_id)
);
CREATE INDEX IF NOT EXISTS device_mappings_tenant_idx ON device_mappings(tenant_id);

CREATE TABLE IF NOT EXISTS alerts (
    id          TEXT PRIMARY KEY,
    tenant_id   TEXT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    severity    TEXT NOT NULL,
    type        TEXT NOT NULL,
    vehicle_id  TEXT NOT NULL DEFAULT '',
    status      TEXT NOT NULL DEFAULT 'active',
    assigned_to TEXT NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS alerts_tenant_idx ON alerts(tenant_id);

CREATE TABLE IF NOT EXISTS positions (
    id          TEXT PRIMARY KEY,
    tenant_id   TEXT NOT NULL,
    device_id   TEXT NOT NULL,
    vehicle_id  TEXT NOT NULL DEFAULT '',
    lat         DOUBLE PRECISION NOT NULL,
    lng         DOUBLE PRECISION NOT NULL,
    speed_kmh   DOUBLE PRECISION NOT NULL DEFAULT 0,
    heading     DOUBLE PRECISION NOT NULL DEFAULT 0,
    altitude_m  DOUBLE PRECISION NOT NULL DEFAULT 0,
    ignition    BOOLEAN,
    recorded_at TIMESTAMPTZ NOT NULL,
    received_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    attributes  JSONB NOT NULL DEFAULT '{}'::jsonb
);
CREATE INDEX IF NOT EXISTS positions_tenant_recorded_idx ON positions(tenant_id, recorded_at DESC);
CREATE INDEX IF NOT EXISTS positions_vehicle_recorded_idx ON positions(tenant_id, vehicle_id, recorded_at DESC);

CREATE TABLE IF NOT EXISTS event_outbox (
    id           TEXT PRIMARY KEY,
    topic        TEXT NOT NULL,
    payload      JSONB NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    published_at TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS event_outbox_unpublished_idx ON event_outbox(created_at) WHERE published_at IS NULL;

CREATE TABLE IF NOT EXISTS processed_events (
    consumer_name    TEXT NOT NULL,
    idempotency_key  TEXT NOT NULL,
    processed_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (consumer_name, idempotency_key)
);

CREATE TABLE IF NOT EXISTS event_dlq (
    id          TEXT PRIMARY KEY,
    payload     JSONB NOT NULL,
    reason      TEXT NOT NULL,
    attempts    INT NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE IF EXISTS event_dlq;
DROP TABLE IF EXISTS processed_events;
DROP TABLE IF EXISTS event_outbox;
DROP TABLE IF EXISTS positions;
DROP TABLE IF EXISTS alerts;
DROP TABLE IF EXISTS device_mappings;
DROP TABLE IF EXISTS devices;
DROP TABLE IF EXISTS vehicles;
DROP TABLE IF EXISTS fleets;
DROP TABLE IF EXISTS tenant_memberships;
DROP TABLE IF EXISTS users;
DROP TABLE IF EXISTS tenants;
