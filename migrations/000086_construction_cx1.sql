-- +goose Up
-- O13 CX1: construction assets + daily engine-hour ledger.

CREATE TABLE IF NOT EXISTS construction_assets (
    tenant_id TEXT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    vehicle_id TEXT NOT NULL REFERENCES vehicles(id) ON DELETE CASCADE,
    equipment_class TEXT NOT NULL DEFAULT '',
    hour_meter_source TEXT NOT NULL DEFAULT 'auto'
        CHECK (hour_meter_source IN ('auto', 'can', 'estimated')),
    label TEXT NOT NULL DEFAULT '',
    current_hours REAL,
    current_source TEXT NOT NULL DEFAULT ''
        CHECK (current_source IN ('', 'can', 'estimated')),
    last_sample_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, vehicle_id)
);

CREATE TABLE IF NOT EXISTS construction_hour_ledger (
    id TEXT PRIMARY KEY,
    tenant_id TEXT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    vehicle_id TEXT NOT NULL REFERENCES vehicles(id) ON DELETE CASCADE,
    day DATE NOT NULL,
    hours_start REAL NOT NULL DEFAULT 0,
    hours_end REAL NOT NULL DEFAULT 0,
    delta_hours REAL NOT NULL DEFAULT 0,
    source TEXT NOT NULL DEFAULT 'estimated'
        CHECK (source IN ('can', 'estimated', 'mixed')),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, vehicle_id, day)
);

CREATE INDEX IF NOT EXISTS construction_hour_ledger_tenant_day_idx
    ON construction_hour_ledger (tenant_id, day DESC);

CREATE INDEX IF NOT EXISTS construction_hour_ledger_tenant_vehicle_day_idx
    ON construction_hour_ledger (tenant_id, vehicle_id, day DESC);

-- +goose Down
DROP INDEX IF EXISTS construction_hour_ledger_tenant_vehicle_day_idx;
DROP INDEX IF EXISTS construction_hour_ledger_tenant_day_idx;
DROP TABLE IF EXISTS construction_hour_ledger;
DROP TABLE IF EXISTS construction_assets;
