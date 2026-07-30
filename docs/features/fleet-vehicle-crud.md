# Feature: Fleet & Vehicle CRUD

| Field | Value |
|-------|-------|
| **Status** | implemented |
| **Owner** | platform |
| **Created** | 2026-07-26 |
| **Updated** | 2026-07-26 |
| **Related ADRs** | ADR-0003, ADR-0004 |

## Goal / problem statement

ostoul-web needs tenant-scoped fleet and vehicle management over Postgres with JWT auth.

## Scope

### In scope

- `GET/POST /api/v1/fleets`, `GET /api/v1/fleets/{id}`
- `GET/POST /api/v1/vehicles`, `GET/PATCH /api/v1/vehicles/{id}`
- `POST /api/v1/vehicles/{id}/assign-driver` (syncs `drivers.vehicle_plate`)
- `POST /api/v1/drivers/{id}/assign-vehicle` (syncs `vehicles.driver_id` + plate)
- JWT auth; optional `X-Org-Id` override (403 without membership)

### Out of scope

- Live position embedding on vehicle list responses

## Dependencies

- Domains: auth, tenants, fleets, vehicles
- External systems: Postgres

## API changes

- See `docs/api/overview.md` / `docs/api/implemented.md`

## Database changes

- `fleets`, `vehicles` tables via migrate/seed

## Event changes

- None

## UI changes

- ostoul-web fleets/vehicles against live API

## Edge cases

- Missing plate validation
- Cross-tenant ID access must 404

## Rollout plan

- `make migrate` + `make seed`; `OSTOUL_STORE=postgres` default

## Open questions

- Fleet vs vehicle-group naming alignment with UI
