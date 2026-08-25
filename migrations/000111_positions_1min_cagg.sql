-- +goose Up
-- TSO S6: 1-minute continuous aggregate for cold history; prune-driven retention
-- (remove global Timescale drop so legal hold is honest).

CREATE MATERIALIZED VIEW positions_1min
WITH (timescaledb.continuous) AS
SELECT
    time_bucket(INTERVAL '1 minute', recorded_at) AS bucket,
    tenant_id,
    vehicle_id,
    last(device_id, recorded_at) AS device_id,
    last(lat, recorded_at) AS lat,
    last(lng, recorded_at) AS lng,
    last(speed_kmh, recorded_at) AS speed_kmh,
    last(heading, recorded_at) AS heading,
    last(altitude_m, recorded_at) AS altitude_m,
    last(ignition, recorded_at) AS ignition,
    last(attributes, recorded_at) AS attributes,
    last(id, recorded_at) AS sample_id,
    count(*)::bigint AS samples
FROM positions
GROUP BY 1, 2, 3
WITH NO DATA;

-- Refresh covers the full hot window (+1d) so buckets exist before raw prune at 7d.
SELECT add_continuous_aggregate_policy(
    'positions_1min',
    start_offset => INTERVAL '8 days',
    end_offset => INTERVAL '1 minute',
    schedule_interval => INTERVAL '1 minute',
    if_not_exists => TRUE
);

-- Legal-hold honesty: do not globally DROP chunks (prune-telemetry skips hold tenants).
SELECT remove_retention_policy('positions', if_exists => TRUE);

-- +goose Down
SELECT add_retention_policy('positions', INTERVAL '90 days', if_not_exists => TRUE);
SELECT remove_continuous_aggregate_policy('positions_1min', if_exists => TRUE);
DROP MATERIALIZED VIEW IF EXISTS positions_1min;
