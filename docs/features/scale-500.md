# Feature: Scale 500 devices @ 5s (~100 pos/s)

| Field | Value |
|-------|-------|
| **Status** | implemented (validate with `make load-acceptance`) |
| **Owner** | platform |
| **Created** | 2026-08-02 |
| **Updated** | 2026-08-02 |
| **Related ADRs** | [0013](../adr/0013-kafka-positions-topic.md), [0014](../adr/0014-timescale-position-history.md), [0015](../adr/0015-redis-webhook-caches.md) |

## Goal

Sustain **≥500 devices** sending fixes every **5s** (~100 positions/s) without losing UI-critical signals (live map, alerts, trips/geofences).

## Architecture

```
Device → Traccar → POST ingest-http:8083/internal/traccar/webhook
       → Kafka ostoul.positions.raw (24 partitions)
       → N same-group raw consumers (default 12) → Bridge
       → positions (Timescale) + vehicle_current_state + outbox
       → cmd/ingest → ostoul.events → workers
       → LISTEN/NOTIFY (coalesced) → SSE map
```

## Load harness

```bash
make compose-down          # required after Timescale image switch (wipes volumes)
make compose-up
make seed-heavy            # 500 vehicles
make compose-sim-heavy     # or: make simulate-heavy
# wait until sim is steady, then:
make load-acceptance       # 15m gate (OSTOUL_LOAD_WINDOW_SEC to override)
# optional mid-run Kafka pause+recover:
# OSTOUL_LOAD_KAFKA_PAUSE=1 make load-acceptance
```

Metrics ports: ingest-http `:2113`, outbox ingest `:2114`, worker `:2115`.

### Acceptance gates (steady state)

| Metric / check | Pass |
|----------------|------|
| Raw process rate (`ostoul_raw_webhook_processed_total{status=ok}`) | ≥ **100/s** |
| Process / DLQ / enqueue errors | **0** over window |
| `ostoul_raw_webhook_consumer_lag` | steady-state **&lt; 500** |
| Enqueue avg (`ostoul_traccar_webhook_enqueue_duration`) | **&lt; 200ms** (p99 proxy) |
| Pipeline delay (`ostoul_position_pipeline_delay`) | avg **&lt; 5s** (p99 proxy; target p95 &lt; 2s) |
| `ostoul_ingest_outbox_pending` | **&lt; 1000** |
| `ostoul_worker_consumer_lag` | **&lt; 5000** |

Mark scale support **validated** only after `make load-acceptance` passes on a clean heavy seed run.

## Hot-path hardening

- Parallel raw consumers: `OSTOUL_RAW_WEBHOOK_CONSUMER_CONCURRENCY` (default 12)
- Raw DLQ: `ostoul.positions.raw.dlq` + Postgres `event_dlq` (commit only after durable DLQ)
- Mapping TTL cache (`OSTOUL_MAPPING_CACHE_TTL`)
- Webhook audit sampling (`OSTOUL_TRACCAR_WEBHOOK_AUDIT_RATE`, default 1%)
- Slim `ApplyPositionInTx` (UPSERT `RETURNING`, skip unchanged `vehicles.status`)
- Kafka write timeout (`OSTOUL_KAFKA_WRITE_TIMEOUT`, default 5s)
- SSE position wakes coalesced (~150ms) in realtime hub

## Stack changes

- Postgres image → `timescale/timescaledb:2.17.2-pg16`
- Migration `000030_positions_hypertable.sql` — hypertable, compress 7d, retain 90d
- Service `ingest-http` + topics `ostoul.positions.raw` / `ostoul.positions.raw.dlq`
- Traccar `FORWARD_URL` → ingest-http; retry limit sized for ~100/s × outage budget

## Ops notes

- After switching from plain Postgres, wipe the volume (`make compose-down`) before `compose-up`.
- Compose must pass `shared_preload_libraries=timescaledb` (included in `docker-compose.yml`).
- `/health` is liveness-only; `/ready` checks Postgres + Kafka dial.
- `make prune-telemetry` still cleans audit / outbox / processed_events (and positions as a safety net).
