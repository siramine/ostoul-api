-- +goose Up
-- O12 S2b: refresh tokens, guardian magic-link challenges, push token store.

CREATE TABLE IF NOT EXISTS auth_refresh_tokens (
    id            TEXT PRIMARY KEY,
    tenant_id     TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    subject_type  TEXT NOT NULL,
    subject_id    TEXT NOT NULL,
    token_hash    TEXT NOT NULL,
    expires_at    TIMESTAMPTZ NOT NULL,
    revoked_at    TIMESTAMPTZ,
    replaced_by   TEXT,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_used_at  TIMESTAMPTZ,
    meta          JSONB NOT NULL DEFAULT '{}'::jsonb,
    CONSTRAINT auth_refresh_tokens_subject_type_chk
        CHECK (subject_type IN ('user', 'guardian'))
);

CREATE UNIQUE INDEX IF NOT EXISTS auth_refresh_tokens_token_hash_uidx
    ON auth_refresh_tokens (token_hash);

CREATE INDEX IF NOT EXISTS auth_refresh_tokens_subject_idx
    ON auth_refresh_tokens (subject_type, subject_id, created_at DESC);

CREATE INDEX IF NOT EXISTS auth_refresh_tokens_tenant_idx
    ON auth_refresh_tokens (tenant_id, expires_at);

CREATE TABLE IF NOT EXISTS school_guardian_auth_challenges (
    id            TEXT PRIMARY KEY,
    tenant_id     TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    guardian_id   TEXT NOT NULL REFERENCES school_guardians (id) ON DELETE CASCADE,
    purpose       TEXT NOT NULL DEFAULT 'magic_link',
    token_hash    TEXT NOT NULL,
    expires_at    TIMESTAMPTZ NOT NULL,
    used_at       TIMESTAMPTZ,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    meta          JSONB NOT NULL DEFAULT '{}'::jsonb
);

CREATE UNIQUE INDEX IF NOT EXISTS school_guardian_auth_challenges_hash_uidx
    ON school_guardian_auth_challenges (token_hash);

CREATE INDEX IF NOT EXISTS school_guardian_auth_challenges_guardian_idx
    ON school_guardian_auth_challenges (tenant_id, guardian_id, created_at DESC);

ALTER TABLE school_guardians
    ADD COLUMN IF NOT EXISTS last_invited_at TIMESTAMPTZ;

CREATE TABLE IF NOT EXISTS mobile_push_tokens (
    id            TEXT PRIMARY KEY,
    tenant_id     TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    subject_type  TEXT NOT NULL,
    subject_id    TEXT NOT NULL,
    platform      TEXT NOT NULL,
    token         TEXT NOT NULL,
    app_id        TEXT NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT mobile_push_tokens_subject_type_chk
        CHECK (subject_type IN ('driver_user', 'guardian')),
    CONSTRAINT mobile_push_tokens_platform_chk
        CHECK (platform IN ('ios', 'android')),
    CONSTRAINT mobile_push_tokens_app_id_chk
        CHECK (app_id IN ('school_driver', 'school_parent'))
);

CREATE UNIQUE INDEX IF NOT EXISTS mobile_push_tokens_tenant_app_token_uidx
    ON mobile_push_tokens (tenant_id, app_id, token);

CREATE INDEX IF NOT EXISTS mobile_push_tokens_subject_idx
    ON mobile_push_tokens (tenant_id, subject_type, subject_id);

-- +goose Down
DROP INDEX IF EXISTS mobile_push_tokens_subject_idx;
DROP INDEX IF EXISTS mobile_push_tokens_tenant_app_token_uidx;
DROP TABLE IF EXISTS mobile_push_tokens;
ALTER TABLE school_guardians DROP COLUMN IF EXISTS last_invited_at;
DROP INDEX IF EXISTS school_guardian_auth_challenges_guardian_idx;
DROP INDEX IF EXISTS school_guardian_auth_challenges_hash_uidx;
DROP TABLE IF EXISTS school_guardian_auth_challenges;
DROP INDEX IF EXISTS auth_refresh_tokens_tenant_idx;
DROP INDEX IF EXISTS auth_refresh_tokens_subject_idx;
DROP INDEX IF EXISTS auth_refresh_tokens_token_hash_uidx;
DROP TABLE IF EXISTS auth_refresh_tokens;
