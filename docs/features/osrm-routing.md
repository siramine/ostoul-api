# Feature: OSRM road routing

| Field | Value |
|-------|-------|
| **Status** | R3 done — road ETAs + job polylines + trip map-match; R4+ pending |
| **Owner** | platform |
| **Created** | 2026-08-14 |
| **Updated** | 2026-08-14 |
| **Parent plan** | [osrm-integration-plan.md](../osrm-integration-plan.md) |
| **Related** | [job-stops-eta.md](job-stops-eta.md), [dispatch-jobs.md](dispatch-jobs.md), [traccar-position-ingestion.md](traccar-position-ingestion.md), [trip-alert.md](trip-alert.md), [school-transport.md](school-transport.md) |

**Locked defaults (parent plan):** D1 OSRM only (no Valhalla); D4 `OSTOUL_OSRM_URL`; D5 haversine fallback; D8 free-flow honesty (no traffic claims); D9 server-side only; D11 single-job optimize only (no full VRP); D12 no isochrones.

## Goal / problem statement

Ostoul already runs OSRM for Morocco sim road-follow. Production ETAs, job map overlays, trips, and school live distance still use crow-flies (haversine). Operators and customers need road-realistic times and paths without a paid routing API.

## Scope

### In scope

- Shared `internal/routing` client over OSRM (`/route`, `/table`, `/match`, `/nearest`)
- Always-on compose/staging OSRM (Morocco MLD extract)
- Road ETAs in dispatch `ETAWorker` (R1)
- Job + tracking road polylines (R2)
- Trip map-matching (R3)
- School live / arrival ETA on roads (R4)
- Single-job stop optimize + assign road-time hints (R5)
- Optional detour / truck profile / extract refresh (R6)

### Out of scope

- Live traffic, Valhalla, Google/Mapbox Directions
- Isochrones / coverage polygons
- Multi-vehicle VRP / capacity solver (assessment C3 full)
- Browser calling OSRM directly
- Changing geofence / auto-arrive proximity rules

## Waves

| Wave | Scope | Next |
|------|-------|------|
| **R0** | Client + ops + sim share URL | → R1 |
| **R1** | Road ETAs + fallback | **done** → R2 |
| **R2** | `GET /jobs/{id}/route` + map polyline | **done** → R3 |
| **R3** | Trip `/match` (ephemeral `?matched=1`) | **done** → R4 or R5 |
| **R4** | School road distance/ETA | → R5 |
| **R5** | Optimize + assign assist | → R6 |
| **R6** | Detour, truck profile, refresh runbook | polish |

## Features that benefit

| Consumer | Wave | Benefit |
|----------|------|---------|
| Job stop `eta_at` / `job.late` | R1 | Road duration |
| Public tracking / field-service portal | R1–R2 | Trustworthy ETA + path |
| Fleet map job overlay | R2 | Road polyline |
| Driver My Jobs ETA | R1 | Same source as dispatch |
| Trip route / `distance_km` | R3 | Snap-to-road playback (`matchedGeometry`); persist km = R3b |
| School parent live + arrival imminent | R4 | Road ETA/distance |
| School route map corridor | R4 | Geometry from stops |
| Job stop reorder suggest | R5 | `/table` matrix |
| Assign assist | R5 | Road time to first stop |
| Simulate road-follow | R0 | Shared client/graph |
| Exception board / SLA narrative | R1+ | Better late signals |
| Waste / depot return (later) | R2+ | Path + return ETA hooks |
| Planned vs actual reports | R6 | Matched vs planned km/min |

## Dependencies

- Domains: dispatch, trips, school, billing entitlements (existing flags)
- External: OSRM `osrm-routed` + Morocco OSM extract (`make osrm-build`)
- Existing sim: `OSTOUL_SIM_OSRM_URL`, compose profile `osrm`

## API / DB / Events / UI

See parent plan §§6–9. Prefer no migration until R3b/R4 persistence is required.

**R3a:** `GET /trips/{id}/route?matched=1` returns raw `points` plus optional `matchedGeometry` / `matchedDistanceM` / `source=osrm_match`. Match is compute-on-read; trip worker never calls Match on ingest. Empty `OSTOUL_OSRM_URL` or Match failure → raw breadcrumbs only.

## Edge cases

- OSRM down / timeout → haversine or omit geometry; never block position ingest
- `NoRoute` / `NoMatch` (off-network coords) → fallback
- Throttle + singleflight per vehicle→stop to protect OSRM under load
- Match traces chunked when >100 points
- Optimize capped (≤12 stops)

## Rollout plan

- Flag: empty `OSTOUL_OSRM_URL` = routing off (instant rollback)
- Staging before pilot; compare ETA metrics vs haversine
- Monitoring: OSRM latency, fallback rate, error codes

## Open questions

See parent plan §14.
