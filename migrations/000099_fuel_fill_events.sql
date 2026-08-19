-- +goose Up
-- Slice B of COMP-02: detected fill events + reconciliation status columns.

CREATE TABLE IF NOT EXISTS fuel_fill_events (
    id             TEXT PRIMARY KEY,
    tenant_id      TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    vehicle_id     TEXT NOT NULL,
    source         TEXT NOT NULL DEFAULT 'probe_jump',
    detected_at    TIMESTAMPTZ NOT NULL,
    from_pct       DOUBLE PRECISION NOT NULL DEFAULT 0,
    to_pct         DOUBLE PRECISION NOT NULL DEFAULT 0,
    delta_pct      DOUBLE PRECISION NOT NULL DEFAULT 0,
    est_liters     DOUBLE PRECISION NOT NULL DEFAULT 0,
    lat            DOUBLE PRECISION NOT NULL DEFAULT 0,
    lng            DOUBLE PRECISION NOT NULL DEFAULT 0,
    transaction_id TEXT NOT NULL DEFAULT '',
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS fuel_fill_events_tenant_detected_idx
    ON fuel_fill_events (tenant_id, detected_at DESC);

CREATE INDEX IF NOT EXISTS fuel_fill_events_tenant_vehicle_idx
    ON fuel_fill_events (tenant_id, vehicle_id, detected_at DESC);

ALTER TABLE fuel_card_transactions
    ADD COLUMN IF NOT EXISTS matched_fill_event_id TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS dismiss_note TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE fuel_card_transactions
    DROP COLUMN IF EXISTS matched_fill_event_id,
    DROP COLUMN IF EXISTS dismiss_note;

DROP INDEX IF EXISTS fuel_fill_events_tenant_vehicle_idx;
DROP INDEX IF EXISTS fuel_fill_events_tenant_detected_idx;
DROP TABLE IF EXISTS fuel_fill_events;
