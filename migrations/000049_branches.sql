-- +goose Up
-- Branches / depots (Field Ops O4). Query filters + RBAC only. No event bus.

CREATE TABLE IF NOT EXISTS branches (
    id          TEXT PRIMARY KEY,
    tenant_id   TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    name        TEXT NOT NULL,
    code        TEXT NOT NULL DEFAULT '',
    address     TEXT NOT NULL DEFAULT '',
    city        TEXT NOT NULL DEFAULT '',
    contact     TEXT NOT NULL DEFAULT '',
    notes       TEXT NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS branches_tenant_name_uidx
    ON branches (tenant_id, lower(name));

CREATE INDEX IF NOT EXISTS branches_tenant_idx
    ON branches (tenant_id, name);

CREATE TABLE IF NOT EXISTS branch_members (
    tenant_id  TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    branch_id  TEXT NOT NULL REFERENCES branches (id) ON DELETE CASCADE,
    user_id    TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, branch_id, user_id)
);

CREATE INDEX IF NOT EXISTS branch_members_user_idx
    ON branch_members (tenant_id, user_id);

ALTER TABLE vehicles
    ADD COLUMN IF NOT EXISTS branch_id TEXT NOT NULL DEFAULT '';

CREATE INDEX IF NOT EXISTS vehicles_tenant_branch_idx
    ON vehicles (tenant_id, branch_id);

ALTER TABLE drivers
    ADD COLUMN IF NOT EXISTS branch_id TEXT NOT NULL DEFAULT '';

CREATE INDEX IF NOT EXISTS drivers_tenant_branch_idx
    ON drivers (tenant_id, branch_id);

ALTER TABLE jobs
    ADD COLUMN IF NOT EXISTS branch_id TEXT NOT NULL DEFAULT '';

CREATE INDEX IF NOT EXISTS jobs_tenant_branch_idx
    ON jobs (tenant_id, branch_id);

-- +goose Down
DROP INDEX IF EXISTS jobs_tenant_branch_idx;
ALTER TABLE jobs DROP COLUMN IF EXISTS branch_id;
DROP INDEX IF EXISTS drivers_tenant_branch_idx;
ALTER TABLE drivers DROP COLUMN IF EXISTS branch_id;
DROP INDEX IF EXISTS vehicles_tenant_branch_idx;
ALTER TABLE vehicles DROP COLUMN IF EXISTS branch_id;
DROP INDEX IF EXISTS branch_members_user_idx;
DROP TABLE IF EXISTS branch_members;
DROP INDEX IF EXISTS branches_tenant_idx;
DROP INDEX IF EXISTS branches_tenant_name_uidx;
DROP TABLE IF EXISTS branches;
