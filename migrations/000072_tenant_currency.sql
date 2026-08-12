-- +goose Up
-- Organization default currency for money display and new monetary records.

ALTER TABLE tenants
    ADD COLUMN IF NOT EXISTS currency TEXT NOT NULL DEFAULT 'MAD';

-- +goose Down
ALTER TABLE tenants DROP COLUMN IF EXISTS currency;
