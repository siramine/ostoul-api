# Feature: Scale Realtime (I15)

| Field | Value |
|-------|-------|
| **Status** | implemented |
| **Owner** | platform |
| **Created** | 2026-08-01 |
| **Updated** | 2026-08-01 |
| **Iteration** | I15 |
| **Related ADRs** | [ADR-0012](../adr/0012-listen-notify-realtime.md) |

## Goal / problem statement

Live SSE/WS streams polled Postgres every 2–3s. Operators need map/alert updates within ~1s of ingest without Redis. Webhook gaps should be fillable via Traccar REST when configured.

## Scope

### In scope (this release)

- Postgres `LISTEN`/`NOTIFY` wake fan-out for `/stream/positions`, `/stream/alerts`, `/ws/fleet` (ADR-0012)
- Triggers on `vehicle_current_state` and `alerts`
- 45s reconcile poll as safety net; legacy 2–3s poll when hub unset (memory store)
- Traccar `GET /api/positions` backfill poller (`OSTOUL_TRACCAR_BACKFILL_INTERVAL`)

### Out of scope (remain Deferred)

- TimescaleDB cutover (ADR-0008 still “Postgres for now”)
- FCM/APNs push providers
- OpenAPI-generated clients under `api/`
- Break-glass cross-tenant admin
- Multi-cluster Kafka / schema registry

## Dependencies

- Domains: realtime hub, telemetry, alerts, traccar
- External: Postgres NOTIFY; optional Traccar REST
- Feature docs: [live-ops](live-ops.md), [traccar-position-ingestion](traccar-position-ingestion.md)

## API changes

| Method | Path | Notes |
|--------|------|-------|
| GET | `/stream/positions` | NOTIFY wake + fingerprint emit; same SSE shape |
| GET | `/stream/alerts` | Same |
| GET | `/ws/fleet` | Same envelopes; NOTIFY wake |

No new public routes.

## Database changes

- `migrations/000029_scale_realtime_i15.sql` — notify triggers + functions

## Env

| Var | Purpose |
|-----|---------|
| `OSTOUL_TRACCAR_BACKFILL_INTERVAL` | Duration (e.g. `60s`); `0`/unset = disabled |

Requires `OSTOUL_TRACCAR_API_TOKEN`. Idempotent via `traccar:{deviceId}:{positionId}`.

## UI changes

- None (SSE/WS event shapes unchanged; lower latency)

## Exit

- SSE subscribers wake on `vehicle_current_state` write without relying on the 2s poll
- Backfill applies mapped Traccar positions when interval configured; skips unmapped devices

## Rollout

1. Migrate `000029`
2. Restart API (LISTEN starts automatically)
3. Optionally set `OSTOUL_TRACCAR_BACKFILL_INTERVAL=60s` in staging
