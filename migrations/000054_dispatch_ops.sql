-- +goose Up
-- Dispatch ops (Field Ops O8): templates, recurring, failure reasons, static capacity fields.
-- No new Kafka event types; materialize/import call existing CreateJob.

CREATE TABLE IF NOT EXISTS job_templates (
    id                      TEXT PRIMARY KEY,
    tenant_id               TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    name                    TEXT NOT NULL,
    customer_name           TEXT NOT NULL DEFAULT '',
    priority                TEXT NOT NULL DEFAULT 'Medium',
    notes                   TEXT NOT NULL DEFAULT '',
    branch_id               TEXT NOT NULL DEFAULT '',
    required_payload_kg     DOUBLE PRECISION NOT NULL DEFAULT 0,
    required_license_class  TEXT NOT NULL DEFAULT '',
    stops_json              JSONB NOT NULL DEFAULT '[]'::jsonb,
    active                  BOOLEAN NOT NULL DEFAULT TRUE,
    created_at              TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS job_templates_tenant_idx
    ON job_templates (tenant_id, active, name);

CREATE TABLE IF NOT EXISTS job_recurring_schedules (
    id              TEXT PRIMARY KEY,
    tenant_id       TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    template_id     TEXT NOT NULL REFERENCES job_templates (id) ON DELETE CASCADE,
    name            TEXT NOT NULL DEFAULT '',
    interval_days   INT NOT NULL DEFAULT 7,
    next_run_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    active          BOOLEAN NOT NULL DEFAULT TRUE,
    last_run_at     TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS job_recurring_schedules_due_idx
    ON job_recurring_schedules (active, next_run_at)
    WHERE active = TRUE;

CREATE TABLE IF NOT EXISTS job_failure_reasons (
    id          TEXT PRIMARY KEY,
    tenant_id   TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    code        TEXT NOT NULL,
    label       TEXT NOT NULL,
    active      BOOLEAN NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS job_failure_reasons_tenant_code_uidx
    ON job_failure_reasons (tenant_id, lower(code));

ALTER TABLE jobs
    ADD COLUMN IF NOT EXISTS template_id TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS required_payload_kg DOUBLE PRECISION NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS required_license_class TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS failure_reason_code TEXT NOT NULL DEFAULT '';

ALTER TABLE vehicles
    ADD COLUMN IF NOT EXISTS payload_capacity_kg DOUBLE PRECISION NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE vehicles DROP COLUMN IF EXISTS payload_capacity_kg;
ALTER TABLE jobs
    DROP COLUMN IF EXISTS template_id,
    DROP COLUMN IF EXISTS required_payload_kg,
    DROP COLUMN IF EXISTS required_license_class,
    DROP COLUMN IF EXISTS failure_reason_code;
DROP INDEX IF EXISTS job_failure_reasons_tenant_code_uidx;
DROP TABLE IF EXISTS job_failure_reasons;
DROP INDEX IF EXISTS job_recurring_schedules_due_idx;
DROP TABLE IF EXISTS job_recurring_schedules;
DROP INDEX IF EXISTS job_templates_tenant_idx;
DROP TABLE IF EXISTS job_templates;
