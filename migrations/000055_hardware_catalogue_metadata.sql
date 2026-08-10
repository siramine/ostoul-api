-- +goose Up
-- Hardware catalogue metadata depth (Field Ops O9).
-- Extends device_models; no stock/warranty/install/event changes.

ALTER TABLE device_models
    ADD COLUMN IF NOT EXISTS cap_can BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS cap_fuel_probe BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS cap_camera BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS cap_temp BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS cap_io BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS cap_backup_battery BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS certifications TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS protocol_notes TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS compatibility_rules JSONB NOT NULL DEFAULT '{}'::jsonb;

-- +goose Down
ALTER TABLE device_models
    DROP COLUMN IF EXISTS compatibility_rules,
    DROP COLUMN IF EXISTS protocol_notes,
    DROP COLUMN IF EXISTS certifications,
    DROP COLUMN IF EXISTS cap_backup_battery,
    DROP COLUMN IF EXISTS cap_io,
    DROP COLUMN IF EXISTS cap_temp,
    DROP COLUMN IF EXISTS cap_camera,
    DROP COLUMN IF EXISTS cap_fuel_probe,
    DROP COLUMN IF EXISTS cap_can;
