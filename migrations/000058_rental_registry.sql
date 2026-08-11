-- +goose Up
-- Vehicle rental registry (O12 R1). No event bus.

CREATE TABLE IF NOT EXISTS rental_customers (
    id            TEXT PRIMARY KEY,
    tenant_id     TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    name          TEXT NOT NULL,
    email         TEXT NOT NULL DEFAULT '',
    phone         TEXT NOT NULL DEFAULT '',
    national_id   TEXT NOT NULL DEFAULT '',
    license_no    TEXT NOT NULL DEFAULT '',
    docs_notes    TEXT NOT NULL DEFAULT '',
    blacklisted   BOOLEAN NOT NULL DEFAULT false,
    notes         TEXT NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS rental_customers_tenant_idx
    ON rental_customers (tenant_id, lower(name));

CREATE TABLE IF NOT EXISTS rental_rate_plans (
    id                 TEXT PRIMARY KEY,
    tenant_id          TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    name               TEXT NOT NULL,
    currency           TEXT NOT NULL DEFAULT 'MAD',
    daily_cents        BIGINT NOT NULL DEFAULT 0,
    hourly_cents       BIGINT NOT NULL DEFAULT 0,
    per_km_cents       BIGINT NOT NULL DEFAULT 0,
    overtime_cents     BIGINT NOT NULL DEFAULT 0,
    excess_km_cents    BIGINT NOT NULL DEFAULT 0,
    included_km_per_day INTEGER NOT NULL DEFAULT 0,
    active             BOOLEAN NOT NULL DEFAULT true,
    notes              TEXT NOT NULL DEFAULT '',
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS rental_rate_plans_tenant_idx
    ON rental_rate_plans (tenant_id, name);

CREATE TABLE IF NOT EXISTS rental_agreements (
    id              TEXT PRIMARY KEY,
    tenant_id       TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    customer_id     TEXT NOT NULL REFERENCES rental_customers (id),
    vehicle_id      TEXT NOT NULL DEFAULT '',
    rate_plan_id    TEXT NOT NULL DEFAULT '',
    branch_id       TEXT NOT NULL DEFAULT '',
    status          TEXT NOT NULL DEFAULT 'draft',
    start_at        TIMESTAMPTZ,
    end_at          TIMESTAMPTZ,
    deposit_cents   BIGINT NOT NULL DEFAULT 0,
    currency        TEXT NOT NULL DEFAULT 'MAD',
    odo_baseline_km DOUBLE PRECISION,
    fuel_baseline   TEXT NOT NULL DEFAULT '',
    notes           TEXT NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS rental_agreements_tenant_status_idx
    ON rental_agreements (tenant_id, status, created_at DESC);

CREATE INDEX IF NOT EXISTS rental_agreements_tenant_vehicle_idx
    ON rental_agreements (tenant_id, vehicle_id, start_at);

CREATE INDEX IF NOT EXISTS rental_agreements_tenant_customer_idx
    ON rental_agreements (tenant_id, customer_id, created_at DESC);

CREATE TABLE IF NOT EXISTS rental_vehicle_blocks (
    id            TEXT PRIMARY KEY,
    tenant_id     TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    vehicle_id    TEXT NOT NULL,
    agreement_id  TEXT REFERENCES rental_agreements (id) ON DELETE SET NULL,
    kind          TEXT NOT NULL DEFAULT 'reserved',
    start_at      TIMESTAMPTZ NOT NULL,
    end_at        TIMESTAMPTZ NOT NULL,
    notes         TEXT NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS rental_vehicle_blocks_vehicle_window_idx
    ON rental_vehicle_blocks (tenant_id, vehicle_id, start_at, end_at);

CREATE INDEX IF NOT EXISTS rental_vehicle_blocks_agreement_idx
    ON rental_vehicle_blocks (tenant_id, agreement_id);

-- +goose Down
DROP INDEX IF EXISTS rental_vehicle_blocks_agreement_idx;
DROP INDEX IF EXISTS rental_vehicle_blocks_vehicle_window_idx;
DROP TABLE IF EXISTS rental_vehicle_blocks;
DROP INDEX IF EXISTS rental_agreements_tenant_customer_idx;
DROP INDEX IF EXISTS rental_agreements_tenant_vehicle_idx;
DROP INDEX IF EXISTS rental_agreements_tenant_status_idx;
DROP TABLE IF EXISTS rental_agreements;
DROP INDEX IF EXISTS rental_rate_plans_tenant_idx;
DROP TABLE IF EXISTS rental_rate_plans;
DROP INDEX IF EXISTS rental_customers_tenant_idx;
DROP TABLE IF EXISTS rental_customers;
