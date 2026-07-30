-- +goose Up
-- P4: device assignment history; Ostoul device IDs remain canonical.

CREATE TABLE IF NOT EXISTS device_assignments (
    id            TEXT PRIMARY KEY,
    tenant_id     TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    device_id     TEXT NOT NULL REFERENCES devices (id) ON DELETE CASCADE,
    vehicle_id    TEXT NOT NULL REFERENCES vehicles (id) ON DELETE CASCADE,
    assigned_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    unassigned_at TIMESTAMPTZ,
    actor_id      TEXT NOT NULL DEFAULT '',
    reason        TEXT NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS device_assignments_tenant_device_idx
    ON device_assignments (tenant_id, device_id, assigned_at DESC);

CREATE INDEX IF NOT EXISTS device_assignments_tenant_vehicle_idx
    ON device_assignments (tenant_id, vehicle_id, assigned_at DESC);

CREATE INDEX IF NOT EXISTS device_assignments_open_idx
    ON device_assignments (tenant_id, device_id)
    WHERE unassigned_at IS NULL;

-- Backfill open assignments from current devices.vehicle_id links.
INSERT INTO device_assignments (id, tenant_id, device_id, vehicle_id, assigned_at, actor_id, reason)
SELECT
    'asg_backfill_' || d.id,
    d.tenant_id,
    d.id,
    d.vehicle_id,
    COALESCE(d.last_message_at, now()),
    'system',
    'backfill from devices.vehicle_id'
FROM devices d
WHERE d.vehicle_id <> ''
  AND NOT EXISTS (
      SELECT 1 FROM device_assignments a
      WHERE a.device_id = d.id AND a.unassigned_at IS NULL
  );

-- +goose Down
DROP TABLE IF EXISTS device_assignments;
