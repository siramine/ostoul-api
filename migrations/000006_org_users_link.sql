-- +goose Up
-- Link catalog org_users to auth users (single identity).
ALTER TABLE org_users
    ADD COLUMN IF NOT EXISTS user_id TEXT REFERENCES users(id) ON DELETE SET NULL;

CREATE UNIQUE INDEX IF NOT EXISTS org_users_tenant_email_uidx
    ON org_users (tenant_id, email);

CREATE UNIQUE INDEX IF NOT EXISTS org_users_user_id_uidx
    ON org_users (user_id)
    WHERE user_id IS NOT NULL;

-- Backfill links for rows that already share an email with auth users.
UPDATE org_users ou
SET user_id = u.id
FROM users u
WHERE ou.email = u.email
  AND ou.user_id IS NULL;

-- +goose Down
DROP INDEX IF EXISTS org_users_user_id_uidx;
DROP INDEX IF EXISTS org_users_tenant_email_uidx;
ALTER TABLE org_users DROP COLUMN IF EXISTS user_id;
