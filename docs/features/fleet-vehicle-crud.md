# Feature: Fleet & Vehicle CRUD (API skeleton)

| Field | Value |
|-------|-------|
| **Status** | implemented |
| **Owner** | platform |
| **Created** | 2026-07-26 |
| **Updated** | 2026-07-26 |
| **Related ADRs** | ADR-0003 |

## Goal / problem statement

ostoul-web needs tenant-scoped fleet and vehicle management. Scaffold REST endpoints with clean service boundaries and in-memory persistence for local development.

## Scope

### In scope

- `GET/POST /api/v1/fleets`, `GET /api/v1/fleets/{id}`
- `GET/POST /api/v1/vehicles`, `GET /api/v1/vehicles/{id}`
- Stub bearer auth + `X-Org-Id`

### Out of scope

- Postgres persistence
- Assign driver / live positions

## Dependencies

- Domains: auth, tenants, fleets, vehicles
- External systems: none

## API changes

- See `docs/api/overview.md`

## Database changes

- None yet (memory)

## Event changes

- None

## UI changes

- Future: replace mock fleets/vehicles in ostoul-web

## Edge cases

- Missing plate validation
- Cross-tenant ID access must 404

## Rollout plan

- Local only until DB wired

## Open questions

- Fleet vs vehicle-group naming alignment with UI
