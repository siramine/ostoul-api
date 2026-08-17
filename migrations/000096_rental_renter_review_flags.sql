-- +goose Up
-- Renter history RH4: review flags for admin moderation.

CREATE TABLE IF NOT EXISTS rental_renter_review_flags (
    id          TEXT PRIMARY KEY,
    tenant_id   TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    review_id   TEXT NOT NULL REFERENCES rental_renter_reviews (id) ON DELETE CASCADE,
    reason      TEXT NOT NULL,
    notes       TEXT NOT NULL DEFAULT '',
    status      TEXT NOT NULL DEFAULT 'open',
    created_by  TEXT NOT NULL DEFAULT '',
    resolved_by TEXT NOT NULL DEFAULT '',
    resolved_at TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT rental_renter_review_flags_status_check
        CHECK (status IN ('open', 'resolved', 'dismissed'))
);

CREATE INDEX IF NOT EXISTS rental_renter_review_flags_status_idx
    ON rental_renter_review_flags (tenant_id, status, created_at DESC);

-- +goose Down
DROP INDEX IF EXISTS rental_renter_review_flags_status_idx;
DROP TABLE IF EXISTS rental_renter_review_flags;
