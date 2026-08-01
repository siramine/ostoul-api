-- +goose Up
-- I8 Commercial: plan entitlements surface, SSO login client fields, GDPR worker columns.

CREATE TABLE IF NOT EXISTS subscriptions (
    tenant_id  TEXT PRIMARY KEY,
    plan       TEXT NOT NULL DEFAULT 'starter',
    status     TEXT NOT NULL DEFAULT 'active',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Mirror existing tenant.plan into subscriptions (source of truth remains tenants.plan for now).
INSERT INTO subscriptions (tenant_id, plan, status)
SELECT id, lower(plan), 'active' FROM tenants
ON CONFLICT (tenant_id) DO NOTHING;

ALTER TABLE sso_connections
    ADD COLUMN IF NOT EXISTS client_id TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS client_secret TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS redirect_uri TEXT NOT NULL DEFAULT '';

CREATE INDEX IF NOT EXISTS sso_connections_domain_idx
    ON sso_connections (lower(domain))
    WHERE status IN ('active', 'connected') AND domain <> '';

ALTER TABLE gdpr_requests
    ADD COLUMN IF NOT EXISTS error TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS result_summary TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS processed_at TIMESTAMPTZ;

CREATE INDEX IF NOT EXISTS gdpr_requests_pending_idx
    ON gdpr_requests (status, requested)
    WHERE status IN ('queued', 'processing');

-- +goose Down
DROP INDEX IF EXISTS gdpr_requests_pending_idx;
ALTER TABLE gdpr_requests
    DROP COLUMN IF EXISTS processed_at,
    DROP COLUMN IF EXISTS result_summary,
    DROP COLUMN IF EXISTS error;
DROP INDEX IF EXISTS sso_connections_domain_idx;
ALTER TABLE sso_connections
    DROP COLUMN IF EXISTS redirect_uri,
    DROP COLUMN IF EXISTS client_secret,
    DROP COLUMN IF EXISTS client_id;
DROP TABLE IF EXISTS subscriptions;
