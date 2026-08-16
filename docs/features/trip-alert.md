# TripAlert (I3)

Trips and alerts are telemetry-backed: GPS playback, enriched alert rows, and live overview charts.

## API

- `GET /trips/{id}/route` — positions in `[startedAt, endedAt]` as `{lat,lng,t}`; optional `?matched=1` adds OSRM snap-to-road `matchedGeometry` / `matchedDistanceM` (`source=osrm_match`): **prefers stored match** from trip finalize (R3b); else ephemeral Match when `OSTOUL_OSRM_URL` is set (R3a). Raw `points` always kept; Match failure / OSRM off → unchanged breadcrumbs (never 5xx the trip view)
- `GET /trips/{id}/events` — trip start/end + geofence + alert timeline (alerts include trigger `lat`/`lng` when known; legacy rows snap to nearest route point)
- Alerts persist trigger `lat`/`lng` from the position/geofence event at create time
- `GET /trips/{id}/series` — speed and fuel arrays from the same window
- Trip worker accumulates `distance_km` via haversine between consecutive positions while active; on **complete**, best-effort OSRM `/match` persists `matched_geometry` / `matched_distance_km` and rewrites `distance_km` when Match succeeds (`trip.ended` includes `distanceSource`: `osrm_match` \| `gps_haversine`; free-flow honesty — not traffic)
- Alerts join vehicle plate / driver name / city; persist `acknowledged_at` / `resolved_at`
- Overview: `status-distribution`, `distance-trend`, `active-trips`, `recent-alerts`

## Future fix — lag + stale skip zeroes live trip distance (core)

**Symptom (confirmed 2026-08-16 on 500@5s):** many trips stay `active` with `distance_km = 0` while `positions` show real movement (tens of km of haversine path). **Not** caused by OSRM being down — active distance is GPS-only; OSRM Match only rewrites km on complete.

**Cause:** `TripWorker` claims `position.received`, then `IsStaleVsCurrentState` returns early when `vehicle_current_state` already has a newer fix. Under `ostoul-trips` lag (common at ~100 pos/s with many domain consumers), almost every catch-up event is a no-op → no haversine accumulation, weak start/complete.

**Intended fix (not shipped):**

1. **Split stale behavior:** always accumulate haversine for an **active** trip (even if stale); keep the stale guard only for start/complete transitions so old stopped/moving readings cannot fight live VCS.
2. **Optional harden:** on complete (or a repair job), recompute `distance_km` as the sum of consecutive haversine over `positions` in `[started_at, ended_at]`.
3. **Capacity (separate):** reduce trips lag (consumer concurrency / fewer always-on claimants) — helps, but does not replace (1).

Code: `internal/trips/worker/worker.go`, `internal/telemetry/stale.go`. Related: [position-domain-workers.md](position-domain-workers.md), [scale-500.md](scale-500.md).

## Web

- Trip detail loads route/events/series (`?matched=1`) and plays back matched road geometry when present (stored or ephemeral), else API breadcrumbs
- Alert and geofence events with coordinates render as markers on the trip map
- Alert mappers and timelines use enriched fields and real ack/resolve times
- Overview charts call the four live endpoints instead of client-side fillers

## Seed

`cmd/seed` inserts breadcrumb positions (`seed_bc_*`) along demo trip corridors and sets `distance_km` from haversine of the path. Active-trip vehicles also sync `seed_pos_*` to the corridor end so live map and playback agree.
