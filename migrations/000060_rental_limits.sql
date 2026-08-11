-- +goose Up
-- Rental telemetry limits (O12 R3): mileage / geofence / overdue.

ALTER TABLE rental_agreements
    ADD COLUMN IF NOT EXISTS mileage_limit_km DOUBLE PRECISION,
    ADD COLUMN IF NOT EXISTS overdue_grace_minutes INTEGER NOT NULL DEFAULT 60;

CREATE TABLE IF NOT EXISTS rental_agreement_geofences (
    agreement_id TEXT NOT NULL REFERENCES rental_agreements (id) ON DELETE CASCADE,
    tenant_id    TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    geofence_id  TEXT NOT NULL,
    PRIMARY KEY (agreement_id, geofence_id)
);

CREATE INDEX IF NOT EXISTS rental_agreement_geofences_tenant_geofence_idx
    ON rental_agreement_geofences (tenant_id, geofence_id);

CREATE TABLE IF NOT EXISTS rental_limit_breaches (
    id            TEXT PRIMARY KEY,
    tenant_id     TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    agreement_id  TEXT NOT NULL REFERENCES rental_agreements (id) ON DELETE CASCADE,
    kind          TEXT NOT NULL,
    geofence_id   TEXT NOT NULL DEFAULT '',
    distance_km   DOUBLE PRECISION,
    limit_km      DOUBLE PRECISION,
    detail        JSONB NOT NULL DEFAULT '{}'::jsonb,
    alert_id      TEXT NOT NULL DEFAULT '',
    dedupe_key    TEXT NOT NULL,
    occurred_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, dedupe_key)
);

CREATE INDEX IF NOT EXISTS rental_limit_breaches_agreement_idx
    ON rental_limit_breaches (tenant_id, agreement_id, occurred_at DESC);

CREATE INDEX IF NOT EXISTS rental_limit_breaches_tenant_kind_idx
    ON rental_limit_breaches (tenant_id, kind, occurred_at DESC);

CREATE INDEX IF NOT EXISTS rental_agreements_overdue_idx
    ON rental_agreements (status, end_at)
    WHERE status = 'active' AND end_at IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS rental_agreements_overdue_idx;
DROP INDEX IF EXISTS rental_limit_breaches_tenant_kind_idx;
DROP INDEX IF EXISTS rental_limit_breaches_agreement_idx;
DROP TABLE IF EXISTS rental_limit_breaches;
DROP INDEX IF EXISTS rental_agreement_geofences_tenant_geofence_idx;
DROP TABLE IF EXISTS rental_agreement_geofences;
ALTER TABLE rental_agreements
    DROP COLUMN IF EXISTS overdue_grace_minutes,
    DROP COLUMN IF EXISTS mileage_limit_km;
