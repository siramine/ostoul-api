-- +goose Up
-- COMP-12 tenant-scoped support break-glass grants (enterprise governance).

CREATE TABLE IF NOT EXISTS break_glass_grants (
    id                  TEXT PRIMARY KEY,
    tenant_id           TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    target_user_id      TEXT NOT NULL,
    granted_by_user_id  TEXT NOT NULL,
    reason              TEXT NOT NULL,
    status              TEXT NOT NULL DEFAULT 'active',
    starts_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at          TIMESTAMPTZ NOT NULL,
    revoked_at          TIMESTAMPTZ,
    revoked_by_user_id  TEXT NOT NULL DEFAULT '',
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS break_glass_grants_one_active_uidx
    ON break_glass_grants (tenant_id, target_user_id)
    WHERE status = 'active';

CREATE INDEX IF NOT EXISTS break_glass_grants_tenant_status_idx
    ON break_glass_grants (tenant_id, status, expires_at DESC);

CREATE INDEX IF NOT EXISTS break_glass_grants_tenant_target_idx
    ON break_glass_grants (tenant_id, target_user_id, created_at DESC);

-- +goose Down
DROP INDEX IF EXISTS break_glass_grants_tenant_target_idx;
DROP INDEX IF EXISTS break_glass_grants_tenant_status_idx;
DROP INDEX IF EXISTS break_glass_grants_one_active_uidx;
DROP TABLE IF EXISTS break_glass_grants;
