-- +goose Up
-- Secure customer tracking links for jobs.

CREATE TABLE IF NOT EXISTS tracking_links (
    id                    TEXT PRIMARY KEY,
    tenant_id             TEXT NOT NULL REFERENCES tenants (id),
    job_id                TEXT NOT NULL REFERENCES jobs (id) ON DELETE CASCADE,
    token_hash            TEXT NOT NULL,
    created_by            TEXT NOT NULL DEFAULT '',
    created_at            TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at            TIMESTAMPTZ NOT NULL,
    revoked_at            TIMESTAMPTZ,
    visibility_hours      INTEGER NOT NULL DEFAULT 72,
    location_precision_m  INTEGER NOT NULL DEFAULT 200,
    show_pod              BOOLEAN NOT NULL DEFAULT true,
    show_vehicle_approx   BOOLEAN NOT NULL DEFAULT true,
    label                 TEXT NOT NULL DEFAULT ''
);

CREATE UNIQUE INDEX IF NOT EXISTS tracking_links_token_hash_uidx
    ON tracking_links (token_hash);

CREATE INDEX IF NOT EXISTS tracking_links_tenant_job_idx
    ON tracking_links (tenant_id, job_id, created_at DESC);

CREATE TABLE IF NOT EXISTS tracking_link_views (
    id             TEXT PRIMARY KEY,
    link_id        TEXT NOT NULL REFERENCES tracking_links (id) ON DELETE CASCADE,
    tenant_id      TEXT NOT NULL REFERENCES tenants (id),
    viewed_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    ip_hash        TEXT NOT NULL DEFAULT '',
    user_agent_hash TEXT NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS tracking_link_views_link_at_idx
    ON tracking_link_views (link_id, viewed_at DESC);

-- +goose Down
DROP INDEX IF EXISTS tracking_link_views_link_at_idx;
DROP TABLE IF EXISTS tracking_link_views;
DROP INDEX IF EXISTS tracking_links_tenant_job_idx;
DROP INDEX IF EXISTS tracking_links_token_hash_uidx;
DROP TABLE IF EXISTS tracking_links;
