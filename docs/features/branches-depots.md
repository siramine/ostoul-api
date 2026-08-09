# Feature: Branches / Depots

| Field | Value |
|-------|-------|
| **Status** | implemented |
| **Owner** | platform |
| **Created** | 2026-08-09 |
| **Updated** | 2026-08-09 |
| **Related ADRs** | ADR-0003, ADR-0004 |

## Goal / problem statement

Multi-depot enterprises need explicit branches (depots/subsidiaries) and branch-scoped visibility for vehicles, drivers, and jobs — without changing the event engine.

## Scope

### In scope

- `branches` CRUD (explicit entity; sites remain hardware/geo locations)
- Optional `sites.branch_id` — a site belongs to at most one branch (map place ↔ org scope)
- `branch_members` membership (`user_id` ↔ `branch_id`)
- Optional `branch_id` on vehicles, drivers, jobs
- List filters: non-Admin members see only their branches (+ unassigned `branch_id=''`); Admin override sees all
- Query `?branchId=` for Admin / unrestricted callers
- Entitlement `branches` (Enterprise)
- Audit on branch mutations and membership changes

### Out of scope

- Merging sites into branches (sites stay map entities)
- Kafka / outbox / worker changes
- Cross-tenant sharing
- Soft-delete / restore (O11)

## Dependencies

- Domains: auth (principal roles), vehicles, catalog drivers, dispatch jobs
- Feature docs: fleet-vehicle-crud, identity-ent, dispatch-jobs

## API changes

- `GET/POST /api/v1/branches`
- `GET/PATCH/DELETE /api/v1/branches/{id}`
- `GET/PUT /api/v1/branches/{id}/members` (replace membership set for a branch)
- `GET /api/v1/me/branches` — caller's branch memberships
- Vehicles/drivers/jobs lists honor branch scope when entitlement is active

## Database changes

- `branches`, `branch_members`
- `vehicles.branch_id`, `drivers.branch_id`, `jobs.branch_id`
- `sites.branch_id` (optional link; migration `000052_sites_branch.sql`)
- Migration `000049_branches.sql`

## Event changes

- None

## UI changes

- ostoul-web Locations → Branches list + FormSpec; site/vehicle/driver/job forms gain optional `branchId` entity picker

## Edge cases

- Cross-tenant branch → 404
- Non-Admin with zero memberships → only unassigned (`branch_id=''`) rows
- Admin / API-key admin → no branch filter
- Missing entitlement → branch CRUD 403; existing list endpoints remain unscoped

## Rollout plan

- Entitlement `branches` on Enterprise; goose migration
- Existing rows keep empty `branch_id` (visible to all members)

## Open questions

- None for MVP
