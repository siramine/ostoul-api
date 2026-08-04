-- +goose Up
-- Fuel-card CSV import: supplier column mappings and import staging records.

CREATE TABLE IF NOT EXISTS fuel_supplier_mappings (
    id             TEXT PRIMARY KEY,
    tenant_id      TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    supplier_name  TEXT NOT NULL,
    column_map     JSONB NOT NULL DEFAULT '{}',
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, supplier_name)
);

CREATE INDEX IF NOT EXISTS fuel_supplier_mappings_tenant_idx
    ON fuel_supplier_mappings (tenant_id, supplier_name);

CREATE TABLE IF NOT EXISTS fuel_imports (
    id           TEXT PRIMARY KEY,
    tenant_id    TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    mapping_id   TEXT REFERENCES fuel_supplier_mappings (id) ON DELETE SET NULL,
    status       TEXT NOT NULL DEFAULT 'preview',
    file_key     TEXT NOT NULL DEFAULT '',
    stats        JSONB NOT NULL DEFAULT '{}',
    errors       JSONB NOT NULL DEFAULT '[]',
    dry_run      BOOLEAN NOT NULL DEFAULT true,
    created_by   TEXT NOT NULL DEFAULT '',
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS fuel_imports_tenant_created_idx
    ON fuel_imports (tenant_id, created_at DESC);

-- +goose Down
DROP INDEX IF EXISTS fuel_imports_tenant_created_idx;
DROP TABLE IF EXISTS fuel_imports;
DROP INDEX IF EXISTS fuel_supplier_mappings_tenant_idx;
DROP TABLE IF EXISTS fuel_supplier_mappings;
