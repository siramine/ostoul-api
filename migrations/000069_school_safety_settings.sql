-- +goose Up
ALTER TABLE school_tenant_settings
    ADD COLUMN IF NOT EXISTS corridor_radius_m INTEGER NOT NULL DEFAULT 200,
    ADD COLUMN IF NOT EXISTS arrival_imminent_m INTEGER NOT NULL DEFAULT 500,
    ADD COLUMN IF NOT EXISTS notify_parent_on_deviation BOOLEAN NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE school_tenant_settings
    DROP COLUMN IF EXISTS notify_parent_on_deviation,
    DROP COLUMN IF EXISTS arrival_imminent_m,
    DROP COLUMN IF EXISTS corridor_radius_m;
