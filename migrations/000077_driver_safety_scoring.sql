-- +goose Up
-- IPC W4: deterministic daily driver safety scores + coaching queue.

CREATE TABLE IF NOT EXISTS driver_score_daily (
    tenant_id   TEXT NOT NULL REFERENCES tenants(id),
    driver_id   TEXT NOT NULL REFERENCES drivers(id) ON DELETE CASCADE,
    score_date  DATE NOT NULL,
    score       INT NOT NULL CHECK (score >= 0 AND score <= 100),
    components  JSONB NOT NULL DEFAULT '{}'::jsonb,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, driver_id, score_date)
);

CREATE INDEX IF NOT EXISTS driver_score_daily_tenant_date_idx
    ON driver_score_daily (tenant_id, score_date DESC);

CREATE TABLE IF NOT EXISTS driver_coaching_items (
    id          TEXT PRIMARY KEY,
    tenant_id   TEXT NOT NULL REFERENCES tenants(id),
    driver_id   TEXT NOT NULL REFERENCES drivers(id) ON DELETE CASCADE,
    alert_id    TEXT REFERENCES alerts(id) ON DELETE SET NULL,
    score_date  DATE,
    status      TEXT NOT NULL DEFAULT 'open'
                  CHECK (status IN ('open', 'acknowledged', 'done', 'dismissed')),
    notes       TEXT NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS driver_coaching_tenant_status_idx
    ON driver_coaching_items (tenant_id, status, updated_at DESC);

CREATE INDEX IF NOT EXISTS driver_coaching_driver_idx
    ON driver_coaching_items (tenant_id, driver_id, created_at DESC);

CREATE UNIQUE INDEX IF NOT EXISTS driver_coaching_auto_day_uq
    ON driver_coaching_items (tenant_id, driver_id, score_date)
    WHERE score_date IS NOT NULL AND status IN ('open', 'acknowledged');

-- +goose Down
DROP INDEX IF EXISTS driver_coaching_auto_day_uq;
DROP INDEX IF EXISTS driver_coaching_driver_idx;
DROP INDEX IF EXISTS driver_coaching_tenant_status_idx;
DROP TABLE IF EXISTS driver_coaching_items;
DROP INDEX IF EXISTS driver_score_daily_tenant_date_idx;
DROP TABLE IF EXISTS driver_score_daily;
