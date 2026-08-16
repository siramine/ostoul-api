-- +goose Up
-- P1-3: drop duplicate outbox partial index; drop unused positions device index.
--
-- event_outbox_claimable_idx (000014) is identical to event_outbox_unpublished_idx
-- (000002): both are (created_at) WHERE published_at IS NULL. Outbox claim/relay
-- (internal/outbox) uses that predicate; keep unpublished_idx only.
--
-- positions_tenant_device_recorded_idx (000017) was for ListLatest DISTINCT ON
-- (device_id). Live ListLatest reads vehicle_current_state (API StateStore +
-- telemetry Store). History / LatestByVehicle use (tenant_id, vehicle_id,
-- recorded_at). No remaining Go query filters positions by device_id for
-- history — drop after that audit. Re-check pg_stat_user_indexes.idx_scan on
-- a loaded host if a custom device-history path appears later.

DROP INDEX IF EXISTS event_outbox_claimable_idx;
DROP INDEX IF EXISTS positions_tenant_device_recorded_idx;

-- +goose Down
CREATE INDEX IF NOT EXISTS event_outbox_claimable_idx
    ON event_outbox (created_at)
    WHERE published_at IS NULL;

CREATE INDEX IF NOT EXISTS positions_tenant_device_recorded_idx
    ON positions (tenant_id, device_id, recorded_at DESC);
