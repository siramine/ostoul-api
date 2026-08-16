-- +goose Up
-- P4 tiny cleanup: analytics_position_day was created in 000010 for position
-- sample rollups but never wired (analytics consumer only writes
-- analytics_distance_day from trip.ended). Drop to avoid schema confusion.

DROP TABLE IF EXISTS analytics_position_day;

-- +goose Down
CREATE TABLE IF NOT EXISTS analytics_position_day (
    tenant_id TEXT NOT NULL,
    day       DATE NOT NULL,
    samples   BIGINT NOT NULL DEFAULT 0,
    PRIMARY KEY (tenant_id, day)
);
