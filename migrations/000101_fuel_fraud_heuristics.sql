-- +goose Up
-- COMP-09: fuel fraud / spend heuristics on imported card transactions.

ALTER TABLE fuel_card_transactions
    ADD COLUMN IF NOT EXISTS fraud_status TEXT NOT NULL DEFAULT 'open',
    ADD COLUMN IF NOT EXISTS fraud_resolve_note TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS fraud_resolved_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS fraud_resolved_by TEXT NOT NULL DEFAULT '';

CREATE INDEX IF NOT EXISTS fuel_card_transactions_tenant_fraud_idx
    ON fuel_card_transactions (tenant_id, fraud_status, logged_at DESC);

CREATE TABLE IF NOT EXISTS fuel_spend_policies (
    tenant_id              TEXT PRIMARY KEY REFERENCES tenants (id) ON DELETE CASCADE,
    allowed_hours_start    INT NOT NULL DEFAULT 0,
    allowed_hours_end      INT NOT NULL DEFAULT 24,
    allowed_geofence_ids   JSONB NOT NULL DEFAULT '[]'::jsonb,
    max_odometer_jump_km   DOUBLE PRECISION NOT NULL DEFAULT 2000,
    volume_mismatch_pct    DOUBLE PRECISION NOT NULL DEFAULT 30,
    max_liters_per_txn     DOUBLE PRECISION NOT NULL DEFAULT 0,
    updated_at             TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE IF EXISTS fuel_spend_policies;
DROP INDEX IF EXISTS fuel_card_transactions_tenant_fraud_idx;
ALTER TABLE fuel_card_transactions
    DROP COLUMN IF EXISTS fraud_resolved_by,
    DROP COLUMN IF EXISTS fraud_resolved_at,
    DROP COLUMN IF EXISTS fraud_resolve_note,
    DROP COLUMN IF EXISTS fraud_status;
