-- +goose Up
ALTER TABLE alerts
    ADD COLUMN IF NOT EXISTS acknowledged_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS resolved_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS acknowledged_by TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS resolved_by TEXT NOT NULL DEFAULT '';

-- Backfill timeline fields from status for existing rows.
UPDATE alerts
SET acknowledged_at = COALESCE(acknowledged_at, created_at),
    acknowledged_by = CASE WHEN assigned_to <> '' THEN assigned_to ELSE acknowledged_by END
WHERE status IN ('acknowledged', 'resolved') AND acknowledged_at IS NULL;

UPDATE alerts
SET resolved_at = COALESCE(resolved_at, created_at),
    resolved_by = CASE WHEN assigned_to <> '' THEN assigned_to ELSE resolved_by END
WHERE status = 'resolved' AND resolved_at IS NULL;

-- +goose Down
ALTER TABLE alerts
    DROP COLUMN IF EXISTS acknowledged_at,
    DROP COLUMN IF EXISTS resolved_at,
    DROP COLUMN IF EXISTS acknowledged_by,
    DROP COLUMN IF EXISTS resolved_by;
