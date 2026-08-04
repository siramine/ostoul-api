-- +goose Up
-- Device installation and provisioning workflow sessions.

CREATE TABLE IF NOT EXISTS installation_sessions (
    id                 TEXT PRIMARY KEY,
    tenant_id          TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    device_id          TEXT NOT NULL REFERENCES devices (id),
    vehicle_id         TEXT REFERENCES vehicles (id),
    installer_user_id  TEXT NOT NULL DEFAULT '',
    status             TEXT NOT NULL DEFAULT 'draft',
    started_at         TIMESTAMPTZ,
    finished_at        TIMESTAMPTZ,
    lat                DOUBLE PRECISION,
    lng                DOUBLE PRECISION,
    notes              TEXT NOT NULL DEFAULT '',
    report_key         TEXT NOT NULL DEFAULT '',
    checklist          JSONB NOT NULL DEFAULT '[]',
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS installation_sessions_tenant_status_idx
    ON installation_sessions (tenant_id, status, created_at DESC);

CREATE INDEX IF NOT EXISTS installation_sessions_tenant_device_idx
    ON installation_sessions (tenant_id, device_id, created_at DESC);

-- +goose Down
DROP INDEX IF EXISTS installation_sessions_tenant_device_idx;
DROP INDEX IF EXISTS installation_sessions_tenant_status_idx;
DROP TABLE IF EXISTS installation_sessions;
