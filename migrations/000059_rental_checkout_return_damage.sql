-- +goose Up
-- Vehicle rental checkout / return / damage (O12 R2).

CREATE TABLE IF NOT EXISTS rental_checkouts (
    id              TEXT PRIMARY KEY,
    tenant_id       TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    agreement_id    TEXT NOT NULL REFERENCES rental_agreements (id) ON DELETE CASCADE,
    checked_out_at  TIMESTAMPTZ NOT NULL,
    odo_km          DOUBLE PRECISION,
    fuel_level      TEXT NOT NULL DEFAULT '',
    photo_keys      JSONB NOT NULL DEFAULT '[]'::jsonb,
    signature_key   TEXT NOT NULL DEFAULT '',
    checklist       JSONB NOT NULL DEFAULT '{}'::jsonb,
    notes           TEXT NOT NULL DEFAULT '',
    created_by      TEXT NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, agreement_id)
);

CREATE INDEX IF NOT EXISTS rental_checkouts_tenant_idx
    ON rental_checkouts (tenant_id, checked_out_at DESC);

CREATE TABLE IF NOT EXISTS rental_returns (
    id              TEXT PRIMARY KEY,
    tenant_id       TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    agreement_id    TEXT NOT NULL REFERENCES rental_agreements (id) ON DELETE CASCADE,
    returned_at     TIMESTAMPTZ NOT NULL,
    odo_km          DOUBLE PRECISION,
    fuel_level      TEXT NOT NULL DEFAULT '',
    photo_keys      JSONB NOT NULL DEFAULT '[]'::jsonb,
    signature_key   TEXT NOT NULL DEFAULT '',
    checklist       JSONB NOT NULL DEFAULT '{}'::jsonb,
    notes           TEXT NOT NULL DEFAULT '',
    created_by      TEXT NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, agreement_id)
);

CREATE INDEX IF NOT EXISTS rental_returns_tenant_idx
    ON rental_returns (tenant_id, returned_at DESC);

CREATE TABLE IF NOT EXISTS rental_damage_reports (
    id              TEXT PRIMARY KEY,
    tenant_id       TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    agreement_id    TEXT NOT NULL REFERENCES rental_agreements (id) ON DELETE CASCADE,
    checklist       JSONB NOT NULL DEFAULT '{}'::jsonb,
    photo_keys      JSONB NOT NULL DEFAULT '[]'::jsonb,
    cost_lines      JSONB NOT NULL DEFAULT '[]'::jsonb,
    total_cents     BIGINT NOT NULL DEFAULT 0,
    currency        TEXT NOT NULL DEFAULT 'MAD',
    notes           TEXT NOT NULL DEFAULT '',
    reported_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by      TEXT NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS rental_damage_reports_agreement_idx
    ON rental_damage_reports (tenant_id, agreement_id, reported_at DESC);

-- +goose Down
DROP INDEX IF EXISTS rental_damage_reports_agreement_idx;
DROP TABLE IF EXISTS rental_damage_reports;
DROP INDEX IF EXISTS rental_returns_tenant_idx;
DROP TABLE IF EXISTS rental_returns;
DROP INDEX IF EXISTS rental_checkouts_tenant_idx;
DROP TABLE IF EXISTS rental_checkouts;
