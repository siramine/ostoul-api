-- +goose Up
-- O12 S3: parent notification preferences (quiet hours + event opt-ins).

ALTER TABLE school_guardians
    ADD COLUMN IF NOT EXISTS notify_boarded BOOLEAN NOT NULL DEFAULT true,
    ADD COLUMN IF NOT EXISTS notify_arrival BOOLEAN NOT NULL DEFAULT true,
    ADD COLUMN IF NOT EXISTS notify_missed BOOLEAN NOT NULL DEFAULT true,
    ADD COLUMN IF NOT EXISTS quiet_hours_start TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS quiet_hours_end TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE school_guardians
    DROP COLUMN IF EXISTS quiet_hours_end,
    DROP COLUMN IF EXISTS quiet_hours_start,
    DROP COLUMN IF EXISTS notify_missed,
    DROP COLUMN IF EXISTS notify_arrival,
    DROP COLUMN IF EXISTS notify_boarded;
