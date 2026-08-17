-- +goose Up
-- Renter history RH1: return damage status + notes.

ALTER TABLE rental_returns
    ADD COLUMN IF NOT EXISTS damage_status TEXT NOT NULL DEFAULT 'none',
    ADD COLUMN IF NOT EXISTS damage_notes TEXT NOT NULL DEFAULT '';

ALTER TABLE rental_returns
    DROP CONSTRAINT IF EXISTS rental_returns_damage_status_check;

ALTER TABLE rental_returns
    ADD CONSTRAINT rental_returns_damage_status_check
    CHECK (damage_status IN ('none', 'minor', 'major'));

-- +goose Down
ALTER TABLE rental_returns
    DROP CONSTRAINT IF EXISTS rental_returns_damage_status_check;

ALTER TABLE rental_returns
    DROP COLUMN IF EXISTS damage_notes,
    DROP COLUMN IF EXISTS damage_status;
