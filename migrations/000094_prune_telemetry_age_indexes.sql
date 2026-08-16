-- +goose Up
-- Age indexes for cmd/prune-telemetry (P0-1).
-- Measured locally: BRIN was ignored for LIMIT 5000 age deletes on small/medium
-- tables; B-tree yields Index Scan + Limit for processed_events / audit. Partial
-- outbox index covers only published rows (prune target). Re-check with the
-- diagnose script EXPLAIN section after a large sim if write amp is a concern.

CREATE INDEX IF NOT EXISTS processed_events_processed_at_idx
    ON processed_events (processed_at);

CREATE INDEX IF NOT EXISTS event_outbox_published_at_idx
    ON event_outbox (published_at)
    WHERE published_at IS NOT NULL;

CREATE INDEX IF NOT EXISTS traccar_webhook_audit_received_at_idx
    ON traccar_webhook_audit (received_at);

-- +goose Down
DROP INDEX IF EXISTS traccar_webhook_audit_received_at_idx;
DROP INDEX IF EXISTS event_outbox_published_at_idx;
DROP INDEX IF EXISTS processed_events_processed_at_idx;
