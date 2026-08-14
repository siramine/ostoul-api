-- +goose Up
-- O13 CC1: cold-chain channels, thresholds, excursions.

CREATE TABLE IF NOT EXISTS coldchain_channels (
    id TEXT PRIMARY KEY,
    tenant_id TEXT NOT NULL REFERENCES tenants(id),
    vehicle_id TEXT NOT NULL,
    channel_key TEXT NOT NULL,
    label TEXT NOT NULL DEFAULT '',
    unit TEXT NOT NULL DEFAULT '',
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, vehicle_id, channel_key)
);

CREATE INDEX IF NOT EXISTS coldchain_channels_tenant_vehicle_idx
    ON coldchain_channels (tenant_id, vehicle_id);

CREATE TABLE IF NOT EXISTS coldchain_thresholds (
    id TEXT PRIMARY KEY,
    tenant_id TEXT NOT NULL REFERENCES tenants(id),
    channel_id TEXT NOT NULL REFERENCES coldchain_channels(id) ON DELETE CASCADE,
    min_value REAL,
    max_value REAL,
    duration_sec INT NOT NULL DEFAULT 300,
    severity TEXT NOT NULL DEFAULT 'warning',
    active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, channel_id)
);

CREATE TABLE IF NOT EXISTS coldchain_excursions (
    id TEXT PRIMARY KEY,
    tenant_id TEXT NOT NULL REFERENCES tenants(id),
    vehicle_id TEXT NOT NULL,
    channel_id TEXT NOT NULL,
    channel_key TEXT NOT NULL,
    status TEXT NOT NULL,
    min_observed REAL,
    max_observed REAL,
    threshold_min REAL,
    threshold_max REAL,
    started_at TIMESTAMPTZ NOT NULL,
    opened_at TIMESTAMPTZ,
    ended_at TIMESTAMPTZ,
    acked_at TIMESTAMPTZ,
    acked_by TEXT NOT NULL DEFAULT '',
    alert_id TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS coldchain_excursions_tenant_vehicle_started_idx
    ON coldchain_excursions (tenant_id, vehicle_id, started_at DESC);

CREATE UNIQUE INDEX IF NOT EXISTS coldchain_excursions_open_forming_uidx
    ON coldchain_excursions (tenant_id, vehicle_id, channel_key)
    WHERE status IN ('forming', 'open');

-- +goose Down
DROP INDEX IF EXISTS coldchain_excursions_open_forming_uidx;
DROP INDEX IF EXISTS coldchain_excursions_tenant_vehicle_started_idx;
DROP TABLE IF EXISTS coldchain_excursions;
DROP TABLE IF EXISTS coldchain_thresholds;
DROP TABLE IF EXISTS coldchain_channels;
