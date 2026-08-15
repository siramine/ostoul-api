# Feature: Waste / municipal collection

| Field | Value |
|-------|-------|
| **Status** | implemented (WM1–WM4 done) |
| **Owner** | platform |
| **Created** | 2026-08-13 |
| **Updated** | 2026-08-15 |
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
| **WM1** | Contracts, routes, stops (map-first) — **done** 2026-08-15 | → WM2 |
| **WM2** | Run generate/assign + progress board — **done** 2026-08-15 | → WM3 |
| **WM3** | Dwell/confirm verify + miss detection — **done** 2026-08-15 | → WM4 |
| **WM4** | Evidence + contract PDF/CSV — **done** 2026-08-15 | → polish |

## Dependencies

- Geofences, vehicles, drivers, storage (WM4), alerts, billing `waste`; optional POD patterns from dispatch

## API / DB / events / UI

See parent plan §6. Gate: entitlement `waste`.

**WM1 shipped:** `waste_contracts`, `waste_routes`, `waste_stops`; HTTP contracts/routes/stops + reorder; web Contracts + Routes (map-first); starter → 403.

**WM2 shipped:** `waste_runs`, `waste_run_stops`; generate by weekday mask; start/complete + progress; events `waste.run_started` / `waste.run_completed`; web Today’s runs.

**WM3 shipped:** `waste_stop_events`, `waste_misses`; `POST …/service` (driver confirm via `withDriverWrite`, assigned run only) + dwell ≥45s via `waste-progress` worker (`geofence.entered` / `position.received`); `POST …/skip`; complete / end-of-window miss sweep + alerts `waste_stop_missed` / `waste_route_incomplete`; events `waste.stop_serviced` / `waste.stop_missed` / `waste.route_incomplete`; web service/skip on progress + Misses list.

**WM4 shipped:** optional multipart `photo` on `POST …/service` → `evidence_object_key` on `waste_stop_events`; `GET …/evidence`; `GET /waste/reports/completion?contractId=&from=&to=` (JSON / CSV / PDF); web Completion reports + optional photo on Today’s runs.

## Exit (MVP = WM1–WM3; WM4 = evidence/reports)

- [x] Map route with ordered stops (WM1)
- [x] Generate run for a weekday (WM2)
- [x] Dwell or confirm marks stop serviced; incomplete run creates misses (WM3)
- [x] Completion report counts serviced vs missed by contract (WM4)
- [x] Starter → 403 on `/waste/*`
