# ScaleHard (I7)

Production hardening without new product surface: RBAC, Redis decision, DLQ ops, observability, position-storage ADR, ingest→worker tests.

## API

- Role checks on handlers: `Viewer` / `apikey:read` → GET only; `Dispatcher` / `Manager` / `apikey:write` → fleet mutations; `Admin` / `apikey:admin` → users, SSO, API keys, audit, flags, GDPR, DLQ
- Unauthorized mutations return **403** (`forbidden`)
- `GET /metrics` on `OSTOUL_METRICS_ADDR` (private scrape) + `X-Trace-Id` on requests
- `GET /ready` on API (Postgres ping) and ingest-http (Postgres + Kafka)
- Admin DLQ: `GET /api/v1/admin/dlq`, `POST .../replay`, `POST .../discard`
- Seed users: `viewer@atlas-transport.ma`, `admin@atlas-transport.ma` (password: `password`)

## Workers / jobs

- `cmd/dlq` CLI: `list | replay | discard` against Postgres `event_dlq`
- Replay re-queues into `event_outbox` and clears matching `processed_events`
- Worker records consumer name on DLQ put; optional `OSTOUL_METRICS_ADDR` for ingest/worker scrape

## Web

- Administration nav Admin-only
- Create / mutate affordances hidden for Viewer (`src/lib/rbac.ts`)

## Redis

**Removed** from compose + config. JWT is stateless; live SSE/WS wakes via Postgres LISTEN/NOTIFY (I15 / ADR-0012). Reintroduce Redis only with a dedicated ADR.

## Migration

`000011_scale_hard_i7.sql` — DLQ `status` / `consumer_name` / `resolved_at`; viewer + admin seed users

## ADR

[0008 — Position history storage](../adr/0008-position-history-storage.md): stay on Postgres for now
