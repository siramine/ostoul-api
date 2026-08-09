-- +goose Up
-- Custom roles / fine-grained permissions (Field Ops O5). No event bus.

CREATE TABLE IF NOT EXISTS custom_roles (
    id           TEXT PRIMARY KEY,
    tenant_id    TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    name         TEXT NOT NULL,
    description  TEXT NOT NULL DEFAULT '',
    permissions  TEXT[] NOT NULL DEFAULT '{}',
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS custom_roles_tenant_name_uidx
    ON custom_roles (tenant_id, lower(name));

CREATE INDEX IF NOT EXISTS custom_roles_tenant_idx
    ON custom_roles (tenant_id, name);

-- +goose Down
DROP INDEX IF EXISTS custom_roles_tenant_idx;
DROP INDEX IF EXISTS custom_roles_tenant_name_uidx;
DROP TABLE IF EXISTS custom_roles;
