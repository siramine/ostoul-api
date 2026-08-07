-- +goose Up
-- Pilot-Trust Gate A1: remove migration-seeded loginable accounts and demo jobs.
-- Historical INSERTs in 000004 / 000011 / 000020 remain for goose history (forward-only);
-- this migration deletes known seed IDs so fresh and already-applied DBs end with zero
-- default password logins. Local/dev recreates atlas users via `make seed` / cmd/seed.
-- Ops one-shot (same deletes): scripts/purge-dev-seed.sql
-- First real Admin: go run ./cmd/bootstrap (see docs/deploy.md § Bootstrap).

-- Demo dispatch fixtures from 000020 (child → parent).
DELETE FROM job_events WHERE id LIKE 'jevt_demo_%' OR job_id LIKE 'job_demo_%';
DELETE FROM job_pods WHERE id LIKE 'jpod_demo_%' OR job_id LIKE 'job_demo_%' OR stop_id LIKE 'jstop_demo_%';
DELETE FROM job_stops WHERE id LIKE 'jstop_demo_%' OR job_id LIKE 'job_demo_%';
DELETE FROM jobs WHERE id LIKE 'job_demo_%';
DELETE FROM dvir_templates WHERE id = 'dvir_tpl_demo';

-- Auth + catalog rows for known seed logins (password bcrypt for "password").
DELETE FROM org_users WHERE id IN ('user_dispatcher', 'user_viewer', 'user_admin')
   OR user_id IN ('user_dispatcher', 'user_viewer', 'user_admin');
DELETE FROM tenant_memberships WHERE user_id IN ('user_dispatcher', 'user_viewer', 'user_admin');
DELETE FROM users WHERE id IN ('user_dispatcher', 'user_viewer', 'user_admin');

-- Phase-4 demo org (memberships only referenced seed atlas users).
DELETE FROM tenant_memberships WHERE tenant_id = 'org_demo';
DELETE FROM subscriptions WHERE tenant_id = 'org_demo';
DELETE FROM onboarding_states WHERE tenant_id = 'org_demo';
DELETE FROM tenants WHERE id = 'org_demo';

-- org_atlas tenant + rule_overspeed may remain as empty scaffolding for `make seed`.
-- They are not loginable without the users above. Production should create a real
-- tenant via cmd/bootstrap and ignore/delete org_atlas if unused.

-- +goose Down
-- Intentionally empty: re-inserting weak seed passwords is not supported.
-- Restore local demo logins with: make seed
SELECT 1;
