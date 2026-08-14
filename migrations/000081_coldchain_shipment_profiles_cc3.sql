-- +goose Up
-- O13 CC3: cold-chain shipment setpoint profiles (optional job link).

CREATE TABLE IF NOT EXISTS coldchain_shipment_profiles (
    id TEXT PRIMARY KEY,
    tenant_id TEXT NOT NULL REFERENCES tenants(id),
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    min_temp_c REAL,
    max_temp_c REAL,
    min_humidity_pct REAL,
    max_humidity_pct REAL,
    duration_sec INT NOT NULL DEFAULT 300,
    job_id TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS coldchain_shipment_profiles_tenant_idx
    ON coldchain_shipment_profiles (tenant_id, updated_at DESC);

CREATE INDEX IF NOT EXISTS coldchain_shipment_profiles_tenant_job_idx
    ON coldchain_shipment_profiles (tenant_id, job_id)
    WHERE job_id <> '';

-- At most one linked profile per job.
CREATE UNIQUE INDEX IF NOT EXISTS coldchain_shipment_profiles_job_uidx
    ON coldchain_shipment_profiles (tenant_id, job_id)
    WHERE job_id <> '';

-- +goose Down
DROP INDEX IF EXISTS coldchain_shipment_profiles_job_uidx;
DROP INDEX IF EXISTS coldchain_shipment_profiles_tenant_job_idx;
DROP INDEX IF EXISTS coldchain_shipment_profiles_tenant_idx;
DROP TABLE IF EXISTS coldchain_shipment_profiles;
