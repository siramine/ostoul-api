# Feature: Construction / heavy equipment

| Field | Value |
|-------|-------|
| **Status** | CX1–CX3 implemented — hours + worksites/after-hours + hour-based maintenance; next sell MVP or CX4 |
| **Owner** | platform |
| **Created** | 2026-08-13 |
| **Updated** | 2026-08-15 |
| **Parent plan** | [o13-verticals-implementation-plan.md](../o13-verticals-implementation-plan.md) |

**Locked defaults:** D3 `construction` Pro+; D8 engine hours prefer CAN/attrs, else estimate from ignition-on; D11 map-first worksites.

## Goal / problem statement

Construction fleets need engine hours, utilization, worksite geofences, after-hours / unauthorized movement, idle, and hour-based maintenance hooks — as a Professional+ vertical.

## Scope

### In scope

- `internal/construction` under `/api/v1/construction/…`
- Entitlement `construction` (Professional+)
- Assets, hour ledger, worksites, assignments, movement events, utilization report
- Alerts: `after_hours_movement`, `unauthorized_site_exit`, `excessive_idle`, `hour_meter_gap`, `maintenance_hours_due` (CX3)
- CX3 hook into `maintenance_depth` hour thresholds
- Web nav **Construction**

### Out of scope

- Video / ADAS, route optimization
- Attachment tracking until CX4 sold (D13)

## Waves

| Wave | Scope | Next |
|------|-------|------|
| **CX1** | VCS engine hours + ledger + utilization | **done** |
| **CX2** | Worksites, assignments, after-hours alerts | **done** |
| **CX3** | Maintenance by hours | **done** → sell or CX4 |
| **CX4** | Attachments / low-freq devices | only if SKU sold |

**CX1 shipped:** `construction_assets` + `construction_hour_ledger` (migration `000086`); worker `construction-hours` on `position.received`; APIs assets/hours/utilization; web Hour meters + Utilization.

**CX2 shipped:** `construction_worksites` + `construction_assignments` + `construction_movement_events` (migration `000087`); worker `construction-site` on `geofence.exited` + after-hours `position.received`; APIs worksites CRUD, assignments, movement-events list/ack; events `construction.after_hours_movement`, `construction.unauthorized_exit`; alerts `after_hours_movement` / `unauthorized_site_exit`; web Worksites (map-first) + Movement board. Starter → 403.

**CX3 shipped:** `interval_hours` on `maintenance_templates`; `engine_hours_due` / `meter_interval_hours` on `work_orders`; `maintenance_hour_schedules` (migration `000088`); worker `construction-maintenance` on `construction.hours_updated` (requires `maintenance_depth`); auto-materialize WO + `maintenance_hours_due` alert; APIs `/maintenance/hour-schedules`; dispatch soft warn `engine_hours_service_due`; web template `intervalHours` + enroll hour schedule.

## Dependencies

- Vehicles, geofences, VCS, alerts, `maintenance_depth`, billing `construction`

## API / DB / events / UI

See parent plan §5. Gate: entitlement `construction` (hours/worksites); hour schedules gate `maintenance_depth`.

## Exit (MVP = CX1+CX2; CX3 nice-to-have)

- Hours non-decreasing (CAN) or labeled estimated
- Worksite + after-hours alert; utilization report; starter 403
- Hour-interval templates → scheduled WOs when ledger crosses threshold
