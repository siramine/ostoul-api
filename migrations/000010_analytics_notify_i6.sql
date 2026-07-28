-- +goose Up
-- I6 AnalyticsNotify: in-app notifications, analytics rollups, audit timestamps.

CREATE TABLE IF NOT EXISTS notifications (
    id          TEXT PRIMARY KEY,
    tenant_id   TEXT NOT NULL,
    user_id     TEXT NOT NULL DEFAULT '',
    channel     TEXT NOT NULL DEFAULT 'in_app',
    title       TEXT NOT NULL,
    body        TEXT NOT NULL DEFAULT '',
    source_type TEXT NOT NULL DEFAULT '',
    source_id   TEXT NOT NULL DEFAULT '',
    read_at     TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS notifications_tenant_user_idx
    ON notifications (tenant_id, user_id, created_at DESC);
CREATE INDEX IF NOT EXISTS notifications_tenant_unread_idx
    ON notifications (tenant_id, user_id, created_at DESC)
    WHERE read_at IS NULL;

CREATE TABLE IF NOT EXISTS analytics_distance_day (
    tenant_id   TEXT NOT NULL,
    day         DATE NOT NULL,
    distance_km DOUBLE PRECISION NOT NULL DEFAULT 0,
    trip_count  INT NOT NULL DEFAULT 0,
    PRIMARY KEY (tenant_id, day)
);

CREATE TABLE IF NOT EXISTS analytics_position_day (
    tenant_id TEXT NOT NULL,
    day       DATE NOT NULL,
    samples   BIGINT NOT NULL DEFAULT 0,
    PRIMARY KEY (tenant_id, day)
);

ALTER TABLE audit_entries
    ADD COLUMN IF NOT EXISTS occurred_at TIMESTAMPTZ NOT NULL DEFAULT now();

CREATE INDEX IF NOT EXISTS audit_entries_tenant_occurred_idx
    ON audit_entries (tenant_id, occurred_at DESC);

-- +goose Down
DROP INDEX IF EXISTS audit_entries_tenant_occurred_idx;
ALTER TABLE audit_entries DROP COLUMN IF EXISTS occurred_at;
DROP TABLE IF EXISTS analytics_position_day;
DROP TABLE IF EXISTS analytics_distance_day;
DROP TABLE IF EXISTS notifications;
