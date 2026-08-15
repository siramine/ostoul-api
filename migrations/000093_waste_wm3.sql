-- +goose Up
-- O13 WM3: stop verify (dwell/confirm), stop events, misses.

ALTER TABLE waste_run_stops
    ADD COLUMN IF NOT EXISTS verify_method TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS entered_at TIMESTAMPTZ;

CREATE TABLE IF NOT EXISTS waste_stop_events (
    id TEXT PRIMARY KEY,
    tenant_id TEXT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    run_id TEXT NOT NULL REFERENCES waste_runs(id) ON DELETE CASCADE,
    stop_id TEXT NOT NULL,
    event_type TEXT NOT NULL
        CHECK (event_type IN ('arrived', 'serviced', 'skipped')),
    verify_method TEXT NOT NULL DEFAULT '',
    vehicle_id TEXT NOT NULL DEFAULT '',
    lat DOUBLE PRECISION,
    lng DOUBLE PRECISION,
    evidence_object_key TEXT NOT NULL DEFAULT '',
    notes TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS waste_stop_events_tenant_run_idx
    ON waste_stop_events (tenant_id, run_id, created_at DESC);

CREATE INDEX IF NOT EXISTS waste_stop_events_tenant_stop_idx
    ON waste_stop_events (tenant_id, stop_id, created_at DESC);

CREATE TABLE IF NOT EXISTS waste_misses (
    id TEXT PRIMARY KEY,
    tenant_id TEXT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    run_id TEXT NOT NULL REFERENCES waste_runs(id) ON DELETE CASCADE,
    stop_id TEXT NOT NULL,
    route_id TEXT NOT NULL DEFAULT '',
    contract_id TEXT NOT NULL DEFAULT '',
    run_date DATE NOT NULL,
    stop_name TEXT NOT NULL DEFAULT '',
    seq INTEGER NOT NULL DEFAULT 0,
    reason TEXT NOT NULL DEFAULT 'pending_at_complete',
    vehicle_id TEXT NOT NULL DEFAULT '',
    alert_id TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, run_id, stop_id)
);

CREATE INDEX IF NOT EXISTS waste_misses_tenant_date_idx
    ON waste_misses (tenant_id, run_date DESC, created_at DESC);

CREATE INDEX IF NOT EXISTS waste_misses_tenant_route_idx
    ON waste_misses (tenant_id, route_id, run_date DESC);

-- +goose Down
DROP INDEX IF EXISTS waste_misses_tenant_route_idx;
DROP INDEX IF EXISTS waste_misses_tenant_date_idx;
DROP TABLE IF EXISTS waste_misses;
DROP INDEX IF EXISTS waste_stop_events_tenant_stop_idx;
DROP INDEX IF EXISTS waste_stop_events_tenant_run_idx;
DROP TABLE IF EXISTS waste_stop_events;
ALTER TABLE waste_run_stops DROP COLUMN IF EXISTS entered_at;
ALTER TABLE waste_run_stops DROP COLUMN IF EXISTS verify_method;
