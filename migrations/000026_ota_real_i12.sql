-- +goose Up
-- I12 OTAReal: persist Traccar command ids and ack timestamps on campaign devices.

ALTER TABLE ota_campaign_devices
    ADD COLUMN IF NOT EXISTS command_id TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS sent_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS terminal_at TIMESTAMPTZ;

CREATE INDEX IF NOT EXISTS ota_campaign_devices_sent_idx
    ON ota_campaign_devices (sent_at)
    WHERE state IN ('sent', 'updating');

-- Normalize legacy in-flight / success labels onto the I12 state machine.
UPDATE ota_campaign_devices SET state = 'sent' WHERE state = 'updating';
UPDATE ota_campaign_devices SET state = 'succeeded' WHERE state = 'success';

-- +goose Down
DROP INDEX IF EXISTS ota_campaign_devices_sent_idx;
ALTER TABLE ota_campaign_devices DROP COLUMN IF EXISTS terminal_at;
ALTER TABLE ota_campaign_devices DROP COLUMN IF EXISTS sent_at;
ALTER TABLE ota_campaign_devices DROP COLUMN IF EXISTS command_id;
