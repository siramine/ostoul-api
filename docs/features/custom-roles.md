# Feature: Custom Roles / Fine-grained Permissions

| Field | Value |
|-------|-------|
| **Status** | implemented |
| **Owner** | platform |
| **Created** | 2026-08-09 |
| **Updated** | 2026-08-09 |
| **Related ADRs** | ADR-0003, ADR-0004 |

## Goal / problem statement

Enterprise admins need least-privilege custom roles beyond the built-in Admin / Dispatcher / Manager / Viewer / Driver set, enforced on write handlers first.

## Scope

### In scope

- Permission catalog (code constants + `GET /permissions`)
- Tenant custom roles with permission keys
- Assign custom role to org users via `tenant_memberships.role` / `org_users.role` (role id or built-in name)
- Built-in Admin / Dispatcher / Manager / Viewer / Driver remain defaults (not deletable)
- Coarse RBAC unchanged for built-ins; custom roles map permissions → `PermRead` / `PermWrite` / `PermAdmin` / `PermDriverWrite`
- Fine-grained checks on selected write surfaces (vehicles, jobs, work orders, catalog mutations)
- Entitlement `custom_roles` (Enterprise)
- Audit on role create/update/delete

### Out of scope

- Replacing JWT role claim with permission arrays (roles still carry a single role string)
- Per-resource ACLs
- Event-bus changes

## Dependencies

- Domains: auth/rbac, catalog org users
- Feature docs: identity-ent, jwt-oidc-auth, admin-real

## API changes

- `GET /api/v1/permissions` — catalog
- `GET/POST /api/v1/roles`
- `GET/PATCH/DELETE /api/v1/roles/{id}`
- Org user invite/update already accepts `role`; custom role ids are valid when entitlement is on

## Database changes

- `custom_roles` (`id`, `tenant_id`, `name`, `description`, `permissions` TEXT[], timestamps)
- Migration `000050_custom_roles.sql`

## Event changes

- None

## UI changes

- ostoul-web Administration → Roles list + FormSpec; Users role select includes custom roles when loaded

## Edge cases

- Cross-tenant role → 404
- Cannot delete built-in names; cannot delete role still assigned to members
- Viewer-equivalent custom role (read-only permissions) cannot call `withWrite` routes
- Starter/Professional without entitlement → custom role CRUD 403; built-ins only

## Rollout plan

- Entitlement `custom_roles` on Enterprise; goose migration

## Open questions

- None for MVP
