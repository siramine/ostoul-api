-- +goose Up
-- Warranty & RMA (Field Ops O2). No event bus.

CREATE TABLE IF NOT EXISTS device_warranties (
    id          TEXT PRIMARY KEY,
    tenant_id   TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    device_id   TEXT NOT NULL REFERENCES devices (id),
    starts_at   TIMESTAMPTZ NOT NULL,
    ends_at     TIMESTAMPTZ NOT NULL,
    provider    TEXT NOT NULL DEFAULT '',
    terms       TEXT NOT NULL DEFAULT '',
    status      TEXT NOT NULL DEFAULT 'active',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS device_warranties_tenant_device_idx
    ON device_warranties (tenant_id, device_id, ends_at DESC);

CREATE TABLE IF NOT EXISTS rma_cases (
    id                     TEXT PRIMARY KEY,
    tenant_id              TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    warranty_id            TEXT REFERENCES device_warranties (id),
    device_id              TEXT NOT NULL REFERENCES devices (id),
    status                 TEXT NOT NULL DEFAULT 'open',
    reason                 TEXT NOT NULL DEFAULT '',
    cost_cents             BIGINT NOT NULL DEFAULT 0,
    currency               TEXT NOT NULL DEFAULT 'MAD',
    replacement_device_id  TEXT REFERENCES devices (id),
    notes                  TEXT NOT NULL DEFAULT '',
    opened_by              TEXT NOT NULL DEFAULT '',
    created_at             TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at             TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS rma_cases_tenant_status_idx
    ON rma_cases (tenant_id, status, created_at DESC);

CREATE INDEX IF NOT EXISTS rma_cases_tenant_device_idx
    ON rma_cases (tenant_id, device_id, created_at DESC);

-- +goose Down
DROP INDEX IF EXISTS rma_cases_tenant_device_idx;
DROP INDEX IF EXISTS rma_cases_tenant_status_idx;
DROP TABLE IF EXISTS rma_cases;
DROP INDEX IF EXISTS device_warranties_tenant_device_idx;
DROP TABLE IF EXISTS device_warranties;
