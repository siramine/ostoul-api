-- +goose Up
-- IPC W2: TOTP MFA source of truth + tenant require policy.
-- org_users.mfa remains a derived cache only; do not treat it as enrollment SoT.

CREATE TABLE IF NOT EXISTS user_mfa (
    user_id           TEXT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    secret_encrypted  TEXT NOT NULL,
    enabled_at        TIMESTAMPTZ,
    backup_codes_hash TEXT[] NOT NULL DEFAULT '{}',
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS user_mfa_enabled_idx
    ON user_mfa (user_id)
    WHERE enabled_at IS NOT NULL;

ALTER TABLE tenants
    ADD COLUMN IF NOT EXISTS mfa_required BOOLEAN NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE tenants DROP COLUMN IF EXISTS mfa_required;
DROP INDEX IF EXISTS user_mfa_enabled_idx;
DROP TABLE IF EXISTS user_mfa;
