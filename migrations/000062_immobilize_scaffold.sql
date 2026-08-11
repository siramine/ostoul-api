-- +goose Up
-- Shared immobilize scaffold (O12 R0): requests + tenant policy + device capability (D5).

ALTER TABLE device_models
    ADD COLUMN IF NOT EXISTS cap_immobilize BOOLEAN NOT NULL DEFAULT FALSE;

CREATE TABLE IF NOT EXISTS immobilize_tenant_policy (
    tenant_id            TEXT PRIMARY KEY REFERENCES tenants (id) ON DELETE CASCADE,
    two_person_required  BOOLEAN NOT NULL DEFAULT FALSE,
    school_allowed       BOOLEAN NOT NULL DEFAULT FALSE,
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS immobilize_requests (
    id                 TEXT PRIMARY KEY,
    tenant_id          TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    vehicle_id         TEXT NOT NULL,
    agreement_id       TEXT NOT NULL DEFAULT '',
    reason             TEXT NOT NULL DEFAULT '',
    status             TEXT NOT NULL,
    requester_user_id  TEXT NOT NULL DEFAULT '',
    approver_user_id   TEXT NOT NULL DEFAULT '',
    rejector_user_id   TEXT NOT NULL DEFAULT '',
    restorer_user_id   TEXT NOT NULL DEFAULT '',
    speed_kmh_at_request DOUBLE PRECISION,
    speed_kmh_at_approve DOUBLE PRECISION,
    command_id         TEXT NOT NULL DEFAULT '',
    command_stubbed    BOOLEAN NOT NULL DEFAULT FALSE,
    failure_reason     TEXT NOT NULL DEFAULT '',
    rejected_reason    TEXT NOT NULL DEFAULT '',
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    approved_at        TIMESTAMPTZ,
    rejected_at        TIMESTAMPTZ,
    acked_at           TIMESTAMPTZ,
    restored_at        TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS immobilize_requests_tenant_created_idx
    ON immobilize_requests (tenant_id, created_at DESC);

CREATE INDEX IF NOT EXISTS immobilize_requests_tenant_vehicle_idx
    ON immobilize_requests (tenant_id, vehicle_id, created_at DESC);

CREATE INDEX IF NOT EXISTS immobilize_requests_tenant_status_idx
    ON immobilize_requests (tenant_id, status, created_at DESC);

CREATE INDEX IF NOT EXISTS immobilize_requests_tenant_agreement_idx
    ON immobilize_requests (tenant_id, agreement_id)
    WHERE agreement_id <> '';

-- +goose Down
DROP INDEX IF EXISTS immobilize_requests_tenant_agreement_idx;
DROP INDEX IF EXISTS immobilize_requests_tenant_status_idx;
DROP INDEX IF EXISTS immobilize_requests_tenant_vehicle_idx;
DROP INDEX IF EXISTS immobilize_requests_tenant_created_idx;
DROP TABLE IF EXISTS immobilize_requests;
DROP TABLE IF EXISTS immobilize_tenant_policy;
ALTER TABLE device_models DROP COLUMN IF EXISTS cap_immobilize;
