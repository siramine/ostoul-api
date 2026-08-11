-- +goose Up
-- Rental usage billing drafts (O12 R4): charge lines + no Stripe (D8).

CREATE TABLE IF NOT EXISTS rental_usage_charges (
    id            TEXT PRIMARY KEY,
    tenant_id     TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    agreement_id  TEXT NOT NULL REFERENCES rental_agreements (id) ON DELETE CASCADE,
    kind          TEXT NOT NULL,
    label         TEXT NOT NULL DEFAULT '',
    quantity      DOUBLE PRECISION NOT NULL DEFAULT 0,
    unit_cents    BIGINT NOT NULL DEFAULT 0,
    amount_cents  BIGINT NOT NULL DEFAULT 0,
    currency      TEXT NOT NULL DEFAULT 'MAD',
    meta          JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS rental_usage_charges_agreement_idx
    ON rental_usage_charges (tenant_id, agreement_id, created_at ASC);

CREATE INDEX IF NOT EXISTS rental_usage_charges_tenant_kind_idx
    ON rental_usage_charges (tenant_id, kind, created_at DESC);

-- +goose Down
DROP INDEX IF EXISTS rental_usage_charges_tenant_kind_idx;
DROP INDEX IF EXISTS rental_usage_charges_agreement_idx;
DROP TABLE IF EXISTS rental_usage_charges;
