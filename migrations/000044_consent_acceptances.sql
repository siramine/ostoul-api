-- +goose Up
-- Record Terms/Privacy acceptance at self-serve signup (Tier C legal honesty).

CREATE TABLE IF NOT EXISTS consent_acceptances (
    id          TEXT PRIMARY KEY,
    tenant_id   TEXT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    user_id     TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    document    TEXT NOT NULL,
    version     TEXT NOT NULL,
    accepted_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ip          TEXT NOT NULL DEFAULT '',
    user_agent  TEXT NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS consent_acceptances_tenant_idx
    ON consent_acceptances (tenant_id, accepted_at DESC);

CREATE INDEX IF NOT EXISTS consent_acceptances_user_idx
    ON consent_acceptances (user_id, document, accepted_at DESC);

-- +goose Down
DROP INDEX IF EXISTS consent_acceptances_user_idx;
DROP INDEX IF EXISTS consent_acceptances_tenant_idx;
DROP TABLE IF EXISTS consent_acceptances;
