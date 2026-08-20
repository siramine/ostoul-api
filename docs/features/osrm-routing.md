# Feature: OSRM road routing

| Field | Value |
|-------|-------|
| **Status** | R0–R6 + R3b complete — persist matched trip geometry on finalize |
| **Owner** | platform |
| **Created** | 2026-08-14 |
| **Updated** | 2026-08-15 |
| **Parent plan** | [osrm-integration-plan.md](../osrm-integration-plan.md) |
| **Related** | [job-stops-eta.md](job-stops-eta.md), [dispatch-jobs.md](dispatch-jobs.md), [traccar-position-ingestion.md](traccar-position-ingestion.md), [trip-alert.md](trip-alert.md), [school-transport.md](school-transport.md), [branches-depots.md](branches-depots.md), [ops/osrm-extract-refresh.md](../ops/osrm-extract-refresh.md) |

**Locked defaults (parent plan):** D1 OSRM only (no Valhalla); D4 `OSTOUL_OSRM_URL`; D5 haversine fallback; D8 free-flow honesty (no traffic claims); D9 server-side only; D11 single-job optimize only (no full VRP); D12 no isochrones.

## Goal / problem statement

Ostoul already runs OSRM for Morocco sim road-follow. Production job ETAs, map overlays, trips, and school live use road routing when `OSTOUL_OSRM_URL` is set (haversine / straight-line fallback when off). Operators and customers need road-realistic times and paths without a paid routing API.

## Scope

### In scope

- Shared `internal/routing` client over OSRM (`/route`, `/table`, `/match`, `/nearest`)
- Always-on compose/staging OSRM (Morocco MLD extract)
- Road ETAs in dispatch `ETAWorker` (R1)
- Job + tracking road polylines (R2)
- Trip map-matching (R3a ephemeral + R3b persist on finalize)
- School live / arrival ETA on roads (R4)
- Single-job stop optimize + assign road-time hints (R5)
- Detour alert (tenant opt-in), truck/bus extract profiles, extract refresh runbook, planned-vs-actual on job complete, return-to-depot ETA (R6)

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
| **R2** | `GET /jobs/{id}/route` + map polyline + public track snapped geometry | **done** → R3 |
| **R3a** | Trip `/match` ephemeral `?matched=1` | **done** |
| **R3b** | Persist `matched_geometry` / `matched_distance_km` on trip complete | **done** |
| **R4** | School road distance/ETA + route corridor | **done** → R5 |
| **R5** | Optimize + assign assist | **done** → R6 |
| **R6** | Detour, truck/bus, refresh runbook, planned-vs-actual, return-to-depot | **done** |

## Features that benefit

| Consumer | Wave | Benefit |
|----------|------|---------|
| Job stop `eta_at` / `job.late` | R1 | Road duration |
| Public tracking / field-service portal | R1–R2 | Trustworthy ETA + path |
| Fleet map job overlay | R2 | Road polyline |
| Public tracking `/t/:token` | R2 | Snapped free-flow `routeGeometry` (link precision); omit when OSRM off |
| Driver My Jobs ETA | R1 | Same source as dispatch |
| Trip route / `distance_km` | R3 | Snap-to-road playback; persist match on finalize (R3b) |
| School parent live + arrival imminent | R4 | Road ETA/distance |
| School route map corridor | R4 | Geometry from stops |
| Job stop reorder suggest | R5 | `/table` matrix + open TSP ≤12 |
| Assign assist | R5 | `roadEtaSec` on can-assign when `jobId` set |
| Simulate road-follow | R0 | Shared client/graph |
| Exception board / SLA narrative | R1+ | Better late signals |
| Job detour / `route.deviated` | R6 | Tenant-opt-in corridor alert |
| Planned vs actual on complete | R6 | Stop-chain vs GPS km |
| Branches / return-to-depot | R6 | Vehicle → branch depot ETA |

## Dependencies

- Domains: dispatch, trips, school, branches, billing entitlements (existing flags)
- External: OSRM `osrm-routed` + Morocco OSM extract (`make osrm-build`)
- Existing sim: `OSTOUL_SIM_OSRM_URL`, compose profile `osrm`

## API / DB / Events / UI

See parent plan §§6–9.

**R3a:** `GET /trips/{id}/route?matched=1` returns raw `points` plus optional `matchedGeometry` / `matchedDistanceM` / `source=osrm_match`. Match is compute-on-read when nothing stored; trip worker never calls Match on ingest. Empty `OSTOUL_OSRM_URL` or Match failure → raw breadcrumbs only.

