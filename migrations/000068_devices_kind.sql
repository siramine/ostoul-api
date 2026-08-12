-- +goose Up
-- O12 S3b: virtual phone-GPS devices (kind=mobile_driver) vs hardware trackers.

ALTER TABLE devices
  ADD COLUMN IF NOT EXISTS kind TEXT NOT NULL DEFAULT 'hardware';

ALTER TABLE devices
  DROP CONSTRAINT IF EXISTS devices_kind_check;

ALTER TABLE devices
  ADD CONSTRAINT devices_kind_check CHECK (kind IN ('hardware', 'mobile_driver'));

CREATE INDEX IF NOT EXISTS devices_tenant_vehicle_kind_alive_idx
  ON devices (tenant_id, vehicle_id, kind)
  WHERE deleted_at IS NULL AND vehicle_id <> '';

COMMENT ON COLUMN devices.kind IS 'hardware = Traccar/tracker; mobile_driver = virtual phone GPS (IMEI MOBILE-{vehicleId})';

-- +goose Down
DROP INDEX IF EXISTS devices_tenant_vehicle_kind_alive_idx;
ALTER TABLE devices DROP CONSTRAINT IF EXISTS devices_kind_check;
ALTER TABLE devices DROP COLUMN IF EXISTS kind;
