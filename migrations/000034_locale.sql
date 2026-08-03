-- +goose Up
-- Locale preferences for i18n (EN/FR foundation; AR later).

ALTER TABLE tenants
    ADD COLUMN IF NOT EXISTS default_locale TEXT NOT NULL DEFAULT 'en';

ALTER TABLE users
    ADD COLUMN IF NOT EXISTS locale TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE users DROP COLUMN IF EXISTS locale;
ALTER TABLE tenants DROP COLUMN IF EXISTS default_locale;
