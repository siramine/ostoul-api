-- +goose Up
-- COMP-14 hardware lifecycle accessory registry.

CREATE TABLE IF NOT EXISTS device_accessories (
    id              TEXT PRIMARY KEY,
    tenant_id       TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    device_id       TEXT REFERENCES devices (id) ON DELETE SET NULL,
    vehicle_id      TEXT REFERENCES vehicles (id) ON DELETE SET NULL,
    accessory_type  TEXT NOT NULL,
    label           TEXT NOT NULL DEFAULT '',
    serial          TEXT NOT NULL DEFAULT '',
    device_model_id TEXT NOT NULL DEFAULT '',
    installed_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    removed_at      TIMESTAMPTZ,
    notes           TEXT NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT device_accessories_target_chk CHECK (
        device_id IS NOT NULL OR vehicle_id IS NOT NULL
    )
);

CREATE INDEX IF NOT EXISTS device_accessories_tenant_device_idx
    ON device_accessories (tenant_id, device_id)
    WHERE removed_at IS NULL AND device_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS device_accessories_tenant_vehicle_idx
    ON device_accessories (tenant_id, vehicle_id)
    WHERE removed_at IS NULL AND vehicle_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS device_accessories_tenant_type_idx
    ON device_accessories (tenant_id, accessory_type)
    WHERE removed_at IS NULL;

-- +goose Down
DROP INDEX IF EXISTS device_accessories_tenant_type_idx;
DROP INDEX IF EXISTS device_accessories_tenant_vehicle_idx;
DROP INDEX IF EXISTS device_accessories_tenant_device_idx;
DROP TABLE IF EXISTS device_accessories;
