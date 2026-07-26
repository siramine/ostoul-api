# TripAlert (I3)

Trips and alerts are telemetry-backed: GPS playback, enriched alert rows, and live overview charts.

## API

- `GET /trips/{id}/route` — positions in `[startedAt, endedAt]` as `{lat,lng,t}`
- `GET /trips/{id}/events` — trip start/end + geofence + alert timeline
- `GET /trips/{id}/series` — speed and fuel arrays from the same window
- Trip worker accumulates `distance_km` via haversine between consecutive positions
- Alerts join vehicle plate / driver name / city; persist `acknowledged_at` / `resolved_at`
- Overview: `status-distribution`, `distance-trend`, `active-trips`, `recent-alerts`

## Web

- Trip detail loads route/events/series and plays back API breadcrumbs (map plane via `latLngToMap`)
- Alert mappers and timelines use enriched fields and real ack/resolve times
- Overview charts call the four live endpoints instead of client-side fillers

## Seed

`cmd/seed` inserts breadcrumb positions (`seed_bc_*`) along demo trip corridors and sets `distance_km` from haversine of the path. Active-trip vehicles also sync `seed_pos_*` to the corridor end so live map and playback agree.
