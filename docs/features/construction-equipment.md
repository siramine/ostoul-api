# Feature: Construction / heavy equipment

| Field | Value |
|-------|-------|
| **Status** | CX1 implemented — hours ledger + utilization; next CX2 worksites |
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
- Alerts: `after_hours_movement`, `unauthorized_site_exit`, `excessive_idle`, `hour_meter_gap`
- Optional CX3 hook into `maintenance_depth` hour thresholds
- Web nav **Construction**

### Out of scope

- Video / ADAS, route optimization
- Attachment tracking until CX4 sold (D13)

## Waves

| Wave | Scope | Next |
|------|-------|------|
| **CX1** | VCS engine hours + ledger + utilization | **done** → CX2 |
| **CX2** | Worksites, assignments, after-hours alerts | → CX3 or sell |
| **CX3** | Maintenance by hours | → polish |
| **CX4** | Attachments / low-freq devices | only if SKU sold |

**CX1 shipped:** `construction_assets` + `construction_hour_ledger` (migration `000086`); worker `construction-hours` on `position.received` (CAN attrs preferred, ignition estimate labeled `estimated`); APIs `GET/PATCH /construction/assets…`, `GET /construction/hours`, `GET /construction/reports/utilization`; event `construction.hours_updated`; web Construction nav (Hour meters + Utilization). Starter → 403.

## Dependencies

- Vehicles, geofences, VCS, alerts, optional `maintenance_depth`, billing `construction`

## API / DB / events / UI

See parent plan §5. Gate: entitlement `construction`.

## Exit (MVP = CX1+CX2)

- Hours non-decreasing (CAN) or labeled estimated
- Worksite + after-hours alert; utilization report; starter 403
