-- +goose Up
-- Live map/SSE reads prefer vehicle_current_state; persist device + attrs for Position shape.

ALTER TABLE vehicle_current_state
    ADD COLUMN IF NOT EXISTS device_id TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS attributes JSONB NOT NULL DEFAULT '{}';

-- Best-effort backfill from the linked vehicle so markers have deviceId before the next fix.
UPDATE vehicle_current_state cs
SET device_id = COALESCE(NULLIF(cs.device_id, ''), NULLIF(v.device_id, ''), '')
FROM vehicles v
WHERE v.id = cs.vehicle_id
  AND (cs.device_id = '' OR cs.device_id IS NULL);

CREATE INDEX IF NOT EXISTS vehicle_current_state_tenant_last_pos_idx
    ON vehicle_current_state (tenant_id, last_position_at DESC NULLS LAST)
    WHERE lat IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS vehicle_current_state_tenant_last_pos_idx;
ALTER TABLE vehicle_current_state DROP COLUMN IF EXISTS attributes;
ALTER TABLE vehicle_current_state DROP COLUMN IF EXISTS device_id;
