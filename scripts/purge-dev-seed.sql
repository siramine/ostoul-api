-- One-shot purge of known migration seed logins / demo jobs (Pilot-Trust Gate A1).
-- Prefer applying goose migration 000040_purge_dev_seed_logins.sql via `make migrate`.
-- Use this script only for cutover DBs where you need the same deletes without waiting
-- for goose version tracking (idempotent).
--
--   psql "$OSTOUL_DATABASE_URL" -f scripts/purge-dev-seed.sql
--   # or: make purge-dev-seed
--
-- After purge, production first Admin: go run ./cmd/bootstrap ...
-- Local demo logins: make seed

BEGIN;

DELETE FROM job_events WHERE id LIKE 'jevt_demo_%' OR job_id LIKE 'job_demo_%';
DELETE FROM job_pods WHERE id LIKE 'jpod_demo_%' OR job_id LIKE 'job_demo_%' OR stop_id LIKE 'jstop_demo_%';
DELETE FROM job_stops WHERE id LIKE 'jstop_demo_%' OR job_id LIKE 'job_demo_%';
DELETE FROM jobs WHERE id LIKE 'job_demo_%';
DELETE FROM dvir_templates WHERE id = 'dvir_tpl_demo';

DELETE FROM org_users WHERE id IN ('user_dispatcher', 'user_viewer', 'user_admin')
   OR user_id IN ('user_dispatcher', 'user_viewer', 'user_admin');
DELETE FROM tenant_memberships WHERE user_id IN ('user_dispatcher', 'user_viewer', 'user_admin');
DELETE FROM users WHERE id IN ('user_dispatcher', 'user_viewer', 'user_admin');

DELETE FROM tenant_memberships WHERE tenant_id = 'org_demo';
DELETE FROM subscriptions WHERE tenant_id = 'org_demo';
DELETE FROM onboarding_states WHERE tenant_id = 'org_demo';
DELETE FROM tenants WHERE id = 'org_demo';

COMMIT;
