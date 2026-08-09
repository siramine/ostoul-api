# Feature: Warranty & RMA

| Field | Value |
|-------|-------|
| **Status** | implemented |
| **Owner** | platform |
| **Created** | 2026-08-09 |
| **Updated** | 2026-08-09 |
| **Related ADRs** | ADR-0003, ADR-0004 |

## Goal / problem statement

Sell hardware warranty and replacement honestly: record warranty windows per device, open RMA cases, swap replacement devices onto vehicles without rewriting telemetry history.

## Scope

### In scope

- Warranty CRUD per device (start/end, provider, terms, status)
- RMA cases with approve / reject / replace / close
- Replacement uses existing `devices.Unassign` + `devices.Assign`
- Entitlement `warranty` (Professional+)
- Audit on mutations; tenant isolation

### Out of scope

- Position / trip history rewrite for “data continuity”
- New Kafka events
- Automatic install session creation

## Dependencies

- Domains: devices
- Feature docs: hardware-sim-inventory

## API changes

- `GET/POST /api/v1/warranties`, `GET/PATCH /api/v1/warranties/{id}`
- `GET/POST /api/v1/rma`, `GET/PATCH /api/v1/rma/{id}`
- `POST /api/v1/rma/{id}/approve|reject|replace|close`

## Database changes

- `device_warranties`, `rma_cases` — migration `000046_warranty_rma.sql`

## Event changes

- None

### Replacement semantics

Historical positions keep their original `device_id`. Continuity is operational: the vehicle is bound to the replacement device going forward. Do not rewrite telemetry.

## UI changes

- ostoul-web Fleet → Warranties, RMA lists + FormSpec manage actions

## Edge cases

- Cross-tenant IDs → 404
- Replace requires `replacementDeviceId` in same tenant
- Closed/rejected RMA is terminal for approve/replace

## Rollout plan

- Entitlement `warranty`; goose migration

## Open questions

- None for MVP
