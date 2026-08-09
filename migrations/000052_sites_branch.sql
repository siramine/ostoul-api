-- +goose Up
-- Link sites to branches (O4 follow-up). Sites stay map places; branch_id is optional org scope.

ALTER TABLE sites
    ADD COLUMN IF NOT EXISTS branch_id TEXT NOT NULL DEFAULT '';

CREATE INDEX IF NOT EXISTS sites_tenant_branch_idx
    ON sites (tenant_id, branch_id);

-- +goose Down
DROP INDEX IF EXISTS sites_tenant_branch_idx;
ALTER TABLE sites DROP COLUMN IF EXISTS branch_id;
