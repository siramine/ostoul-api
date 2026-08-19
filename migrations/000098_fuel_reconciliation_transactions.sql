-- +goose Up
-- Slice A of COMP-02: persist applied fuel-card rows for reconciliation.

CREATE TABLE IF NOT EXISTS fuel_card_transactions (
    id                     TEXT PRIMARY KEY,
    tenant_id              TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    import_id              TEXT NOT NULL,
    fuel_log_id            TEXT NOT NULL DEFAULT '',
    vehicle_id             TEXT NOT NULL,
    plate                  TEXT NOT NULL DEFAULT '',
    logged_at              TIMESTAMPTZ NOT NULL,
    liters                 DOUBLE PRECISION NOT NULL DEFAULT 0,
    cost_mad               DOUBLE PRECISION NOT NULL DEFAULT 0,
    odometer               DOUBLE PRECISION NOT NULL DEFAULT 0,
    station                TEXT NOT NULL DEFAULT '',
    card_number            TEXT NOT NULL DEFAULT '',
    notes                  TEXT NOT NULL DEFAULT '',
    reconciliation_status  TEXT NOT NULL DEFAULT 'unmatched',
    created_at             TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS fuel_card_transactions_tenant_logged_idx
    ON fuel_card_transactions (tenant_id, logged_at DESC);

CREATE INDEX IF NOT EXISTS fuel_card_transactions_tenant_vehicle_idx
    ON fuel_card_transactions (tenant_id, vehicle_id, logged_at DESC);

CREATE INDEX IF NOT EXISTS fuel_card_transactions_tenant_status_idx
    ON fuel_card_transactions (tenant_id, reconciliation_status, logged_at DESC);

-- +goose Down
DROP INDEX IF EXISTS fuel_card_transactions_tenant_status_idx;
DROP INDEX IF EXISTS fuel_card_transactions_tenant_vehicle_idx;
DROP INDEX IF EXISTS fuel_card_transactions_tenant_logged_idx;
DROP TABLE IF EXISTS fuel_card_transactions;