**R2 public track:** `GET /public/track/{token}` may include `routeGeometry` ([[lng,lat],…]), `routeSource=osrm`, `freeFlow=true`. Built server-side as vehicle (if shown) → remaining stop coords via OSRM `/route` (simplified), then each vertex snapped with the link’s `locationPrecisionM` (same grid as vehicle approx). Geometry is cached in-process under `tenant|job|fingerprint|precision` with the same TTL as job route (`OSTOUL_OSRM_GEOMETRY_TTL_SEC`, default 120s); invalidated with job route cache on assign / stop reorder / complete. Stop lat/lng are never returned on the public payload. OSRM off / failure / completed job → omit geometry (page still 200). Browser never calls OSRM (D9).

**Ops `/ready`:** Soft OSRM ping only — response includes `routing.configured` / `routing.healthy` when `OSTOUL_OSRM_URL` is set; readiness stays **200** if OSRM is down (Postgres probe alone can fail ready).

**R3b:** Migration `000085` adds nullable `trips.matched_distance_km` + `matched_geometry` (JSONB `[[lng,lat],…]`). **Write happens once on trip finalize** (status → completed in trip worker) via best-effort OSRM `/match`. On success: persist geometry, set `distance_km` = matched km, and `trip.ended` payload includes `distanceSource=osrm_match` (free-flow; not traffic). On failure / routing off: keep GPS haversine `distance_km` and `distanceSource=gps_haversine`. `GET …/route?matched=1` **prefers stored geometry** (works with OSRM down); else R3a ephemeral Match. Rollback: migration Down + unset `OSTOUL_OSRM_URL`.

**R4:** Parent live + `school.arrival_imminent` use `school.EstimateApproach` → OSRM `Route(vehicle→stop)` for `distanceM` / `etaAt` (optional `etaSource`); haversine ÷ speed when routing off/errors. `GET /school/routes/{id}/route` returns free-flow corridor geometry from ordered stops (empty geometry when OSRM off). Entitlement remains `school_transport`.

**R5:** `POST /jobs/{id}/optimize` (suggest; optional `apply=true`) and `POST /jobs/{id}/optimize/apply` reorder pending stops via OSRM `/table` + Held–Karp open path (≤12 stops → else 400). Empty URL / OSRM down → 503. `GET /ops/can-assign?jobId=` may include `roadEtaSec` (omit when routing off). Entitlement `dispatch` only (no new sold flag). Assessment C3 stays **partial** (no multi-vehicle VRP).

**R6:**
- `GET/PATCH /dispatch/settings` — `detourAlertEnabled` (default **false**), `detourCorridorRadiusM` (300), `detourMinMinutes` (5); COMP-10 adds `routeCostPerKm` (0 = profitability cost unavailable). Worker `dispatch-detour` on `position.received` → alert `route_deviation` + event `route.deviated` after continuous off-corridor dwell. Corridor = ordered job stop polyline (no OSRM required; works when routing off).
- Job complete: `job.status_changed` may include `plannedDistanceM` / `actualDistanceM` (stop-chain haversine vs GPS track; **not** traffic-aware). Timeline may add `job.route_report`.
- Ops: [osrm-extract-refresh.md](../ops/osrm-extract-refresh.md); `make osrm-build-truck` / `osrm-build-bus` + `deploy/osrm/*.lua`; `OSTOUL_OSRM_PROFILE`.
- Return-to-depot: nullable `branches.lat` / `branches.lng` (migration `000084`); `GET /branches/{id}/return-eta?vehicleId=` and `GET /vehicles/{id}/return-to-depot` use `routing.EstimateApproach` (OSRM free-flow → haversine fallback); response includes `etaSource` + `freeFlow: true`. Map chip when branches entitlement + selected vehicle has home branch + live fix. Browser never calls OSRM (D9).
- **COMP-10** dispatch intel on `GET /jobs/{id}/route`: locked provider = OSRM; `etaMode=traffic` honest unavailable; weight/truck checks + bridge/hazmat unavailable stubs; multi-depot hints; profitability — see [dispatch-intel-v2.md](dispatch-intel-v2.md).

## Edge cases

- OSRM down / timeout → haversine or omit geometry; never block position ingest
- Optimize / apply when routing off → clear 503 (no crash)
- `NoRoute` / `NoMatch` (off-network coords) → fallback
- Throttle + singleflight per vehicle→stop to protect OSRM under load
- Match traces chunked when >100 points
- Optimize capped (≤12 stops)
- Detour disabled by default; enable per tenant only
- Return-to-depot: missing branch coords / no live position → 400; empty `OSTOUL_OSRM_URL` → haversine (still `freeFlow: true`)
- Trip finalize Match failure → complete still succeeds with GPS-only `distance_km`
- Stored match replay does not require OSRM

## Rollout plan

- Flag: empty `OSTOUL_OSRM_URL` = routing off (instant rollback)
- Detour: `PATCH /dispatch/settings` `{ "detourAlertEnabled": true }` per tenant
- Staging before pilot; compare ETA metrics vs haversine
- Monitoring: OSRM latency, fallback rate, error codes

## Open questions

See parent plan §14.
