-- +goose Up
-- O13 CX2: construction worksites, assignments, after-hours / unauthorized movement.

CREATE TABLE IF NOT EXISTS construction_worksites (
    id TEXT PRIMARY KEY,
    tenant_id TEXT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    geofence_id TEXT NOT NULL,
    name TEXT NOT NULL,
    project_code TEXT NOT NULL DEFAULT '',
    contractor TEXT NOT NULL DEFAULT '',
    schedule_start TEXT NOT NULL DEFAULT '07:00',
    schedule_end TEXT NOT NULL DEFAULT '18:00',
    timezone TEXT NOT NULL DEFAULT 'UTC',
    active BOOLEAN NOT NULL DEFAULT TRUE,
    notes TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS construction_worksites_tenant_idx
    ON construction_worksites (tenant_id, active);

CREATE INDEX IF NOT EXISTS construction_worksites_tenant_geofence_idx
    ON construction_worksites (tenant_id, geofence_id);

CREATE TABLE IF NOT EXISTS construction_assignments (
    id TEXT PRIMARY KEY,
    tenant_id TEXT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    worksite_id TEXT NOT NULL REFERENCES construction_worksites(id) ON DELETE CASCADE,
    vehicle_id TEXT NOT NULL REFERENCES vehicles(id) ON DELETE CASCADE,
    starts_at TIMESTAMPTZ NOT NULL,
    ends_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS construction_assignments_tenant_vehicle_idx
    ON construction_assignments (tenant_id, vehicle_id, starts_at DESC);

CREATE INDEX IF NOT EXISTS construction_assignments_tenant_site_idx
    ON construction_assignments (tenant_id, worksite_id, starts_at DESC);

CREATE INDEX IF NOT EXISTS construction_assignments_active_idx
    ON construction_assignments (tenant_id, vehicle_id, starts_at, ends_at);

CREATE TABLE IF NOT EXISTS construction_movement_events (
    id TEXT PRIMARY KEY,
    tenant_id TEXT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    vehicle_id TEXT NOT NULL,
    worksite_id TEXT NOT NULL DEFAULT '',
    geofence_id TEXT NOT NULL DEFAULT '',
    assignment_id TEXT NOT NULL DEFAULT '',
    kind TEXT NOT NULL
        CHECK (kind IN ('after_hours_movement', 'unauthorized_site_exit')),
    status TEXT NOT NULL DEFAULT 'open'
        CHECK (status IN ('open', 'acked')),
    lat DOUBLE PRECISION,
    lng DOUBLE PRECISION,
    detail JSONB NOT NULL DEFAULT '{}'::jsonb,
    alert_id TEXT NOT NULL DEFAULT '',
    dedupe_key TEXT NOT NULL,
    occurred_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    acked_at TIMESTAMPTZ,
    acked_by TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, dedupe_key)
);

CREATE INDEX IF NOT EXISTS construction_movement_events_tenant_occurred_idx
    ON construction_movement_events (tenant_id, occurred_at DESC);

CREATE INDEX IF NOT EXISTS construction_movement_events_tenant_kind_idx
    ON construction_movement_events (tenant_id, kind, occurred_at DESC);

CREATE INDEX IF NOT EXISTS construction_movement_events_tenant_status_idx
    ON construction_movement_events (tenant_id, status, occurred_at DESC);

-- +goose Down
DROP INDEX IF EXISTS construction_movement_events_tenant_status_idx;
DROP INDEX IF EXISTS construction_movement_events_tenant_kind_idx;
DROP INDEX IF EXISTS construction_movement_events_tenant_occurred_idx;
DROP TABLE IF EXISTS construction_movement_events;
DROP INDEX IF EXISTS construction_assignments_active_idx;
DROP INDEX IF EXISTS construction_assignments_tenant_site_idx;
DROP INDEX IF EXISTS construction_assignments_tenant_vehicle_idx;
DROP TABLE IF EXISTS construction_assignments;
DROP INDEX IF EXISTS construction_worksites_tenant_geofence_idx;
DROP INDEX IF EXISTS construction_worksites_tenant_idx;
DROP TABLE IF EXISTS construction_worksites;
