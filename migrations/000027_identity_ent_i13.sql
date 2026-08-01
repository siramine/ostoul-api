-- +goose Up
-- I13 IdentityEnt: JIT defaults, SCIM token, JWT denylist / revoke-all.

ALTER TABLE sso_connections
    ADD COLUMN IF NOT EXISTS default_role TEXT NOT NULL DEFAULT 'Viewer',
    ADD COLUMN IF NOT EXISTS scim_token_hash TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS scim_token_prefix TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS scim_token_created_at TIMESTAMPTZ;

CREATE INDEX IF NOT EXISTS sso_connections_scim_prefix_idx
    ON sso_connections (scim_token_prefix)
    WHERE scim_token_hash <> '' AND scim_token_prefix <> '';

CREATE TABLE IF NOT EXISTS jwt_denylist (
    jti TEXT PRIMARY KEY,
    user_id TEXT NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS jwt_denylist_expires_idx ON jwt_denylist (expires_at);
CREATE INDEX IF NOT EXISTS jwt_denylist_user_idx ON jwt_denylist (user_id);

CREATE TABLE IF NOT EXISTS jwt_user_revocations (
    user_id TEXT PRIMARY KEY,
    revoked_before TIMESTAMPTZ NOT NULL
);

-- +goose Down
DROP TABLE IF EXISTS jwt_user_revocations;
DROP INDEX IF EXISTS jwt_denylist_user_idx;
DROP INDEX IF EXISTS jwt_denylist_expires_idx;
DROP TABLE IF EXISTS jwt_denylist;
DROP INDEX IF EXISTS sso_connections_scim_prefix_idx;
ALTER TABLE sso_connections
    DROP COLUMN IF EXISTS scim_token_created_at,
    DROP COLUMN IF EXISTS scim_token_prefix,
    DROP COLUMN IF EXISTS scim_token_hash,
    DROP COLUMN IF EXISTS default_role;
