-- +goose Up
-- Soft delete on catalog entities + per-tenant retention / legal hold (O11).

ALTER TABLE vehicles ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ;
ALTER TABLE drivers ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ;
ALTER TABLE fleets ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ;
ALTER TABLE sites ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ;
ALTER TABLE assets ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ;
ALTER TABLE devices ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ;
ALTER TABLE geofences ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ;
ALTER TABLE work_orders ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ;

-- Live-row uniqueness for plate / IMEI (allow reuse after soft-delete).
ALTER TABLE vehicles DROP CONSTRAINT IF EXISTS vehicles_tenant_id_plate_key;
CREATE UNIQUE INDEX IF NOT EXISTS vehicles_tenant_plate_alive_uidx
    ON vehicles (tenant_id, plate) WHERE deleted_at IS NULL;

ALTER TABLE devices DROP CONSTRAINT IF EXISTS devices_tenant_id_imei_key;
CREATE UNIQUE INDEX IF NOT EXISTS devices_tenant_imei_alive_uidx
    ON devices (tenant_id, imei) WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS vehicles_tenant_alive_idx ON vehicles (tenant_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS drivers_tenant_alive_idx ON drivers (tenant_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS fleets_tenant_alive_idx ON fleets (tenant_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS sites_tenant_alive_idx ON sites (tenant_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS assets_tenant_alive_idx ON assets (tenant_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS devices_tenant_alive_idx ON devices (tenant_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS geofences_tenant_alive_idx ON geofences (tenant_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS work_orders_tenant_alive_idx ON work_orders (tenant_id) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS tenant_retention_settings (
    tenant_id       TEXT PRIMARY KEY REFERENCES tenants (id) ON DELETE CASCADE,
    retention_days  INT NOT NULL DEFAULT 90 CHECK (retention_days >= 7 AND retention_days <= 365),
    legal_hold      BOOLEAN NOT NULL DEFAULT FALSE,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE IF EXISTS tenant_retention_settings;

DROP INDEX IF EXISTS work_orders_tenant_alive_idx;
DROP INDEX IF EXISTS geofences_tenant_alive_idx;
DROP INDEX IF EXISTS devices_tenant_alive_idx;
DROP INDEX IF EXISTS assets_tenant_alive_idx;
DROP INDEX IF EXISTS sites_tenant_alive_idx;
DROP INDEX IF EXISTS fleets_tenant_alive_idx;
DROP INDEX IF EXISTS drivers_tenant_alive_idx;
DROP INDEX IF EXISTS vehicles_tenant_alive_idx;
DROP INDEX IF EXISTS devices_tenant_imei_alive_uidx;
DROP INDEX IF EXISTS vehicles_tenant_plate_alive_uidx;

ALTER TABLE work_orders DROP COLUMN IF EXISTS deleted_at;
ALTER TABLE geofences DROP COLUMN IF EXISTS deleted_at;
ALTER TABLE devices DROP COLUMN IF EXISTS deleted_at;
ALTER TABLE assets DROP COLUMN IF EXISTS deleted_at;
ALTER TABLE sites DROP COLUMN IF EXISTS deleted_at;
ALTER TABLE fleets DROP COLUMN IF EXISTS deleted_at;
ALTER TABLE drivers DROP COLUMN IF EXISTS deleted_at;
ALTER TABLE vehicles DROP COLUMN IF EXISTS deleted_at;

-- Best-effort restore of original uniqueness (fails if duplicate live+deleted plates/IMEIs exist).
DO $$
BEGIN
    ALTER TABLE vehicles ADD CONSTRAINT vehicles_tenant_id_plate_key UNIQUE (tenant_id, plate);
EXCEPTION WHEN duplicate_table OR duplicate_object OR unique_violation THEN
    NULL;
END $$;
DO $$
BEGIN
    ALTER TABLE devices ADD CONSTRAINT devices_tenant_id_imei_key UNIQUE (tenant_id, imei);
EXCEPTION WHEN duplicate_table OR duplicate_object OR unique_violation THEN
    NULL;
END $$;
