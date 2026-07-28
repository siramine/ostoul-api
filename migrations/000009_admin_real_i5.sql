-- +goose Up
-- I5 AdminReal: API key auth, webhook delivery metadata, export jobs, OTA campaign devices.

ALTER TABLE api_keys
    ADD COLUMN IF NOT EXISTS secret_hash TEXT NOT NULL DEFAULT '';

CREATE INDEX IF NOT EXISTS api_keys_prefix_idx ON api_keys (prefix)
    WHERE status = 'active' AND secret_hash <> '';

ALTER TABLE webhook_deliveries
    ADD COLUMN IF NOT EXISTS http_status INT,
    ADD COLUMN IF NOT EXISTS last_error TEXT NOT NULL DEFAULT '';

CREATE TABLE IF NOT EXISTS export_jobs (
    id         TEXT PRIMARY KEY,
    tenant_id  TEXT NOT NULL,
    resource   TEXT NOT NULL,
    format     TEXT NOT NULL DEFAULT 'csv',
    filters    JSONB NOT NULL DEFAULT '{}',
    status     TEXT NOT NULL DEFAULT 'queued',
    file_name  TEXT NOT NULL DEFAULT '',
    content    BYTEA,
    error      TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ready_at   TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS export_jobs_tenant_idx ON export_jobs (tenant_id, created_at DESC);
CREATE INDEX IF NOT EXISTS export_jobs_pending_idx
    ON export_jobs (status, created_at)
    WHERE status = 'queued';

CREATE TABLE IF NOT EXISTS ota_campaign_devices (
    campaign_id TEXT NOT NULL,
    tenant_id   TEXT NOT NULL,
    device_id   TEXT NOT NULL,
    serial      TEXT NOT NULL DEFAULT '',
    state       TEXT NOT NULL DEFAULT 'pending',
    message     TEXT NOT NULL DEFAULT '',
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (campaign_id, device_id)
);
CREATE INDEX IF NOT EXISTS ota_campaign_devices_campaign_idx
    ON ota_campaign_devices (tenant_id, campaign_id);

-- +goose Down
DROP TABLE IF EXISTS ota_campaign_devices;
DROP TABLE IF EXISTS export_jobs;
ALTER TABLE webhook_deliveries DROP COLUMN IF EXISTS http_status;
ALTER TABLE webhook_deliveries DROP COLUMN IF EXISTS last_error;
DROP INDEX IF EXISTS api_keys_prefix_idx;
ALTER TABLE api_keys DROP COLUMN IF EXISTS secret_hash;
