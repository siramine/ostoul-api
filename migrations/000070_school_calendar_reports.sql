-- +goose Up
-- O12 S5: calendar exceptions + per-vehicle school position_source override.

CREATE TABLE IF NOT EXISTS school_calendar_exceptions (
    id            TEXT PRIMARY KEY,
    tenant_id     TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    exception_date DATE NOT NULL,
    kind          TEXT NOT NULL,
    route_id      TEXT NOT NULL DEFAULT '',
    alt_route_id  TEXT NOT NULL DEFAULT '',
    name          TEXT NOT NULL DEFAULT '',
    notes         TEXT NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT school_calendar_exceptions_kind_chk
        CHECK (kind IN ('no_service', 'alt_route'))
);

-- One exception per tenant/date/route scope (empty route_id = all routes).
CREATE UNIQUE INDEX IF NOT EXISTS school_calendar_exceptions_tenant_date_route_uidx
    ON school_calendar_exceptions (tenant_id, exception_date, route_id);

CREATE INDEX IF NOT EXISTS school_calendar_exceptions_tenant_date_idx
    ON school_calendar_exceptions (tenant_id, exception_date DESC);

ALTER TABLE vehicles
    ADD COLUMN IF NOT EXISTS school_position_source TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE vehicles DROP COLUMN IF EXISTS school_position_source;
DROP INDEX IF EXISTS school_calendar_exceptions_tenant_date_idx;
DROP INDEX IF EXISTS school_calendar_exceptions_tenant_date_route_uidx;
DROP TABLE IF EXISTS school_calendar_exceptions;
