-- +goose Up
-- O13 FS1: field-service presets + job extension (SLA / windows / customer ref).

CREATE TABLE IF NOT EXISTS field_service_presets (
    id                      TEXT PRIMARY KEY,
    tenant_id               TEXT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    name                    TEXT NOT NULL,
    industry                TEXT NOT NULL DEFAULT '',
    customer_name           TEXT NOT NULL DEFAULT '',
    priority                TEXT NOT NULL DEFAULT 'Medium',
    notes                   TEXT NOT NULL DEFAULT '',
    branch_id               TEXT NOT NULL DEFAULT '',
    sla_hours               INT NOT NULL DEFAULT 0,
    default_window_minutes  INT NOT NULL DEFAULT 0,
    stops                   JSONB NOT NULL DEFAULT '[]'::jsonb,
    active                  BOOLEAN NOT NULL DEFAULT TRUE,
    created_at              TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS field_service_presets_tenant_idx
    ON field_service_presets (tenant_id, active);

CREATE INDEX IF NOT EXISTS field_service_presets_tenant_name_idx
    ON field_service_presets (tenant_id, name);

CREATE TABLE IF NOT EXISTS field_service_job_ext (
    job_id                 TEXT PRIMARY KEY REFERENCES jobs(id) ON DELETE CASCADE,
    tenant_id              TEXT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    preset_id              TEXT NOT NULL DEFAULT '',
    sla_due_at             TIMESTAMPTZ,
    customer_ref           TEXT NOT NULL DEFAULT '',
    service_window_start   TIMESTAMPTZ,
    service_window_end     TIMESTAMPTZ,
    priority               TEXT NOT NULL DEFAULT 'Medium',
    created_at             TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at             TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS field_service_job_ext_tenant_idx
    ON field_service_job_ext (tenant_id, sla_due_at);

CREATE INDEX IF NOT EXISTS field_service_job_ext_tenant_preset_idx
    ON field_service_job_ext (tenant_id, preset_id);

-- +goose Down
DROP INDEX IF EXISTS field_service_job_ext_tenant_preset_idx;
DROP INDEX IF EXISTS field_service_job_ext_tenant_idx;
DROP TABLE IF EXISTS field_service_job_ext;
DROP INDEX IF EXISTS field_service_presets_tenant_name_idx;
DROP INDEX IF EXISTS field_service_presets_tenant_idx;
DROP TABLE IF EXISTS field_service_presets;
