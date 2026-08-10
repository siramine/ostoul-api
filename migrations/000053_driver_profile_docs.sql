-- +goose Up
-- Driver profile documents & expiry reminders (Field Ops O7).
-- No Kafka; licence/document expiry emails via API ticker + SMTP.

ALTER TABLE drivers
    ADD COLUMN IF NOT EXISTS employee_id TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS employment_status TEXT NOT NULL DEFAULT 'active',
    ADD COLUMN IF NOT EXISTS email TEXT NOT NULL DEFAULT '';

CREATE TABLE IF NOT EXISTS driver_documents (
    id            TEXT PRIMARY KEY,
    tenant_id     TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    driver_id     TEXT NOT NULL REFERENCES drivers (id) ON DELETE CASCADE,
    kind          TEXT NOT NULL DEFAULT 'other',
    label         TEXT NOT NULL DEFAULT '',
    expiry        TEXT NOT NULL DEFAULT '',
    storage_key   TEXT NOT NULL DEFAULT '',
    original_name TEXT NOT NULL DEFAULT '',
    mime_type     TEXT NOT NULL DEFAULT '',
    size_bytes    BIGINT NOT NULL DEFAULT 0,
    notes         TEXT NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS driver_documents_driver_idx
    ON driver_documents (tenant_id, driver_id);

CREATE INDEX IF NOT EXISTS driver_documents_expiry_idx
    ON driver_documents (tenant_id, expiry)
    WHERE expiry <> '';

CREATE TABLE IF NOT EXISTS driver_training (
    id            TEXT PRIMARY KEY,
    tenant_id     TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    driver_id     TEXT NOT NULL REFERENCES drivers (id) ON DELETE CASCADE,
    course_name   TEXT NOT NULL,
    provider      TEXT NOT NULL DEFAULT '',
    completed_at  TEXT NOT NULL DEFAULT '',
    expires_at    TEXT NOT NULL DEFAULT '',
    notes         TEXT NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS driver_training_driver_idx
    ON driver_training (tenant_id, driver_id);

CREATE TABLE IF NOT EXISTS driver_incidents (
    id            TEXT PRIMARY KEY,
    tenant_id     TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    driver_id     TEXT NOT NULL REFERENCES drivers (id) ON DELETE CASCADE,
    occurred_at   TEXT NOT NULL DEFAULT '',
    severity      TEXT NOT NULL DEFAULT 'medium',
    category      TEXT NOT NULL DEFAULT 'other',
    description   TEXT NOT NULL DEFAULT '',
    status        TEXT NOT NULL DEFAULT 'open',
    notes         TEXT NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS driver_incidents_driver_idx
    ON driver_incidents (tenant_id, driver_id);

CREATE TABLE IF NOT EXISTS driver_reminder_settings (
    tenant_id           TEXT PRIMARY KEY REFERENCES tenants (id) ON DELETE CASCADE,
    days_before         INT NOT NULL DEFAULT 30,
    recipients          TEXT[] NOT NULL DEFAULT '{}',
    active              BOOLEAN NOT NULL DEFAULT TRUE,
    last_run_at         TIMESTAMPTZ,
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE IF EXISTS driver_reminder_settings;
DROP INDEX IF EXISTS driver_incidents_driver_idx;
DROP TABLE IF EXISTS driver_incidents;
DROP INDEX IF EXISTS driver_training_driver_idx;
DROP TABLE IF EXISTS driver_training;
DROP INDEX IF EXISTS driver_documents_expiry_idx;
DROP INDEX IF EXISTS driver_documents_driver_idx;
DROP TABLE IF EXISTS driver_documents;
ALTER TABLE drivers
    DROP COLUMN IF EXISTS employee_id,
    DROP COLUMN IF EXISTS employment_status,
    DROP COLUMN IF EXISTS email;
