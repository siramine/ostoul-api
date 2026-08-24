-- +goose Up
-- Operator self-service: Owner can force password change on next login.

ALTER TABLE platform_operators
    ADD COLUMN IF NOT EXISTS password_reset_required BOOLEAN NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE platform_operators DROP COLUMN IF EXISTS password_reset_required;
