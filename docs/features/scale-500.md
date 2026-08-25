# Feature: Scale 500 devices @ 5s (~100 pos/s)

| Field | Value |
|-------|-------|
| **Status** | implemented (validated: heavy sim ≥100 pos/s) |
| **Owner** | platform |
| **Created** | 2026-08-02 |
| **Updated** | 2026-08-08 |
| **Related ADRs** | [0013](../adr/0013-kafka-positions-topic.md), [0014](../adr/0014-timescale-position-history.md), [0015](../adr/0015-redis-webhook-caches.md) |

## Goal

Sustain **≥500 devices** sending fixes every **5s** (~100 positions/s) without losing UI-critical signals (live map, alerts, trips/geofences).

## Architecture

```
Device → Traccar → POST ingest-http:8083/internal/traccar/webhook
       → Kafka ostoul.positions.raw (24 partitions)
       → N same-group raw consumers (default 8) → micro-batch Bridge apply
       → positions (Timescale) + vehicle_current_state + outbox (one TX / batch)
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

### Validation snapshot (2026-08-08) — A10 local compose PASS

Clean run after `compose-up` → `seed-heavy` (500) → `compose-sim-heavy` → wait for steady (~115/s precheck) → `OSTOUL_LOAD_WINDOW_SEC=900 make load-acceptance`:

| Metric | Result | Gate |
|--------|--------|------|
| Window | **900s** | full gate (not smoke) |
| `processed_ok` / rate | **90,000** / **100.0/s** | ≥100/s |
| errors / dlq / enqueue_errors | **0 / 0 / 0** | 0 |
| enqueue_avg_ms | **42.2** | &lt;200 |
| raw consumer lag | **0** | &lt;500 |
| outbox_pending | **0** | &lt;1000 |
| worker_lag | **2** | &lt;5000 |
| pipeline_delay_avg_ms | **4,172.8** | &lt;5000 |
| Verdict | **PASS** | A10 closed on local compose |

Earlier disrupted attempt (mid-window `make seed` reset fleet to 50): rate **77.8/s**, errors/dlq **84** — **FAIL**; not counted toward A10. Re-run on staging VPS before marketing Tier B ≥100 devices in production.

### Staging A10 (VPS) — OPEN until real PASS

**Never** run `seed-heavy` / sim against a customer production database. Use a disposable staging box (or wipeable staging volumes).

Prod compose (`docker-compose.prod.yml`) **omits** `ostoul-simulate`. For the load gate, use the **local/dev** compose + `sim` profile on that staging host (same path as local A10):

```bash
# Print runbook only:
make staging-a10

