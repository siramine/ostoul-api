# Feature: Job Stops & ETA

| Field | Value |
|-------|-------|
| **Status** | implemented |
| **Owner** | product |
| **Created** | 2026-08-01 |
| **Updated** | 2026-08-14 |

## Goal / problem statement

Jobs need ordered stops with time windows and live ETAs so dispatchers see at-risk deliveries before they fail SLA.

## Scope

### In scope

- `job_stops` CRUD, reorder, arrive/complete/skip
- ETA worker: **OSRM road duration** when `OSTOUL_OSRM_URL` is set (`Route(vehicle → next pending/en_route stop)` → `eta_at = now + DurationS`); otherwise haversine distance ÷ max(ping speed, 25 km/h)
- Haversine fallback on routing disabled / timeout / 5xx / `NoRoute` (never fails the position pipeline). Source tracked via metrics `ostoul_eta_source_total{source}` / `ostoul_routing_fallback_total{reason}` (no DB column)
- Throttled per vehicle (`OSTOUL_ETA_MIN_INTERVAL_SEC`, default 20s)
- `job.late` when past `window_end` and stop incomplete
- Auto-arrive modes via `OSTOUL_AUTO_ARRIVE=suggest|auto|off` (default **suggest**): proximity (geofence or 150 m) emits `stop.arrive_suggested` once; `auto` mutates arrive
- Map overlay: OSRM road polyline when `GET /jobs/{id}/route` returns geometry; otherwise straight-line segments between stops (web)
- Public tracking: `GET /public/track/{token}` may include snapped `routeGeometry` (link `locationPrecisionM`; free-flow honesty; TTL-cached; omit when OSRM off)
- Free-flow honesty: UI labels road path as free-flow (not traffic-aware)
- Single-job stop optimize: `POST /jobs/{id}/optimize` (+ `/optimize/apply` or `apply=true`) suggests a shorter free-flow order (≤12 pending stops); web confirms before apply
- COMP-10 dispatch intel on `GET /jobs/{id}/route`: `etaSource` / `freeFlow` / restriction + depot + profitability hints — traffic mode stays honest unavailable ([dispatch-intel-v2.md](dispatch-intel-v2.md))

### Out of scope (current ship)

- Live traffic / commercial providers (OSRM is **free-flow OSM** — do not claim “traffic-aware” in UI copy; COMP-10 exposes `etaMode=traffic` as unavailable until a provider ADR)
- Browser → OSRM (all routing via ostoul-api)
- Multi-vehicle VRP / capacity solver (assessment C3 full)

### Planned (OSRM)

R5 single-job optimize shipped (`POST /jobs/{id}/optimize`). Multi-vehicle VRP remains out of scope — see [osrm-routing.md](osrm-routing.md) and [osrm-integration-plan.md](../osrm-integration-plan.md) (wave R6 polish). Trip map-matching shipped in R3 (`GET /trips/{id}/route?matched=1`).
## Dependencies

- dispatch jobs, telemetry `position.received`, vehicle_current_state
- optional: OSRM via `internal/routing` (`OSTOUL_OSRM_URL`)

## API / DB / Events

- Stops nested under `/jobs/{id}/stops…`
- Table `job_stops` (`arrive_suggested`, `late_notified`, `eta_at`)
- Events: `stop.arrived`, `stop.arrive_suggested`, `stop.completed`, `job.late`
