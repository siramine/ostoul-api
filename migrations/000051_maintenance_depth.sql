-- +goose Up
-- Maintenance depth (Field Ops O6). Templates, vendors, lines, approvals, docs, reminders.
-- No Kafka; no auto-odometer from positions.

CREATE TABLE IF NOT EXISTS maintenance_vendors (
    id          TEXT PRIMARY KEY,
    tenant_id   TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    name        TEXT NOT NULL,
    contact     TEXT NOT NULL DEFAULT '',
    phone       TEXT NOT NULL DEFAULT '',
    email       TEXT NOT NULL DEFAULT '',
    address     TEXT NOT NULL DEFAULT '',
    notes       TEXT NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS maintenance_vendors_tenant_name_uidx
    ON maintenance_vendors (tenant_id, lower(name));

CREATE INDEX IF NOT EXISTS maintenance_vendors_tenant_idx
    ON maintenance_vendors (tenant_id, name);

CREATE TABLE IF NOT EXISTS maintenance_templates (
    id               TEXT PRIMARY KEY,
    tenant_id        TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    name             TEXT NOT NULL,
    service_type     TEXT NOT NULL DEFAULT 'Service',
    priority         TEXT NOT NULL DEFAULT 'Medium',
    interval_days    INT NOT NULL DEFAULT 90,
    interval_km      DOUBLE PRECISION NOT NULL DEFAULT 0,
    default_vendor_id TEXT NOT NULL DEFAULT '',
    notes            TEXT NOT NULL DEFAULT '',
    active           BOOLEAN NOT NULL DEFAULT TRUE,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS maintenance_templates_tenant_idx
    ON maintenance_templates (tenant_id, active, name);

ALTER TABLE work_orders
    ADD COLUMN IF NOT EXISTS vendor_id TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS template_id TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS approval_status TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS vehicle_id TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS invoice_storage_key TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS invoice_name TEXT NOT NULL DEFAULT '';

CREATE TABLE IF NOT EXISTS work_order_lines (
    id            TEXT PRIMARY KEY,
    tenant_id     TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    work_order_id TEXT NOT NULL REFERENCES work_orders (id) ON DELETE CASCADE,
    kind          TEXT NOT NULL DEFAULT 'parts', -- parts | labour
    description   TEXT NOT NULL DEFAULT '',
    quantity      DOUBLE PRECISION NOT NULL DEFAULT 1,
    unit_cost     DOUBLE PRECISION NOT NULL DEFAULT 0,
    currency      TEXT NOT NULL DEFAULT 'MAD',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS work_order_lines_wo_idx
    ON work_order_lines (tenant_id, work_order_id);

CREATE TABLE IF NOT EXISTS work_order_attachments (
    id            TEXT PRIMARY KEY,
    tenant_id     TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    work_order_id TEXT NOT NULL REFERENCES work_orders (id) ON DELETE CASCADE,
    storage_key   TEXT NOT NULL,
    original_name TEXT NOT NULL DEFAULT '',
    mime_type     TEXT NOT NULL DEFAULT '',
    size_bytes    BIGINT NOT NULL DEFAULT 0,
    kind          TEXT NOT NULL DEFAULT 'invoice',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS work_order_attachments_wo_idx
    ON work_order_attachments (tenant_id, work_order_id);

CREATE TABLE IF NOT EXISTS compliance_doc_types (
    id          TEXT PRIMARY KEY,
    tenant_id   TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    name        TEXT NOT NULL,
    entity_type TEXT NOT NULL DEFAULT 'vehicle', -- vehicle | driver | asset
    required    BOOLEAN NOT NULL DEFAULT FALSE,
    notes       TEXT NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS compliance_doc_types_tenant_name_uidx
    ON compliance_doc_types (tenant_id, lower(name));

ALTER TABLE compliance_docs
    ADD COLUMN IF NOT EXISTS doc_type_id TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS verification_status TEXT NOT NULL DEFAULT 'unverified',
    ADD COLUMN IF NOT EXISTS verified_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS verified_by TEXT NOT NULL DEFAULT '';

CREATE TABLE IF NOT EXISTS maintenance_reminder_settings (
    tenant_id           TEXT PRIMARY KEY REFERENCES tenants (id) ON DELETE CASCADE,
    days_before         INT NOT NULL DEFAULT 7,
    recipients          TEXT[] NOT NULL DEFAULT '{}',
    active              BOOLEAN NOT NULL DEFAULT TRUE,
    last_run_at         TIMESTAMPTZ,
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE IF EXISTS maintenance_reminder_settings;
ALTER TABLE compliance_docs
    DROP COLUMN IF EXISTS doc_type_id,
    DROP COLUMN IF EXISTS verification_status,
    DROP COLUMN IF EXISTS verified_at,
    DROP COLUMN IF EXISTS verified_by;
DROP INDEX IF EXISTS compliance_doc_types_tenant_name_uidx;
DROP TABLE IF EXISTS compliance_doc_types;
DROP INDEX IF EXISTS work_order_attachments_wo_idx;
DROP TABLE IF EXISTS work_order_attachments;
DROP INDEX IF EXISTS work_order_lines_wo_idx;
DROP TABLE IF EXISTS work_order_lines;
ALTER TABLE work_orders
    DROP COLUMN IF EXISTS vendor_id,
    DROP COLUMN IF EXISTS template_id,
    DROP COLUMN IF EXISTS approval_status,
    DROP COLUMN IF EXISTS vehicle_id,
    DROP COLUMN IF EXISTS invoice_storage_key,
    DROP COLUMN IF EXISTS invoice_name;
DROP INDEX IF EXISTS maintenance_templates_tenant_idx;
DROP TABLE IF EXISTS maintenance_templates;
DROP INDEX IF EXISTS maintenance_vendors_tenant_idx;
DROP INDEX IF EXISTS maintenance_vendors_tenant_name_uidx;
DROP TABLE IF EXISTS maintenance_vendors;
