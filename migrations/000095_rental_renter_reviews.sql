-- +goose Up
-- Renter history RH1: renter reviews + denormalized customer aggregates.

ALTER TABLE rental_customers
    ADD COLUMN IF NOT EXISTS review_count INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS completed_agreement_count INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS avg_punctuality NUMERIC(3, 2),
    ADD COLUMN IF NOT EXISTS avg_cleanliness NUMERIC(3, 2),
    ADD COLUMN IF NOT EXISTS avg_communication NUMERIC(3, 2),
    ADD COLUMN IF NOT EXISTS avg_vehicle_respect NUMERIC(3, 2),
    ADD COLUMN IF NOT EXISTS avg_overall NUMERIC(3, 2),
    ADD COLUMN IF NOT EXISTS rating_updated_at TIMESTAMPTZ;

CREATE TABLE IF NOT EXISTS rental_renter_reviews (
    id              TEXT PRIMARY KEY,
    tenant_id       TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    agreement_id    TEXT NOT NULL REFERENCES rental_agreements (id) ON DELETE CASCADE,
    customer_id     TEXT NOT NULL REFERENCES rental_customers (id),
    vehicle_id      TEXT NOT NULL DEFAULT '',
    punctuality     SMALLINT NOT NULL,
    cleanliness     SMALLINT NOT NULL,
    communication   SMALLINT NOT NULL,
    vehicle_respect SMALLINT NOT NULL,
    comment         TEXT NOT NULL DEFAULT '',
    overall_score   NUMERIC(3, 2) NOT NULL,
    created_by      TEXT NOT NULL DEFAULT '',
    visibility      TEXT NOT NULL DEFAULT 'visible',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, agreement_id),
    CONSTRAINT rental_renter_reviews_punctuality_check CHECK (punctuality BETWEEN 1 AND 5),
    CONSTRAINT rental_renter_reviews_cleanliness_check CHECK (cleanliness BETWEEN 1 AND 5),
    CONSTRAINT rental_renter_reviews_communication_check CHECK (communication BETWEEN 1 AND 5),
    CONSTRAINT rental_renter_reviews_vehicle_respect_check CHECK (vehicle_respect BETWEEN 1 AND 5),
    CONSTRAINT rental_renter_reviews_visibility_check CHECK (visibility IN ('visible', 'hidden'))
);

CREATE INDEX IF NOT EXISTS rental_renter_reviews_customer_idx
    ON rental_renter_reviews (tenant_id, customer_id, created_at DESC);

CREATE INDEX IF NOT EXISTS rental_renter_reviews_visibility_idx
    ON rental_renter_reviews (tenant_id, visibility, created_at DESC);

-- +goose Down
DROP INDEX IF EXISTS rental_renter_reviews_visibility_idx;
DROP INDEX IF EXISTS rental_renter_reviews_customer_idx;
DROP TABLE IF EXISTS rental_renter_reviews;

ALTER TABLE rental_customers
    DROP COLUMN IF EXISTS rating_updated_at,
    DROP COLUMN IF EXISTS avg_overall,
    DROP COLUMN IF EXISTS avg_vehicle_respect,
    DROP COLUMN IF EXISTS avg_communication,
    DROP COLUMN IF EXISTS avg_cleanliness,
    DROP COLUMN IF EXISTS avg_punctuality,
    DROP COLUMN IF EXISTS completed_agreement_count,
    DROP COLUMN IF EXISTS review_count;
