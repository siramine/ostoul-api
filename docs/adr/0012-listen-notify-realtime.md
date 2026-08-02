# ADR-0012: Postgres LISTEN/NOTIFY for live SSE/WS fan-out

| Field | Value |
|-------|-------|
| **Status** | accepted |
| **Date** | 2026-08-01 |
| **Deciders** | Ostoul platform |

## Context

Live map and alert streams (`/stream/positions`, `/stream/alerts`, `/ws/fleet`) poll Postgres every 2–3s. That adds load and latency (~seconds after ingest). Redis was removed in I7; Kafka remains the durable domain bus (ADR-0005 / ADR-0007) but is not ideal for per-browser fan-out from the API process.

I15 Exit example: SSE subscribers receive position events within ~1s of ingest without relying on the short poll loop.

## Decision

Use **Postgres `LISTEN` / `NOTIFY`** as the wake signal for live streams:

1. Triggers on `vehicle_current_state` and `alerts` call `pg_notify` with a small `tenant_id|entity_id` payload.
   Position wakes fire on INSERT, or on UPDATE only when `lat`/`lng`/`motion`/`presence` change (migration `000031`) so high-rate attribute-only upserts do not flood NOTIFY.
2. Each API process holds one dedicated connection that `LISTEN`s and fans out to in-process SSE/WS subscribers for that tenant.
3. On wake, handlers fetch the changed row (or a rare reconcile snapshot) and emit the existing SSE/WS event shapes — no client protocol change.
4. Keep a long-interval reconcile poll (tens of seconds) so a missed notify cannot leave a stream stale forever.

Do **not** replace the transactional outbox / Kafka path with NOTIFY (ADR-0007 still applies for durable workers).

## Consequences

### Positive

- Sub-second wake after ingest dual-write without Redis
- Works across multiple API replicas sharing one Postgres
- Minimal payload; no new message broker for browser fan-out

### Negative / trade-offs

- NOTIFY is best-effort (payload size limit, no durable queue) — reconcile poll remains
- One idle connection per API process for LISTEN
- High-churn fleets may notify often; handlers still debounce via fingerprints

## Alternatives considered

- **Kafka consumer in API → SSE** — heavier ops; couples browser latency to consumer lag; overkill for wake-only
- **Reintroduce Redis pub/sub** — rejected until a dedicated ADR; LISTEN covers the same wake role on Postgres we already run
- **Keep 2s poll only** — fails I15 Exit latency goal under load
