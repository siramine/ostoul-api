-- +goose Up
-- O13 CC4: cold-chain calibration register.

CREATE TABLE IF NOT EXISTS coldchain_calibrations (
    id TEXT PRIMARY KEY,
    tenant_id TEXT NOT NULL REFERENCES tenants(id),
    vehicle_id TEXT NOT NULL,
    probe_id TEXT NOT NULL DEFAULT '',
    channel_key TEXT NOT NULL DEFAULT 'temp_c',
    calibrated_at TIMESTAMPTZ NOT NULL,
    due_at TIMESTAMPTZ,
    certificate_object_key TEXT NOT NULL DEFAULT '',
    certificate_name TEXT NOT NULL DEFAULT '',
    notes TEXT NOT NULL DEFAULT '',
    due_notified_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS coldchain_calibrations_tenant_vehicle_idx
    ON coldchain_calibrations (tenant_id, vehicle_id, calibrated_at DESC);

CREATE INDEX IF NOT EXISTS coldchain_calibrations_tenant_due_idx
    ON coldchain_calibrations (tenant_id, due_at)
    WHERE due_at IS NOT NULL;

-- Optional audit of compliance CSV/JSON exports (evidence trail).
CREATE TABLE IF NOT EXISTS coldchain_compliance_exports (
    id TEXT PRIMARY KEY,
    tenant_id TEXT NOT NULL REFERENCES tenants(id),
    from_at TIMESTAMPTZ NOT NULL,
    to_at TIMESTAMPTZ NOT NULL,
    vehicle_id TEXT NOT NULL DEFAULT '',
    format TEXT NOT NULL DEFAULT 'csv',
    created_by TEXT NOT NULL DEFAULT '',
    excursion_count INT NOT NULL DEFAULT 0,
    calibration_count INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS coldchain_compliance_exports_tenant_idx
    ON coldchain_compliance_exports (tenant_id, created_at DESC);

CREATE TABLE IF NOT EXISTS coldchain_export_rows (
    export_id TEXT NOT NULL REFERENCES coldchain_compliance_exports(id) ON DELETE CASCADE,
    excursion_id TEXT NOT NULL,
    PRIMARY KEY (export_id, excursion_id)
);

-- +goose Down
DROP TABLE IF EXISTS coldchain_export_rows;
DROP INDEX IF EXISTS coldchain_compliance_exports_tenant_idx;
DROP TABLE IF EXISTS coldchain_compliance_exports;
DROP INDEX IF EXISTS coldchain_calibrations_tenant_due_idx;
DROP INDEX IF EXISTS coldchain_calibrations_tenant_vehicle_idx;
DROP TABLE IF EXISTS coldchain_calibrations;
