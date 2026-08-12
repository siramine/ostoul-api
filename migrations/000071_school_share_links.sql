-- +goose Up
-- O12 follow-up: tokenized parent-without-app share links (not job tracking_links).

CREATE TABLE IF NOT EXISTS school_share_links (
    id            TEXT PRIMARY KEY,
    tenant_id     TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    student_id    TEXT NOT NULL REFERENCES school_students (id) ON DELETE CASCADE,
    guardian_id   TEXT NOT NULL DEFAULT '',
    token_hash    TEXT NOT NULL,
    label         TEXT NOT NULL DEFAULT '',
    precision_m   INT NOT NULL DEFAULT 200,
    expires_at    TIMESTAMPTZ NOT NULL,
    revoked_at    TIMESTAMPTZ,
    last_viewed_at TIMESTAMPTZ,
    created_by    TEXT NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT school_share_links_precision_chk
        CHECK (precision_m >= 50 AND precision_m <= 1000)
);

CREATE UNIQUE INDEX IF NOT EXISTS school_share_links_token_hash_uidx
    ON school_share_links (token_hash);

CREATE INDEX IF NOT EXISTS school_share_links_student_idx
    ON school_share_links (tenant_id, student_id, created_at DESC);

-- +goose Down
DROP INDEX IF EXISTS school_share_links_student_idx;
DROP INDEX IF EXISTS school_share_links_token_hash_uidx;
DROP TABLE IF EXISTS school_share_links;
