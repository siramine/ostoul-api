-- +goose Up
ALTER TABLE tenants
    ADD COLUMN IF NOT EXISTS logo_storage_key TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS report_header TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS report_footer TEXT NOT NULL DEFAULT '';

CREATE TABLE IF NOT EXISTS saved_list_views (
    id              TEXT PRIMARY KEY,
    tenant_id       TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    user_id         TEXT NOT NULL,
    view_key        TEXT NOT NULL,
    name            TEXT NOT NULL,
    query           TEXT NOT NULL DEFAULT '',
    filters         JSONB NOT NULL DEFAULT '{}'::jsonb,
    hidden_columns  JSONB NOT NULL DEFAULT '[]'::jsonb,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS saved_list_views_user_view_idx
    ON saved_list_views (tenant_id, user_id, view_key);

-- +goose Down
DROP INDEX IF EXISTS saved_list_views_user_view_idx;
DROP TABLE IF EXISTS saved_list_views;
ALTER TABLE tenants
    DROP COLUMN IF EXISTS logo_storage_key,
    DROP COLUMN IF EXISTS report_header,
    DROP COLUMN IF EXISTS report_footer;
