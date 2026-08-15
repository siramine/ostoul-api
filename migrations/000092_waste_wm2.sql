-- +goose Up
-- O13 WM2: waste run-day instances + ordered stop progress snapshot.

CREATE TABLE IF NOT EXISTS waste_runs (
    id TEXT PRIMARY KEY,
    tenant_id TEXT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    route_id TEXT NOT NULL REFERENCES waste_routes(id),
    vehicle_id TEXT NOT NULL DEFAULT '',
    driver_id TEXT NOT NULL DEFAULT '',
    run_date DATE NOT NULL,
    status TEXT NOT NULL DEFAULT 'scheduled'
        CHECK (status IN ('scheduled', 'in_progress', 'completed', 'cancelled')),
    started_at TIMESTAMPTZ,
    completed_at TIMESTAMPTZ,
    notes TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, route_id, run_date)
);

CREATE INDEX IF NOT EXISTS waste_runs_tenant_date_idx
    ON waste_runs (tenant_id, run_date DESC, status);

CREATE INDEX IF NOT EXISTS waste_runs_tenant_route_idx
    ON waste_runs (tenant_id, route_id);

CREATE INDEX IF NOT EXISTS waste_runs_tenant_driver_date_idx
    ON waste_runs (tenant_id, driver_id, run_date);

CREATE TABLE IF NOT EXISTS waste_run_stops (
    run_id TEXT NOT NULL REFERENCES waste_runs(id) ON DELETE CASCADE,
    stop_id TEXT NOT NULL REFERENCES waste_stops(id),
    tenant_id TEXT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    seq INTEGER NOT NULL DEFAULT 0,
    name TEXT NOT NULL DEFAULT '',
    geofence_id TEXT NOT NULL DEFAULT '',
    lat DOUBLE PRECISION,
    lng DOUBLE PRECISION,
    radius_m INTEGER NOT NULL DEFAULT 50,
    status TEXT NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'serviced', 'skipped')),
    serviced_at TIMESTAMPTZ,
    skipped_at TIMESTAMPTZ,
    PRIMARY KEY (run_id, stop_id)
);

CREATE INDEX IF NOT EXISTS waste_run_stops_tenant_run_idx
    ON waste_run_stops (tenant_id, run_id, seq);

-- +goose Down
DROP INDEX IF EXISTS waste_run_stops_tenant_run_idx;
DROP TABLE IF EXISTS waste_run_stops;
DROP INDEX IF EXISTS waste_runs_tenant_driver_date_idx;
DROP INDEX IF EXISTS waste_runs_tenant_route_idx;
DROP INDEX IF EXISTS waste_runs_tenant_date_idx;
DROP TABLE IF EXISTS waste_runs;
