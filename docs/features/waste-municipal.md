# Feature: Waste / municipal collection

| Field | Value |
|-------|-------|
| **Status** | approved |
| **Owner** | platform |
| **Created** | 2026-08-13 |
| **Updated** | 2026-08-13 |
| **Parent plan** | [o13-verticals-implementation-plan.md](../o13-verticals-implementation-plan.md) |

**Locked defaults:** D4 `waste` Pro+; D9 stop verify = geofence dwell (default 45s) **or** driver confirm; D11 map-first routes/stops; no video for MVP.

## Goal / problem statement

Municipal / waste fleets need planned collection routes, run-day completion, missed segments, stop verification, service evidence, and contract reporting.

## Scope

### In scope

- `internal/waste` under `/api/v1/waste/…`
- Entitlement `waste` (Professional+)
- Contracts, routes, ordered stops, runs, stop events, misses, completion reports
- Alerts: `waste_stop_missed`, `waste_route_incomplete` (+ optional unauthorized dump later)
- Web nav **Waste**; driver confirm via existing ops/driver surfaces (no new native app in O13)

### Out of scope

- Route *optimization* solvers
- Camera / video verification
- New native mobile apps

## Waves

| Wave | Scope | Next |
|------|-------|------|
| **WM1** | Contracts, routes, stops (map-first) | → WM2 |
| **WM2** | Run generate/assign + progress board | → WM3 |
| **WM3** | Dwell/confirm verify + miss detection | → WM4 or sell |
| **WM4** | Evidence + contract PDF/CSV | → polish |

**Do not** start WM1 until F0 is done. Prefer after FS2 if solo (shared evidence lessons).

## Dependencies

- Geofences, vehicles, drivers, storage (WM4), alerts, billing `waste`; optional POD patterns from dispatch

## API / DB / events / UI

See parent plan §6. Gate: entitlement `waste`.

## Exit (MVP = WM1–WM3)

- Map route + generate run; service/miss tracking; completion counts; starter 403
