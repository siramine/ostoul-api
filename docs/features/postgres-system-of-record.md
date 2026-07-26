# Feature: Postgres system of record

| Field | Value |
|-------|-------|
| **Status** | implemented |
| **Owner** | platform |
| **Created** | 2026-07-26 |
| **Updated** | 2026-07-26 |
| **Related ADRs** | ADR-0003, ADR-0004, ADR-0007 |

## Goal / problem statement

Persist fleets, vehicles, devices, alerts, and positions across restarts with tenant isolation.

## Scope

### In scope

- Goose migrations, pgx pool, postgres repositories
- Outbox + processed_events tables
- Wire `cmd/api` to Postgres by default

### Out of scope

- TimescaleDB
- Full OpenAPI surface

## Dependencies

- Domains: tenants, fleets, vehicles, devices, alerts, telemetry
- External: Postgres 16

## API changes

- Same CRUD routes; persistence backend changes

## Database changes

- See migrations `000002`+

## Event changes

- Outbox rows for `position.received` etc.

## UI changes

- None directly

## Edge cases

- Missing tenant filter
- Concurrent outbox pollers

## Rollout plan

- `OSTOUL_STORE=postgres` default; memory for unit tests

## Open questions

- None
