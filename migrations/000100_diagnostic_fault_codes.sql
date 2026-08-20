-- +goose Up
ALTER TABLE vehicle_current_state
    ADD COLUMN IF NOT EXISTS fault_codes JSONB NOT NULL DEFAULT '[]'::jsonb,
    ADD COLUMN IF NOT EXISTS fault_updated_at TIMESTAMPTZ;

ALTER TABLE work_orders
    ADD COLUMN IF NOT EXISTS source_fault_code TEXT NOT NULL DEFAULT '';

CREATE INDEX IF NOT EXISTS work_orders_tenant_vehicle_fault_idx
    ON work_orders (tenant_id, vehicle_id, source_fault_code)
    WHERE source_fault_code <> '' AND deleted_at IS NULL;

-- +goose Down
DROP INDEX IF EXISTS work_orders_tenant_vehicle_fault_idx;
ALTER TABLE work_orders DROP COLUMN IF EXISTS source_fault_code;
ALTER TABLE vehicle_current_state DROP COLUMN IF EXISTS fault_updated_at;
ALTER TABLE vehicle_current_state DROP COLUMN IF EXISTS fault_codes;
