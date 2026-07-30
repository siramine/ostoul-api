-- +goose Up
-- Phase 4: multi-org memberships, SSO discovery URLs, driver messages.

INSERT INTO tenants (id, name, plan) VALUES
    ('org_demo', 'Demo Logistics', 'Starter')
ON CONFLICT (id) DO NOTHING;

INSERT INTO tenant_memberships (tenant_id, user_id, role)
SELECT 'org_demo', u.id, 'Admin'
FROM users u
WHERE u.email IN (
    'admin@atlas-transport.ma',
    'dispatcher@atlas-transport.ma'
)
ON CONFLICT (tenant_id, user_id) DO NOTHING;

ALTER TABLE sso_connections
    ADD COLUMN IF NOT EXISTS metadata_url TEXT NOT NULL DEFAULT '';
ALTER TABLE sso_connections
    ADD COLUMN IF NOT EXISTS scim_base_url TEXT NOT NULL DEFAULT '';

-- Seed Entra-style discovery so Test can hit a real public OIDC document.
UPDATE sso_connections
SET metadata_url = 'https://login.microsoftonline.com/common/v2.0/.well-known/openid-configuration'
WHERE id = 'seed_sso_1' AND (metadata_url = '' OR metadata_url IS NULL);

CREATE TABLE IF NOT EXISTS driver_messages (
    id          TEXT PRIMARY KEY,
    tenant_id   TEXT NOT NULL,
    driver_id   TEXT NOT NULL,
    body        TEXT NOT NULL,
    channel     TEXT NOT NULL DEFAULT 'log',
    status      TEXT NOT NULL DEFAULT 'recorded',
    created_by  TEXT NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS driver_messages_driver_idx
    ON driver_messages (tenant_id, driver_id, created_at DESC);

-- +goose Down
DROP TABLE IF EXISTS driver_messages;
ALTER TABLE sso_connections DROP COLUMN IF EXISTS scim_base_url;
ALTER TABLE sso_connections DROP COLUMN IF EXISTS metadata_url;
DELETE FROM tenant_memberships WHERE tenant_id = 'org_demo';
DELETE FROM tenants WHERE id = 'org_demo';
