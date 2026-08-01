# Feature: Job Stops & ETA

| Field | Value |
|-------|-------|
| **Status** | implemented |
| **Owner** | product |
| **Created** | 2026-08-01 |
| **Updated** | 2026-08-01 |

## Goal / problem statement

Jobs need ordered stops with time windows and live ETAs so dispatchers see at-risk deliveries before they fail SLA.

## Scope

### In scope

- `job_stops` CRUD, reorder, arrive/complete/skip
- ETA worker: haversine distance / max(avg speed 1h, 25 km/h)
- `job.late` when past `window_end` and stop incomplete
- Auto-arrive modes via `OSTOUL_AUTO_ARRIVE=suggest|auto|off` (default **suggest**): proximity (geofence or 150 m) emits `stop.arrive_suggested` once; `auto` mutates arrive
- Map overlay straight-line segments when a job is selected (web)

### Out of scope

- OSRM/Google traffic routing

## Dependencies

- dispatch jobs, telemetry `position.received`, vehicle_current_state

## API / DB / Events

- Stops nested under `/jobs/{id}/stops…`
- Table `job_stops` (`arrive_suggested`, `late_notified`, `eta_at`)
- Events: `stop.arrived`, `stop.arrive_suggested`, `stop.completed`, `job.late`
