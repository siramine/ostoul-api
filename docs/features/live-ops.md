# Feature: Live Ops

| Field | Value |
|-------|-------|
| **Status** | implemented |
| **Owner** | platform |
| **Created** | 2026-07-26 |
| **Updated** | 2026-08-01 |
| **Related ADRs** | ADR-0003 |

## Goal / problem statement

Operators need a shareable live map and vehicle list without prototype badges: realtime position updates, city overlays, and enriched vehicle fields (city / odo / fuel) backed by the API.

## Scope

### In scope

- `GET /api/v1/stream/positions` — SSE of latest positions (poll Postgres, keepalive pings); auth via Bearer or `access_token` query (EventSource)
- `GET /api/v1/stream/alerts` — SSE of alerts (poll-based)
- `GET /api/v1/ws/fleet` — WebSocket positions/alerts/devices/ota (poll-based multiplex)
- `GET /api/v1/map/cities` — unique city labels from sites, prototype XY mapped to Morocco lat/lng
- Vehicle list/detail enrichment from latest position attributes (`city`, `odo`, `fuel`)
- Seed position attributes + varied `recorded_at` for offline/time-filter testing
- Web: deep links, pagination, map filters (ostoul-web LiveOps work)

### Out of scope

- Push-based pub/sub — current SSE/WS poll Postgres (Redis removed in I7; true fan-out → I15)

## Dependencies

- Domains: auth, telemetry, vehicles, catalog (sites)
- External systems: Postgres

## API changes

- OpenAPI: `/stream/positions`, `/stream/alerts`, `/ws/fleet`, `/map/cities` → `x-ostoul-status: implemented`
- See `docs/api/implemented.md`

## Database changes

- Seed-only: richer `positions.attributes` JSON; no schema migration

## Event changes

- None

## UI changes

- ostoul-web LiveOps: SSE positions, deep-linkable map/list state, enrichment fields, pagination and map filters

## Edge cases

- Flusher unavailable → 500 on SSE
- Catalog nil → empty city list
- Missing position attributes → omit city/odo/fuel on vehicles

## Rollout plan

- Redeploy API; re-run `make seed` for demo attributes

## Open questions

- When to replace poll-SSE/WS with Redis/Kafka fan-out (I15)
