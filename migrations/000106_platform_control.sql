-- +goose Up
-- Phase 0 platform control: operator identity, audit, tenant locale columns (ADR-0016).

CREATE TABLE IF NOT EXISTS platform_operators (
    id              TEXT PRIMARY KEY,
    email           TEXT NOT NULL,
    name            TEXT NOT NULL,
    password_hash   TEXT NOT NULL,
    roles           TEXT[] NOT NULL DEFAULT '{}',
    status          TEXT NOT NULL DEFAULT 'active',
    mfa_secret      TEXT NOT NULL DEFAULT '',
    mfa_enabled     BOOLEAN NOT NULL DEFAULT false,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_login_at   TIMESTAMPTZ,
    CONSTRAINT platform_operators_status_chk
        CHECK (status IN ('active', 'disabled'))
);

CREATE UNIQUE INDEX IF NOT EXISTS platform_operators_email_uidx
    ON platform_operators (lower(email));

CREATE TABLE IF NOT EXISTS platform_refresh_tokens (
    id            TEXT PRIMARY KEY,
    operator_id   TEXT NOT NULL REFERENCES platform_operators (id) ON DELETE CASCADE,
    token_hash    TEXT NOT NULL,
    expires_at    TIMESTAMPTZ NOT NULL,
    revoked_at    TIMESTAMPTZ,
    ip            TEXT NOT NULL DEFAULT '',
    user_agent    TEXT NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_used_at  TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS platform_refresh_tokens_token_hash_uidx
    ON platform_refresh_tokens (token_hash);

CREATE INDEX IF NOT EXISTS platform_refresh_tokens_operator_idx
    ON platform_refresh_tokens (operator_id, created_at DESC);

CREATE TABLE IF NOT EXISTS platform_token_denylist (
    jti        TEXT PRIMARY KEY,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS platform_token_denylist_expires_idx
    ON platform_token_denylist (expires_at);

CREATE TABLE IF NOT EXISTS platform_audit_entries (
    id               TEXT PRIMARY KEY,
    operator_id      TEXT NOT NULL,
    operator_email   TEXT NOT NULL DEFAULT '',
    action           TEXT NOT NULL,
    target_tenant_id TEXT NOT NULL DEFAULT '',
    target_resource  TEXT NOT NULL DEFAULT '',
    reason           TEXT NOT NULL DEFAULT '',
    before_data      JSONB,
    after_data       JSONB,
    ip               TEXT NOT NULL DEFAULT '',
    user_agent       TEXT NOT NULL DEFAULT '',
    request_id       TEXT NOT NULL DEFAULT '',
    occurred_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS platform_audit_entries_occurred_idx
    ON platform_audit_entries (occurred_at DESC);

CREATE INDEX IF NOT EXISTS platform_audit_entries_operator_idx
    ON platform_audit_entries (operator_id, occurred_at DESC);

CREATE INDEX IF NOT EXISTS platform_audit_entries_tenant_idx
    ON platform_audit_entries (target_tenant_id, occurred_at DESC)
    WHERE target_tenant_id <> '';

ALTER TABLE tenants
    ADD COLUMN IF NOT EXISTS country_code   TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS timezone       TEXT NOT NULL DEFAULT 'UTC',
    ADD COLUMN IF NOT EXISTS internal_notes TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE tenants
    DROP COLUMN IF EXISTS internal_notes,
    DROP COLUMN IF EXISTS timezone,
    DROP COLUMN IF EXISTS country_code;

DROP INDEX IF EXISTS platform_audit_entries_tenant_idx;
DROP INDEX IF EXISTS platform_audit_entries_operator_idx;
DROP INDEX IF EXISTS platform_audit_entries_occurred_idx;
DROP TABLE IF EXISTS platform_audit_entries;

DROP INDEX IF EXISTS platform_token_denylist_expires_idx;
DROP TABLE IF EXISTS platform_token_denylist;

DROP INDEX IF EXISTS platform_refresh_tokens_operator_idx;
DROP INDEX IF EXISTS platform_refresh_tokens_token_hash_uidx;
DROP TABLE IF EXISTS platform_refresh_tokens;

DROP INDEX IF EXISTS platform_operators_email_uidx;
DROP TABLE IF EXISTS platform_operators;