# On the staging host (destructive to that stack's volumes):
OSTOUL_STAGING_A10_EXECUTE=1 make staging-a10
# Equivalent manual sequence:
#   make compose-down && make compose-up && make seed-heavy && make compose-sim-heavy
#   # wait for steady ~≥100/s, then:
#   make load-acceptance
```

Scripts: `scripts/staging-a10.ps1` / `.sh`. After a real PASS, append a **Validation snapshot (staging)** table here with the same metrics columns as the local PASS above, then mark A10 staging Done in go-live docs. Until then status remains **OPEN**.

### Validation snapshot (2026-08-02 / 08-03)

| Scenario | Rate | Lag | commit | tx_total | Notes |
|----------|------|-----|--------|----------|-------|
| 500@5s, `synchronous_commit=off` | ~100–114/s | 0 | ~6ms | ~51ms | Bulk UNNEST + pgx.Batch |
| 500@5s, `synchronous_commit=on` | **~100/s** | **0** | ~58ms | ~112ms | Prod-like fsync; gate still holds |
| 500@1s stress (`compose-sim-stress`) | see ops run | — | — | — | Target ingress ~500/s; use to find ceiling |

Errors/DLQ remained **0** on the 500@5s gates. Position NOTIFY diet: mig `000031`.

## Hot-path hardening

- Parallel raw consumers: `OSTOUL_RAW_WEBHOOK_CONSUMER_CONCURRENCY` (default **8**)
- Micro-batch apply: `OSTOUL_RAW_APPLY_BATCH_SIZE` (default **8**) + `OSTOUL_RAW_APPLY_BATCH_WAIT` (default **25ms**) — one Postgres TX per Kafka fetch batch to amortize commit wait
- Bulk SQL inside the batch TX: positions + outbox via `UNNEST` multi-row inserts; VCS dual-write pipelined with `pgx.Batch`
- Stage metrics: `ostoul_ingest_stage_duration{stage=insert_position|apply_state|insert_outbox|sql_total|commit|tx_total}`
- Raw DLQ: `ostoul.positions.raw.dlq` + Postgres `event_dlq` (commit only after durable DLQ)
- Mapping TTL cache (`OSTOUL_MAPPING_CACHE_TTL`)
- Webhook audit sampling (`OSTOUL_TRACCAR_WEBHOOK_AUDIT_RATE`, default 1%)
- Slim ingest VCS dual-write (`ApplyPositionsInTxIngest`): no pre-SELECT; no `vehicles.status` on every motion tick (coalesced via vehicle-state stale loop `SyncVehicleStatus`)
- Kafka write timeout (`OSTOUL_KAFKA_WRITE_TIMEOUT`, default 5s)
- SSE position wakes coalesced (~150ms) in realtime hub

## Stack changes

- Postgres image → `timescale/timescaledb:2.17.2-pg16`
- Migration `000030_positions_hypertable.sql` — hypertable, compress 7d (global retain removed in `000111`; prune-driven)
- Migration `000111_positions_1min_cagg.sql` — cold 1/min CAGG + legal-hold-honest retention
- Service `ingest-http` + topics `ostoul.positions.raw` / `ostoul.positions.raw.dlq`
- Traccar `FORWARD_URL` → ingest-http; retry limit sized for ~100/s × outage budget
- Compose Postgres: `synchronous_commit=on` (matches prod durability for load gates)
- Position NOTIFY diet (mig `000031`): wake only on lat/lng/motion/presence change
- Stress past 100/s: `make compose-sim-stress` (500 devices @ 1s)
- Compose Kafka: heap **1g**, `mem_limit` **2g** (lag recovery headroom)

## Ops notes

- After switching from plain Postgres, wipe the volume (`make compose-down`) before `compose-up`.
- Compose must pass `shared_preload_libraries=timescaledb` (included in `docker-compose.yml`).
- API `/health` is liveness-only; API `/ready` pings Postgres.
- ingest-http `/health` is liveness-only; `/ready` checks Postgres + Kafka dial.
- `make prune-telemetry` / compose `prune-telemetry` cleans audit / outbox / processed_events / device_diagnostic_events / geofence_events / notifications (and positions / CAGG per tenant retention + legal hold).
- Ad-hoc sampler: `tmp/perf-sampler.ps1` prints `sql_total` / `commit` alongside other stage avgs.

## Telemetry storage (TSO — defaults ON)

Write amplification and long-term disk are controlled by [telemetry-storage-optimization.md](telemetry-storage-optimization.md) (S0–S7). Flags default **on** after local gates (2026-08-25).

| Signal | Guidance |
|--------|----------|
| Live map | Unchanged — `vehicle_current_state` every accepted fix |
| History density | Parked: significant-change + ~10m heartbeat; cold-chain / active trip: full rate |
| Cold history (>7d) | `positions_1min` CAGG (~1/min); raw pruned after hot window when tiered |
| Legal hold | Prune skips tenant; no Timescale global drop (`000111`) |
| Storage proof | Parked-heavy 60% @ 500 devices: hot write **−62%** (~6.3 vs 16.8 GB/day) |
| Rollback | Set any `OSTOUL_*=0` and redeploy |

Load gate remains `make seed-heavy` + `make compose-sim-heavy` (or `compose-sim-parked-heavy`) + `make load-acceptance` with **0** process/DLQ errors. Storage sampler: `scripts/tso-storage-baseline.ps1`.
