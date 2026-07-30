-- +goose Up
-- Speeds ListLatest DISTINCT ON (device_id) … ORDER BY device_id, recorded_at DESC.
CREATE INDEX IF NOT EXISTS positions_tenant_device_recorded_idx
    ON positions (tenant_id, device_id, recorded_at DESC);

-- +goose Down
DROP INDEX IF EXISTS positions_tenant_device_recorded_idx;
