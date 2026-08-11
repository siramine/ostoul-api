-- +goose Up
-- O12 R5: rental stolen cases linked to optional immobilize requests.

CREATE TABLE IF NOT EXISTS rental_stolen_cases (
    id                     TEXT PRIMARY KEY,
    tenant_id              TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    agreement_id           TEXT NOT NULL,
    vehicle_id             TEXT NOT NULL DEFAULT '',
    customer_id            TEXT NOT NULL DEFAULT '',
    status                 TEXT NOT NULL,
    notes                  TEXT NOT NULL DEFAULT '',
    police_ref             TEXT NOT NULL DEFAULT '',
    immobilize_request_id  TEXT NOT NULL DEFAULT '',
    alert_id               TEXT NOT NULL DEFAULT '',
    declared_by            TEXT NOT NULL DEFAULT '',
    resolved_by            TEXT NOT NULL DEFAULT '',
    resolution             TEXT NOT NULL DEFAULT '',
    declared_at            TIMESTAMPTZ NOT NULL DEFAULT now(),
    resolved_at            TIMESTAMPTZ,
    created_at             TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at             TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS rental_stolen_cases_tenant_declared_idx
    ON rental_stolen_cases (tenant_id, declared_at DESC);

CREATE INDEX IF NOT EXISTS rental_stolen_cases_tenant_status_idx
    ON rental_stolen_cases (tenant_id, status, declared_at DESC);

CREATE INDEX IF NOT EXISTS rental_stolen_cases_tenant_agreement_idx
    ON rental_stolen_cases (tenant_id, agreement_id, declared_at DESC);

CREATE UNIQUE INDEX IF NOT EXISTS rental_stolen_cases_open_agreement_uidx
    ON rental_stolen_cases (tenant_id, agreement_id)
    WHERE status = 'open';

-- +goose Down
DROP INDEX IF EXISTS rental_stolen_cases_open_agreement_uidx;
DROP INDEX IF EXISTS rental_stolen_cases_tenant_agreement_idx;
DROP INDEX IF EXISTS rental_stolen_cases_tenant_status_idx;
DROP INDEX IF EXISTS rental_stolen_cases_tenant_declared_idx;
DROP TABLE IF EXISTS rental_stolen_cases;
