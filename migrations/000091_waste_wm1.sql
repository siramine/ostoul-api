-- +goose Up
-- O13 WM1: waste / municipal registry — contracts, routes, ordered stops.

CREATE TABLE IF NOT EXISTS waste_contracts (
    id TEXT PRIMARY KEY,
    tenant_id TEXT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    municipality TEXT NOT NULL DEFAULT '',
    code TEXT NOT NULL DEFAULT '',
    reporting_period TEXT NOT NULL DEFAULT 'monthly'
        CHECK (reporting_period IN ('weekly', 'monthly', 'quarterly')),
    sla_notes TEXT NOT NULL DEFAULT '',
    starts_on DATE,
    ends_on DATE,
    active BOOLEAN NOT NULL DEFAULT TRUE,
    notes TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS waste_contracts_tenant_idx
    ON waste_contracts (tenant_id, active);

CREATE INDEX IF NOT EXISTS waste_contracts_tenant_name_idx
    ON waste_contracts (tenant_id, name);

CREATE TABLE IF NOT EXISTS waste_routes (
    id TEXT PRIMARY KEY,
    tenant_id TEXT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    contract_id TEXT NOT NULL DEFAULT '',
    name TEXT NOT NULL,
    code TEXT NOT NULL DEFAULT '',
    default_vehicle_id TEXT NOT NULL DEFAULT '',
    default_driver_id TEXT NOT NULL DEFAULT '',
    -- Bitmask Mon=1<<0 … Sun=1<<6; default Mon–Fri (31).
    weekday_mask INTEGER NOT NULL DEFAULT 31
        CHECK (weekday_mask >= 0 AND weekday_mask <= 127),
    active BOOLEAN NOT NULL DEFAULT TRUE,
    notes TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS waste_routes_tenant_idx
    ON waste_routes (tenant_id, active);

CREATE INDEX IF NOT EXISTS waste_routes_tenant_name_idx
    ON waste_routes (tenant_id, name);

CREATE INDEX IF NOT EXISTS waste_routes_tenant_contract_idx
    ON waste_routes (tenant_id, contract_id);

CREATE TABLE IF NOT EXISTS waste_stops (
    id TEXT PRIMARY KEY,
    tenant_id TEXT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    route_id TEXT NOT NULL REFERENCES waste_routes(id) ON DELETE CASCADE,
    seq INTEGER NOT NULL DEFAULT 0,
    name TEXT NOT NULL,
    geofence_id TEXT NOT NULL DEFAULT '',
    lat DOUBLE PRECISION,
    lng DOUBLE PRECISION,
    radius_m INTEGER NOT NULL DEFAULT 50,
    notes TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS waste_stops_route_seq_idx
    ON waste_stops (tenant_id, route_id, seq);

-- +goose Down
DROP INDEX IF EXISTS waste_stops_route_seq_idx;
DROP TABLE IF EXISTS waste_stops;
DROP INDEX IF EXISTS waste_routes_tenant_contract_idx;
DROP INDEX IF EXISTS waste_routes_tenant_name_idx;
DROP INDEX IF EXISTS waste_routes_tenant_idx;
DROP TABLE IF EXISTS waste_routes;
DROP INDEX IF EXISTS waste_contracts_tenant_name_idx;
DROP INDEX IF EXISTS waste_contracts_tenant_idx;
DROP TABLE IF EXISTS waste_contracts;
