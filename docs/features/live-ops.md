# Feature: Live Ops

| Field | Value |
|-------|-------|
| **Status** | implemented |
| **Owner** | platform |
| **Created** | 2026-07-26 |
| **Updated** | 2026-08-12 |
| **Related ADRs** | ADR-0003, ADR-0012 |

## Goal / problem statement

Operators need a shareable live map and vehicle list without prototype badges: realtime position updates, city overlays, and enriched vehicle fields (city / odo / fuel) backed by the API.

## Scope

### In scope

- `GET /api/v1/stream/positions` — SSE of latest positions (LISTEN/NOTIFY wake + keepalive; 45s reconcile); auth via Bearer / `X-Api-Key` (org `?access_token=` rejected in production; non-prod gated by `OSTOUL_ALLOW_QUERY_ACCESS_TOKEN`)
- `GET /api/v1/stream/alerts` — SSE of alerts (LISTEN/NOTIFY wake); same org stream auth
- `GET /api/v1/ws/fleet` — WebSocket positions/alerts (LISTEN/NOTIFY multiplex; flag-gated); `Sec-WebSocket-Protocol` `bearer.<jwt>` (org query JWT gated like streams)
- `GET /api/v1/map/cities` — unique city labels from sites, prototype XY mapped to Morocco lat/lng
- Vehicle list/detail enrichment from latest position attributes (`city`, `odo`, `fuel`)
- Seed position attributes + varied `recorded_at` for offline/time-filter testing
- Web: deep links, pagination, map filters (ostoul-web LiveOps work)

### Out of scope

- Redis pub/sub (LISTEN/NOTIFY covers wake; see [scale-realtime](scale-realtime.md) · ADR-0012)
- FCM/APNs mobile push

## Dependencies

- Domains: auth, telemetry, vehicles, catalog (sites), realtime
- External systems: Postgres

## API changes

- OpenAPI: `/stream/positions`, `/stream/alerts`, `/ws/fleet`, `/map/cities` → `x-ostoul-status: implemented`
- See `docs/api/implemented.md`

## Database changes

- Seed-only: richer `positions.attributes` JSON; notify triggers in `000029` (I15)

## Event changes

- None (NOTIFY is a wake signal, not a domain event)

## UI changes

- ostoul-web LiveOps: SSE positions, deep-linkable map/list state, enrichment fields, pagination and map filters

## Edge cases

- Flusher unavailable → 500 on SSE
- Catalog nil → empty city list
- Missing position attributes → omit city/odo/fuel on vehicles

## Rollout plan

- Redeploy API; re-run `make seed` for demo attributes

## Open questions

- When (if ever) to add Redis for cross-region fan-out beyond single Postgres
