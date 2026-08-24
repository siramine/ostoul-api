-- +goose Up
-- Phase 7: time-limited platform support sessions (ADR-0016 amendment).
-- Scoped read proxies only — never mint aud=ostoul tenant JWTs.

CREATE TABLE IF NOT EXISTS platform_support_sessions (
    id                      TEXT PRIMARY KEY,
    operator_id             TEXT NOT NULL REFERENCES platform_operators (id),
    tenant_id               TEXT NOT NULL REFERENCES tenants (id),
    reason                  TEXT NOT NULL,
    status                  TEXT NOT NULL DEFAULT 'active',
    starts_at               TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at              TIMESTAMPTZ NOT NULL,
    ended_at                TIMESTAMPTZ,
    ended_by_operator_id    TEXT NOT NULL DEFAULT '',
    tenant_approval_ref     TEXT NOT NULL DEFAULT '',
    start_audit_id          TEXT NOT NULL DEFAULT '',
    end_audit_id            TEXT NOT NULL DEFAULT '',
    created_at              TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT platform_support_sessions_status_chk
        CHECK (status IN ('active', 'ended', 'expired'))
);

-- At most one active session per operator (banner + trust boundary simplicity).
CREATE UNIQUE INDEX IF NOT EXISTS platform_support_sessions_one_active_per_operator_uidx
    ON platform_support_sessions (operator_id)
    WHERE status = 'active';

CREATE INDEX IF NOT EXISTS platform_support_sessions_operator_idx
    ON platform_support_sessions (operator_id, created_at DESC);

CREATE INDEX IF NOT EXISTS platform_support_sessions_tenant_idx
    ON platform_support_sessions (tenant_id, created_at DESC);

CREATE INDEX IF NOT EXISTS platform_support_sessions_status_expires_idx
    ON platform_support_sessions (status, expires_at);

-- +goose Down
DROP INDEX IF EXISTS platform_support_sessions_status_expires_idx;
DROP INDEX IF EXISTS platform_support_sessions_tenant_idx;
DROP INDEX IF EXISTS platform_support_sessions_operator_idx;
DROP INDEX IF EXISTS platform_support_sessions_one_active_per_operator_uidx;
DROP TABLE IF EXISTS platform_support_sessions;
