-- +goose Up
-- O13 CX3: hour-based maintenance hooks (maintenance_depth templates ↔ construction hours).

ALTER TABLE maintenance_templates
    ADD COLUMN IF NOT EXISTS interval_hours DOUBLE PRECISION NOT NULL DEFAULT 0;

ALTER TABLE work_orders
    ADD COLUMN IF NOT EXISTS engine_hours_due DOUBLE PRECISION NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS meter_interval_hours DOUBLE PRECISION NOT NULL DEFAULT 0;

CREATE TABLE IF NOT EXISTS maintenance_hour_schedules (
    id                  TEXT PRIMARY KEY,
    tenant_id           TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    vehicle_id          TEXT NOT NULL,
    template_id         TEXT NOT NULL REFERENCES maintenance_templates (id) ON DELETE CASCADE,
    next_due_hours      DOUBLE PRECISION NOT NULL,
    last_service_hours  DOUBLE PRECISION NOT NULL DEFAULT 0,
    last_work_order_id  TEXT NOT NULL DEFAULT '',
    active              BOOLEAN NOT NULL DEFAULT TRUE,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, vehicle_id, template_id)
);

CREATE INDEX IF NOT EXISTS maintenance_hour_schedules_due_idx
    ON maintenance_hour_schedules (tenant_id, vehicle_id, active, next_due_hours);

CREATE INDEX IF NOT EXISTS maintenance_hour_schedules_template_idx
    ON maintenance_hour_schedules (tenant_id, template_id);

-- +goose Down
DROP INDEX IF EXISTS maintenance_hour_schedules_template_idx;
DROP INDEX IF EXISTS maintenance_hour_schedules_due_idx;
DROP TABLE IF EXISTS maintenance_hour_schedules;
ALTER TABLE work_orders
    DROP COLUMN IF EXISTS meter_interval_hours,
    DROP COLUMN IF EXISTS engine_hours_due;
ALTER TABLE maintenance_templates
    DROP COLUMN IF EXISTS interval_hours;
