-- +goose Up
-- P2: durable outbox claim leases and DLQ replay metadata.

ALTER TABLE event_outbox
    ADD COLUMN IF NOT EXISTS claimed_at TIMESTAMPTZ;

CREATE INDEX IF NOT EXISTS event_outbox_claimable_idx
    ON event_outbox (created_at)
    WHERE published_at IS NULL;

ALTER TABLE event_dlq
    ADD COLUMN IF NOT EXISTS kafka_topic TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS kafka_partition INT NOT NULL DEFAULT -1,
    ADD COLUMN IF NOT EXISTS kafka_offset BIGINT NOT NULL DEFAULT -1,
    ADD COLUMN IF NOT EXISTS replay_count INT NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE event_dlq
    DROP COLUMN IF EXISTS kafka_topic,
    DROP COLUMN IF EXISTS kafka_partition,
    DROP COLUMN IF EXISTS kafka_offset,
    DROP COLUMN IF EXISTS replay_count;

DROP INDEX IF EXISTS event_outbox_claimable_idx;
ALTER TABLE event_outbox DROP COLUMN IF EXISTS claimed_at;
