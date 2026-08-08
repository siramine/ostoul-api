-- +goose Up
-- Public-SaaS D2: email verification + password-reset / invite tokens.

ALTER TABLE users
    ADD COLUMN IF NOT EXISTS email_verified_at TIMESTAMPTZ;

-- Ops-provisioned and existing active users are treated as verified.
UPDATE users
SET email_verified_at = COALESCE(email_verified_at, created_at, now())
WHERE status = 'active'
  AND email_verified_at IS NULL
  AND COALESCE(password_hash, '') <> '';

CREATE TABLE IF NOT EXISTS auth_tokens (
    id          TEXT PRIMARY KEY,
    user_id     TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    purpose     TEXT NOT NULL,
    token_hash  TEXT NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at  TIMESTAMPTZ NOT NULL,
    used_at     TIMESTAMPTZ,
    meta        JSONB NOT NULL DEFAULT '{}'::jsonb
);

CREATE UNIQUE INDEX IF NOT EXISTS auth_tokens_token_hash_uidx
    ON auth_tokens (token_hash);

CREATE INDEX IF NOT EXISTS auth_tokens_user_purpose_idx
    ON auth_tokens (user_id, purpose, created_at DESC);

-- +goose Down
DROP INDEX IF EXISTS auth_tokens_user_purpose_idx;
DROP INDEX IF EXISTS auth_tokens_token_hash_uidx;
DROP TABLE IF EXISTS auth_tokens;
ALTER TABLE users DROP COLUMN IF EXISTS email_verified_at;
