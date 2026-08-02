-- +goose Up
-- Scale: Timescale hypertable for position history (supersedes ADR-0008 "Postgres for now").
-- Requires TimescaleDB image (compose uses timescale/timescaledb).

CREATE EXTENSION IF NOT EXISTS timescaledb;

-- Unique constraints on hypertables must include the partition column.
ALTER TABLE positions DROP CONSTRAINT IF EXISTS positions_pkey;
ALTER TABLE positions ADD CONSTRAINT positions_pkey PRIMARY KEY (id, recorded_at);

SELECT create_hypertable(
    'positions',
    'recorded_at',
    if_not_exists => TRUE,
    migrate_data => TRUE
);

ALTER TABLE positions SET (
    timescaledb.compress,
    timescaledb.compress_orderby = 'recorded_at DESC',
    timescaledb.compress_segmentby = 'tenant_id,vehicle_id'
);

SELECT add_compression_policy('positions', INTERVAL '7 days', if_not_exists => TRUE);
SELECT add_retention_policy('positions', INTERVAL '90 days', if_not_exists => TRUE);

-- +goose Down
SELECT remove_retention_policy('positions', if_exists => TRUE);
SELECT remove_compression_policy('positions', if_exists => TRUE);
-- Cannot fully undo hypertable without data copy; restore plain PK for best-effort down.
ALTER TABLE positions SET (timescaledb.compress = false);
ALTER TABLE positions DROP CONSTRAINT IF EXISTS positions_pkey;
ALTER TABLE positions ADD CONSTRAINT positions_pkey PRIMARY KEY (id);
