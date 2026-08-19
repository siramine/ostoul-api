-- +goose Up
-- COMP-01 Slice D: report templates + monthly cadence.

ALTER TABLE report_schedules
    ADD COLUMN IF NOT EXISTS template TEXT NOT NULL DEFAULT 'executive';

UPDATE report_schedules
SET template = 'executive'
WHERE COALESCE(template, '') = '';

-- +goose Down
ALTER TABLE report_schedules DROP COLUMN IF EXISTS template;
