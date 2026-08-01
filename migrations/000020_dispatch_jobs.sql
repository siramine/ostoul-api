-- +goose Up
-- Daily logistics ops: jobs, stops, POD, DVIR, fuel, shifts, hitch, message links.

ALTER TABLE users
    ADD COLUMN IF NOT EXISTS driver_id TEXT NOT NULL DEFAULT '';

ALTER TABLE work_orders
    ADD COLUMN IF NOT EXISTS odometer_due DOUBLE PRECISION NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS meter_interval_km DOUBLE PRECISION NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS blocks_dispatch BOOLEAN NOT NULL DEFAULT false;

ALTER TABLE vehicles
    ADD COLUMN IF NOT EXISTS hitch_asset_id TEXT NOT NULL DEFAULT '';

ALTER TABLE driver_messages
    ADD COLUMN IF NOT EXISTS job_id TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS direction TEXT NOT NULL DEFAULT 'to_driver',
    ADD COLUMN IF NOT EXISTS read_at TIMESTAMPTZ;

CREATE TABLE IF NOT EXISTS jobs (
    id               TEXT PRIMARY KEY,
    tenant_id        TEXT NOT NULL,
    reference        TEXT NOT NULL DEFAULT '',
    customer_name    TEXT NOT NULL DEFAULT '',
    priority         TEXT NOT NULL DEFAULT 'Medium',
    status           TEXT NOT NULL DEFAULT 'draft',
    vehicle_id       TEXT NOT NULL DEFAULT '',
    driver_id        TEXT NOT NULL DEFAULT '',
    asset_id         TEXT NOT NULL DEFAULT '',
    scheduled_start  TIMESTAMPTZ,
    scheduled_end    TIMESTAMPTZ,
    notes            TEXT NOT NULL DEFAULT '',
    created_by       TEXT NOT NULL DEFAULT '',
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS jobs_tenant_idx ON jobs (tenant_id, updated_at DESC);
CREATE INDEX IF NOT EXISTS jobs_tenant_status_idx ON jobs (tenant_id, status);
CREATE INDEX IF NOT EXISTS jobs_tenant_driver_idx ON jobs (tenant_id, driver_id);
CREATE INDEX IF NOT EXISTS jobs_tenant_vehicle_idx ON jobs (tenant_id, vehicle_id);

CREATE TABLE IF NOT EXISTS job_stops (
    id             TEXT PRIMARY KEY,
    tenant_id      TEXT NOT NULL,
    job_id         TEXT NOT NULL REFERENCES jobs(id) ON DELETE CASCADE,
    seq            INT NOT NULL DEFAULT 0,
    kind           TEXT NOT NULL DEFAULT 'delivery',
    site_id        TEXT NOT NULL DEFAULT '',
    address        TEXT NOT NULL DEFAULT '',
    lat            DOUBLE PRECISION NOT NULL DEFAULT 0,
    lng            DOUBLE PRECISION NOT NULL DEFAULT 0,
    window_start   TIMESTAMPTZ,
    window_end     TIMESTAMPTZ,
    status         TEXT NOT NULL DEFAULT 'pending',
    eta_at         TIMESTAMPTZ,
    arrived_at     TIMESTAMPTZ,
    completed_at   TIMESTAMPTZ,
    geofence_id    TEXT NOT NULL DEFAULT '',
    late_notified  BOOLEAN NOT NULL DEFAULT false
);
CREATE INDEX IF NOT EXISTS job_stops_job_idx ON job_stops (tenant_id, job_id, seq);
CREATE INDEX IF NOT EXISTS job_stops_vehicle_eta_idx ON job_stops (tenant_id, status);

CREATE TABLE IF NOT EXISTS job_events (
    id        TEXT PRIMARY KEY,
    tenant_id TEXT NOT NULL,
    job_id    TEXT NOT NULL REFERENCES jobs(id) ON DELETE CASCADE,
    stop_id   TEXT NOT NULL DEFAULT '',
    type      TEXT NOT NULL,
    actor_id  TEXT NOT NULL DEFAULT '',
    payload   JSONB NOT NULL DEFAULT '{}'::jsonb,
    at        TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS job_events_job_idx ON job_events (tenant_id, job_id, at DESC);

CREATE TABLE IF NOT EXISTS job_pods (
    id             TEXT PRIMARY KEY,
    tenant_id      TEXT NOT NULL,
    job_id         TEXT NOT NULL REFERENCES jobs(id) ON DELETE CASCADE,
    stop_id        TEXT NOT NULL,
    signed_by      TEXT NOT NULL DEFAULT '',
    notes          TEXT NOT NULL DEFAULT '',
    photo_key      TEXT NOT NULL DEFAULT '',
    signature_key  TEXT NOT NULL DEFAULT '',
    lat            DOUBLE PRECISION NOT NULL DEFAULT 0,
    lng            DOUBLE PRECISION NOT NULL DEFAULT 0,
    captured_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    captured_by    TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS job_pods_stop_idx ON job_pods (tenant_id, stop_id);

CREATE TABLE IF NOT EXISTS dvir_templates (
    id         TEXT PRIMARY KEY,
    tenant_id  TEXT NOT NULL,
    name       TEXT NOT NULL,
    items      JSONB NOT NULL DEFAULT '[]'::jsonb,
    active     BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS dvir_templates_tenant_idx ON dvir_templates (tenant_id);

CREATE TABLE IF NOT EXISTS dvir_submissions (
    id            TEXT PRIMARY KEY,
    tenant_id     TEXT NOT NULL,
    vehicle_id    TEXT NOT NULL,
    driver_id     TEXT NOT NULL DEFAULT '',
    template_id   TEXT NOT NULL DEFAULT '',
    status        TEXT NOT NULL DEFAULT 'passed',
    notes         TEXT NOT NULL DEFAULT '',
    blocks_dispatch BOOLEAN NOT NULL DEFAULT false,
    submitted_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS dvir_submissions_vehicle_idx
    ON dvir_submissions (tenant_id, vehicle_id, submitted_at DESC);

CREATE TABLE IF NOT EXISTS dvir_defects (
    id             TEXT PRIMARY KEY,
    tenant_id      TEXT NOT NULL,
    submission_id  TEXT NOT NULL REFERENCES dvir_submissions(id) ON DELETE CASCADE,
    item           TEXT NOT NULL DEFAULT '',
    severity       TEXT NOT NULL DEFAULT 'minor',
    notes          TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS dvir_defects_sub_idx ON dvir_defects (tenant_id, submission_id);

CREATE TABLE IF NOT EXISTS fuel_logs (
    id           TEXT PRIMARY KEY,
    tenant_id    TEXT NOT NULL,
    vehicle_id   TEXT NOT NULL,
    job_id       TEXT NOT NULL DEFAULT '',
    liters       DOUBLE PRECISION NOT NULL DEFAULT 0,
    cost_mad     DOUBLE PRECISION NOT NULL DEFAULT 0,
    odometer     DOUBLE PRECISION NOT NULL DEFAULT 0,
    receipt_key  TEXT NOT NULL DEFAULT '',
    notes        TEXT NOT NULL DEFAULT '',
    logged_by    TEXT NOT NULL DEFAULT '',
    logged_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS fuel_logs_vehicle_idx ON fuel_logs (tenant_id, vehicle_id, logged_at DESC);

CREATE TABLE IF NOT EXISTS driver_shifts (
    id         TEXT PRIMARY KEY,
    tenant_id  TEXT NOT NULL,
    driver_id  TEXT NOT NULL,
    start_at   TIMESTAMPTZ NOT NULL,
    end_at     TIMESTAMPTZ NOT NULL,
    status     TEXT NOT NULL DEFAULT 'available',
    notes      TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS driver_shifts_driver_idx
    ON driver_shifts (tenant_id, driver_id, start_at);

-- Seed demo jobs for atlas org (idempotent). Prefer `go run ./cmd/seed` which
-- replaces these with richer seed_job_* fixtures linked to seed_veh/seed_drv.
INSERT INTO jobs (id, tenant_id, reference, customer_name, priority, status, vehicle_id, driver_id, notes, created_by, scheduled_start, scheduled_end)
SELECT 'job_demo_1', 'org_atlas', 'JOB-1001', 'Marjane Casa', 'High', 'assigned',
       COALESCE((SELECT id FROM vehicles WHERE tenant_id='org_atlas' ORDER BY plate LIMIT 1), ''),
       COALESCE((SELECT id FROM drivers WHERE tenant_id='org_atlas' ORDER BY name LIMIT 1), ''),
       'Demo assigned job', 'seed', now() + interval '1 hour', now() + interval '6 hours'
WHERE EXISTS (SELECT 1 FROM tenants WHERE id='org_atlas')
ON CONFLICT (id) DO NOTHING;

INSERT INTO jobs (id, tenant_id, reference, customer_name, priority, status, notes, created_by, scheduled_start, scheduled_end)
SELECT 'job_demo_2', 'org_atlas', 'JOB-1002', 'Carrefour Rabat', 'Medium', 'unassigned',
       'Demo unassigned job', 'seed', now() + interval '2 hours', now() + interval '8 hours'
WHERE EXISTS (SELECT 1 FROM tenants WHERE id='org_atlas')
ON CONFLICT (id) DO NOTHING;

INSERT INTO jobs (id, tenant_id, reference, customer_name, priority, status, vehicle_id, driver_id, notes, created_by, scheduled_start, scheduled_end)
SELECT 'job_demo_3', 'org_atlas', 'JOB-1003', 'Port Tanger', 'High', 'in_progress',
       COALESCE((SELECT id FROM vehicles WHERE tenant_id='org_atlas' ORDER BY plate OFFSET 1 LIMIT 1),
                (SELECT id FROM vehicles WHERE tenant_id='org_atlas' ORDER BY plate LIMIT 1), ''),
       COALESCE((SELECT id FROM drivers WHERE tenant_id='org_atlas' ORDER BY name OFFSET 1 LIMIT 1),
                (SELECT id FROM drivers WHERE tenant_id='org_atlas' ORDER BY name LIMIT 1), ''),
       'Demo in-progress job', 'seed', now() - interval '1 hour', now() + interval '4 hours'
WHERE EXISTS (SELECT 1 FROM tenants WHERE id='org_atlas')
ON CONFLICT (id) DO NOTHING;

INSERT INTO job_stops (id, tenant_id, job_id, seq, kind, address, lat, lng, window_start, window_end, status)
SELECT 'jstop_demo_1a', 'org_atlas', 'job_demo_1', 0, 'pickup', 'Depot Casa', 33.5731, -7.5898,
       now() + interval '1 hour', now() + interval '2 hours', 'pending'
WHERE EXISTS (SELECT 1 FROM jobs WHERE id='job_demo_1')
ON CONFLICT (id) DO NOTHING;

INSERT INTO job_stops (id, tenant_id, job_id, seq, kind, address, lat, lng, window_start, window_end, status)
SELECT 'jstop_demo_1b', 'org_atlas', 'job_demo_1', 1, 'delivery', 'Marjane Californie', 33.5550, -7.6400,
       now() + interval '3 hours', now() + interval '5 hours', 'pending'
WHERE EXISTS (SELECT 1 FROM jobs WHERE id='job_demo_1')
ON CONFLICT (id) DO NOTHING;

INSERT INTO job_stops (id, tenant_id, job_id, seq, kind, address, lat, lng, window_start, window_end, status)
SELECT 'jstop_demo_3a', 'org_atlas', 'job_demo_3', 0, 'pickup', 'Yard Tanger', 35.7595, -5.8340,
       now() - interval '30 minutes', now() + interval '30 minutes', 'arrived'
WHERE EXISTS (SELECT 1 FROM jobs WHERE id='job_demo_3')
ON CONFLICT (id) DO NOTHING;

INSERT INTO job_stops (id, tenant_id, job_id, seq, kind, address, lat, lng, window_start, window_end, status)
SELECT 'jstop_demo_3b', 'org_atlas', 'job_demo_3', 1, 'delivery', 'Port Tanger Med', 35.8900, -5.5000,
       now() + interval '1 hour', now() + interval '3 hours', 'pending'
WHERE EXISTS (SELECT 1 FROM jobs WHERE id='job_demo_3')
ON CONFLICT (id) DO NOTHING;

INSERT INTO dvir_templates (id, tenant_id, name, items, active)
SELECT 'dvir_tpl_demo', 'org_atlas', 'Pre-trip standard',
       '["Lights","Tires","Brakes","Mirrors","Horn","Fluid levels"]'::jsonb, true
WHERE EXISTS (SELECT 1 FROM tenants WHERE id='org_atlas')
ON CONFLICT (id) DO NOTHING;

INSERT INTO job_events (id, tenant_id, job_id, type, actor_id, payload)
SELECT 'jevt_demo_1', 'org_atlas', 'job_demo_1', 'job.created', 'seed', '{"reference":"JOB-1001"}'::jsonb
WHERE EXISTS (SELECT 1 FROM jobs WHERE id='job_demo_1')
ON CONFLICT (id) DO NOTHING;

-- +goose Down
DROP TABLE IF EXISTS driver_shifts;
DROP TABLE IF EXISTS fuel_logs;
DROP TABLE IF EXISTS dvir_defects;
DROP TABLE IF EXISTS dvir_submissions;
DROP TABLE IF EXISTS dvir_templates;
DROP TABLE IF EXISTS job_pods;
DROP TABLE IF EXISTS job_events;
DROP TABLE IF EXISTS job_stops;
DROP TABLE IF EXISTS jobs;

ALTER TABLE driver_messages
    DROP COLUMN IF EXISTS job_id,
    DROP COLUMN IF EXISTS direction,
    DROP COLUMN IF EXISTS read_at;

ALTER TABLE vehicles DROP COLUMN IF EXISTS hitch_asset_id;

ALTER TABLE work_orders
    DROP COLUMN IF EXISTS odometer_due,
    DROP COLUMN IF EXISTS meter_interval_km,
    DROP COLUMN IF EXISTS blocks_dispatch;

ALTER TABLE users DROP COLUMN IF EXISTS driver_id;
