# Feature: Driver day aggregate + general SOS

| Field | Value |
|-------|-------|
| **Status** | draft |
| **Owner** | mobile / platform |
| **Created** | 2026-08-26 |
| **Updated** | 2026-08-26 |
| **Related ADRs** | mobile-four-apps-implementation-plan §11 (M1) |

## Goal / problem statement

Ostoul Driver M1 composes My Day on the client and can only fire SOS on an in-progress school run. Dispatch-only and mixed-day drivers need a unified day payload and a general SOS path.

## Scope

### In scope

- `GET /drivers/me/day` — shifts, jobs, school runs, waste runs, FS SLA hints, assigned vehicle, GPS policy
- `POST /drivers/me/sos` + alert type `driver_sos` (any in-progress work; not school-only)
- Driver-scoped positions stream (or GET) so Navigate never requires filtering the whole fleet
- Confirm job/school route APIs suffice for free-flow in-app TBT; else document driver OSRM `/route`

### Out of scope

- `POST /drivers/me/positions` (wave M5)
- Waste skip reason enum persistence (M5)
- Full school board / waste stop UX (client M5)

## Dependencies

- Domains: dispatch, school, waste, alerts, positions
- Feature docs: [dispatch-jobs](dispatch-jobs.md), school driver, platform alerts
- Plan: [mobile-four-apps-implementation-plan.md](../mobile-four-apps-implementation-plan.md) §7 / §11

## API changes

- Endpoints:
  - `GET /drivers/me/day` (auth: driver-linked org JWT)
  - `POST /drivers/me/sos` (Idempotency-Key; creates `driver_sos` alert)
  - Driver-scoped positions (path TBD — prefer not exposing `/vehicles/positions` fleet to RoleDriver)
- Auth / tenant notes: `users.driver_id` required; never mint fleet-wide map for Driver

## Database changes

- Alert type enum / rule: `driver_sos` if not already present
- No second job engine

## Event changes

- Produced: `driver.sos` (or reuse alert pipeline)
- Consumed: Fleet Manager attention / SOS overlay

## UI changes

- ostoul-driver: drop DayComposer when `/day` ships; wire SOS hold to `/drivers/me/sos` when no school run
- ostoul-manager: ack `driver_sos` like `school_sos`

## Edge cases

- SOS outside any in-progress work → 400
- Idempotent SOS replay → 409 treated as success by clients
- Driver without `fleet` entitlement must still get own vehicle position

## Rollout plan

- Feature flag: none for M1 ticket; ship behind entitlement as needed
- Client already filters `/vehicles/positions` by `vehicleId` until scoped stream lands
- Rollback: keep school SOS path

## Acceptance

- [ ] Dispatch-only driver: My Day from `/day` or composer; SOS via `/drivers/me/sos`
- [ ] School run: existing `/school/driver/runs/{id}/sos` unchanged
- [ ] Navigate cannot list other vehicles’ positions
