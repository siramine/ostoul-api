-- +goose Up
-- I7 ScaleHard: DLQ operator columns + viewer seed user

ALTER TABLE event_dlq
    ADD COLUMN IF NOT EXISTS status TEXT NOT NULL DEFAULT 'pending',
    ADD COLUMN IF NOT EXISTS consumer_name TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS resolved_at TIMESTAMPTZ;

CREATE INDEX IF NOT EXISTS event_dlq_status_created_idx
    ON event_dlq (status, created_at DESC);

-- Viewer (password: password) — same bcrypt as dispatcher seed
INSERT INTO users (id, email, name, password_hash, status) VALUES (
    'user_viewer',
    'viewer@atlas-transport.ma',
    'Younes Benali',
    '$2a$10$TLTrwUuv7FeKDHFE8mQby.CU1I12jarBrpNS2pTfrDAnHfonPZhHu',
    'active'
) ON CONFLICT (id) DO NOTHING;

INSERT INTO tenant_memberships (tenant_id, user_id, role) VALUES
    ('org_atlas', 'user_viewer', 'Viewer')
ON CONFLICT DO NOTHING;

INSERT INTO org_users (id, tenant_id, user_id, name, email, role, status, mfa, last_active)
VALUES (
    'user_viewer',
    'org_atlas',
    'user_viewer',
    'Younes Benali',
    'viewer@atlas-transport.ma',
    'Viewer',
    'active',
    false,
    'now'
)
ON CONFLICT (id) DO UPDATE SET
    user_id = EXCLUDED.user_id,
    role = EXCLUDED.role,
    status = EXCLUDED.status;

-- Admin seed for local RBAC checks (password: password)
INSERT INTO users (id, email, name, password_hash, status) VALUES (
    'user_admin',
    'admin@atlas-transport.ma',
    'Ostoul Admin',
    '$2a$10$TLTrwUuv7FeKDHFE8mQby.CU1I12jarBrpNS2pTfrDAnHfonPZhHu',
    'active'
) ON CONFLICT (id) DO NOTHING;

INSERT INTO tenant_memberships (tenant_id, user_id, role) VALUES
    ('org_atlas', 'user_admin', 'Admin')
ON CONFLICT DO NOTHING;

INSERT INTO org_users (id, tenant_id, user_id, name, email, role, status, mfa, last_active)
VALUES (
    'user_admin',
    'org_atlas',
    'user_admin',
    'Ostoul Admin',
    'admin@atlas-transport.ma',
    'Admin',
    'active',
    true,
    'now'
)
ON CONFLICT (id) DO UPDATE SET
    user_id = EXCLUDED.user_id,
    role = EXCLUDED.role,
    status = EXCLUDED.status;

-- +goose Down
DELETE FROM org_users WHERE id IN ('user_viewer', 'user_admin');
DELETE FROM tenant_memberships WHERE user_id IN ('user_viewer', 'user_admin');
DELETE FROM users WHERE id IN ('user_viewer', 'user_admin');
DROP INDEX IF EXISTS event_dlq_status_created_idx;
ALTER TABLE event_dlq
    DROP COLUMN IF EXISTS resolved_at,
    DROP COLUMN IF EXISTS consumer_name,
    DROP COLUMN IF EXISTS status;
