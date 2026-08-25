# Telemetry Storage Optimization — Implementation Plan

**Status:** done (S0–S7 shipped; flags **default ON** after 2026-08-25 gates; S4 always on; rollback via `OSTOUL_*=0`)  
**Created:** 2026-08-25  
**Updated:** 2026-08-25  
**Feature doc:** [features/telemetry-storage-optimization.md](features/telemetry-storage-optimization.md)  
**Related:** [adr/0014-timescale-position-history.md](adr/0014-timescale-position-history.md), [adr/0002-event-driven-telemetry.md](adr/0002-event-driven-telemetry.md), [adr/0007-transactional-outbox.md](adr/0007-transactional-outbox.md) *(if present)*, [adr/0013-kafka-positions-topic.md](adr/0013-kafka-positions-topic.md), [features/scale-500.md](features/scale-500.md), [features/soft-delete-retention.md](features/soft-delete-retention.md), [features/vehicle-current-state.md](features/vehicle-current-state.md), [features/traccar-position-ingestion.md](features/traccar-position-ingestion.md), [deploy.md](deploy.md), [go-live-plan.md](go-live-plan.md) §7

### Recommended build order (single team)

```text
S0  Ops hardening — prune cron, secondary retention, Timescale chunk interval, docs
  → S1  Slim position.received outbox payload (no duplicated fat attributes)
  → S2  Attribute allowlist at Traccar normalize (+ VCS typed columns unchanged)
  → S3  Geofence UPSERT only on inside/outside transition
  → S4  Skip / defer processed_events claims on early no-op paths
  → S5  Significant-change history gate + parked heartbeat (VCS always hot)
  → S6  Tiered history — downsample / CAGG after hot window; align retention vs legal hold
  → S7  Optional: typed side-events / entitlement-aware fan-out (cold, school, …)
```

S1–S4 are low risk and stack. **S5** needs design review (cold-chain + idle alerts). **S6** needs product sign-off on coarser old playback. **S7** is optional after S5 savings are measured.

### Locked defaults for coding

| # | Topic | Default |
|---|--------|---------|
| D1 | Live map SoR | **`vehicle_current_state` always updated** on every accepted fix (no change to dual-write TX) |
| D2 | History SoR | **`positions` hypertable** remains system of record for playback / trip distance / alert history scans |
| D3 | Event bus | Keep transactional outbox + Kafka fan-out (ADR-0002 / outbox relay). Do **not** fold domain logic into ingest TX |
| D4 | Traccar boundary | Attribute allowlist lives in `internal/traccar` normalize only |
| D5 | Outbox payload (S1) | Core fields + **allowlisted** sensor keys only; full bag stays on `positions` until S2 optionally thins it |
| D6 | Significant-change (S5) | Insert history + emit `position.received` when moved ≥ **25 m**, or speed delta ≥ **3 km/h**, or ignition / motion / allowlisted sensor change, or **heartbeat every 10 min** while stationary |
| D7 | Cold-chain exception | Vehicles with enabled cold-chain channels: history+events at **full device rate** (or ≤30s floor) while channel active |
| D8 | Active trip exception | While `trips` has StatusActive for vehicle: keep full-rate history samples (distance honesty) |
| D9 | Hot window | Full-resolution retained **7 days** (matches current compress policy start) |
| D10 | Cold window | Days 7–retention: **1 sample/min** aggregate (or trip polyline + daily rollups); drop raw chunks |
| D11 | Default retention | Product ceiling **90d**; Timescale global drop **removed** in S6 — prune + legal hold skip are authoritative |
| D12 | Feature flags | Each S-wave behind `OSTOUL_*` env. **Default on** after 2026-08-25 load/storage gates; set `=0` to roll back |
| D13 | Scale gate | After each wave: re-run `make load-acceptance` (or scaled equivalent) with **0** process/DLQ errors; document storage delta |
| D14 | Traffic / ETA honesty | Unchanged — free-flow OSRM; not in scope |
| D15 | No second telemetry backend | Do not store product history only in Traccar or Kafka |

### Expected savings (1,500 vehicles @ 5s)

Baseline today: **~26M positions/day**, **~120 GB/day** all-in write, **~1.5–2 TB** steady disk (90d).

| After | Daily write | Steady disk (90d) | vs baseline |
|-------|------------:|------------------:|-------------|
| S0 | ~120 GB | **~0.8–1.2 TB** (if retain 45d) or same write / better hygiene | disk −30–50% if retain shortened |
| S0+S1+S2 | **~70–90 GB** | ~0.7–1.1 TB | write −25–40% |
| +S3+S4 | ~65–85 GB | similar | WAL/IOPS↓; processed write −30–50% |
| +S5 | **~40–60 GB** | **~0.4–0.7 TB** | write −50–65%; disk −60–75% |
| +S6 | ~40–60 GB | **~0.25–0.45 TB** | disk −70–85% |

Exact % depends on parked ratio; D6 assumes ~50–65% stationary time.

### Measured baseline (before) — 2026-08-25 local compose

Clean run used for before/after storage benchmarking. **Do not** treat extrapolated GB/day as a substitute for multi-day Timescale compress/retain steady-state; it measures **hot write amplification** under full-rate history (pre-S0–S7).

| Field | Value |
|-------|-------|
| Host | Local Windows + `deploy/docker/docker-compose.yml` |
| Prep | `make compose-up` → `make seed-heavy` (500 devices) → stop ingest/ingest-http/worker → `make reset-telemetry` → restart consumers → `make compose-sim-heavy` (5s, 64 workers) |
| Sampler | `scripts/tso-storage-baseline.ps1` (`OSTOUL_TSO_WINDOW_SEC=900`) |
| Artifacts | Raw CSV/logs discarded; numbers retained in this section |
| Window | **866.4 s** steady (samples after ~100/s precheck) |
| Ingest | **100.0 ok/s** avg (95.7–108.3); **0** process / DLQ errors |
| Positions inserted | **86,366** (~99.7/s) |

**Postgres relation growth over window** (end − start; `hypertable_size` for `positions`):

| Relation | Δ size | Extrapolated | Notes |
|----------|-------:|-------------:|-------|
| `event_outbox` | **89.7 MB** | **~8.7 GB/day** | Larger than positions — fat `position.received` payloads |
| `positions` | **55.6 MB** | **~5.4 GB/day** | Full-rate history + attributes JSONB |
| `processed_events` | **26.7 MB** | **~2.6 GB/day** | ~2.0 claims per accepted position |
| **Hot three combined** | **172.0 MB** | **~16.8 GB/day** | Primary optimization target |
| Whole DB (`pg_database_size`) | **182.1 MB** | **~17.7 GB/day** | Includes alerts/notifications/audit/etc. |

**Amplification per accepted position (window):**

| Metric | Value |
|--------|------:|
| Positions table bytes / position | ~675 B |
| Outbox table bytes / position | ~1,089 B |
| `processed_events` bytes / position | ~324 B |
| Hot three / position | **~2.1 KB** |
| Outbox rows / position | ~1.31 |
| `processed_events` rows / position | ~1.98 |

**Row / payload samples (last 5 min of run):**

| Sample | Avg |
|--------|----:|
| `positions.attributes` JSON text | ~201 B |
| `positions.attributes` storage (`pg_column_size`) | ~244 B |
| Whole position row (`pg_column_size`) | ~394 B |
| `position.received` outbox payload JSON | ~571 B |
| `position.received` payload storage | ~650 B |
| `processed_events` row | ~75 B |

**Resource usage (docker stats averages over samples):**

| Component | CPU (approx) | Memory (end / peak observed) |
|-----------|-------------:|------------------------------|
| Postgres | ~250% | ~380 → **~600 MiB** |
| Kafka | ~216% | **~1.1–1.3 GiB** |
| Workers (sum ×3) | ~248% | **~193–203 MiB** sum |
| ingest-http | bursty | ~66 → ~140 MiB |
| PG volume `docker_ostoul_pg` | — | **~800 MB** on disk after ~30 min wall (includes warm-up) |

**Scale note:** Linear ×3 → **~1,500 @ 5s ≈ ~50–53 GB/day** Postgres hot growth (tables only; excludes Kafka log retention and WAL). Plan’s ~120 GB/day “all-in write” remains an upper bound including bus/WAL; use this table for **after** deltas on the same harness.

**Re-run after a wave:**

```bash
# after stack is up + seed-heavy already present:
docker compose --env-file .env -f deploy/docker/docker-compose.yml stop ingest ingest-http worker
make reset-telemetry
docker compose --env-file .env -f deploy/docker/docker-compose.yml start ingest ingest-http worker
make compose-sim-heavy
# wait for steady ≥90/s, then:
powershell -ExecutionPolicy Bypass -File ./scripts/tso-storage-baseline.ps1
# compare GB/day and bytes/position to this section
```

### Measured after (flags ON) — 2026-08-25 local compose

Same harness as before; **all TSO flags enabled** (`POSITION_EVENT_SLIM`, `ATTR_ALLOWLIST`, `GEOFENCE_TRANSITION_UPSERT`, `HISTORY_SIGNIFICANT_CHANGE`, `HISTORY_TIERED`, `VERTICAL_FANOUT_FILTER`). Raw CSV/logs discarded; numbers retained below.

| Metric | Before | After | Δ |
|--------|-------:|------:|--:|
| Window | 866s | **846s** | — |
| Ingest ok rate | 100.0/s | **100.0/s** | 0 errors/DLQ both |
| Positions insert rate | ~99.7/s | **~92.2/s** | −7.5% (S5; limited) |
| Hot three GB/day | **16.8** | **15.4** | **−8.6%** |
| Whole DB GB/day | **17.7** | **15.8** | **−11%** |
| positions GB/day | 5.4 | 4.6 | −15% |
| outbox GB/day | 8.7 | 7.6 | −13% |
| processed_events GB/day | 2.6 | 3.2 | **+22%** |
| Hot bytes / position | ~2.1 KB | ~2.1 KB | ≈0 |
| `positions.attributes` JSON | ~201 B | **~172 B** | −14% (S2) |
| `position.received` payload JSON | ~571 B | ~635 B | +fields (`positionId`/…); sim attrs already allowlisted |
| Trips with distance > 0 | — | **460/460** | trip path OK |

**Interpretation:** Under **heavy sim all vehicles moving + active trips (D8 full-rate history)**, S5 cannot cut row count much — savings are mostly S1/S2 byte shrink and slight history thinning. Expected plan table (−50–65% write after S5) assumes **~50–65% parked time**; re-measure with a parked-heavy or mixed fleet for that gate. `processed_events` rose vs before (more consumers / claim paths active) — investigate before calling S4 a win on this harness.

**Compose note:** TSO env vars must be listed under `api` / `ingest-http` / `worker` / `prune-telemetry` `environment:` (host `.env` alone is not enough). Wired in `deploy/docker/docker-compose.yml` 2026-08-25.

### Measured after — parked-heavy (60% parked, flags ON) — 2026-08-25

Harness: wipe → `make compose-sim-parked-heavy` (`OSTOUL_SIM_PARKED_RATIO=0.6`, 317/500 parked) → 15m sampler. TSO flags on. Compares to **before** (all-moving, flags off).

| Metric | Before (moving) | After moving + flags | **Parked 60% + flags** | vs before |
|--------|----------------:|---------------------:|-----------------------:|----------:|
| Webhook ok/s | 100 | 100 | **100** | 0 err/DLQ |
| Positions insert/s | ~100 | ~92 | **~35.5** | **−64%** |
| History/webhook ratio | ~1.0 | ~0.92 | **0.35** | S5 working |
| Hot three GB/day | **16.8** | 15.4 | **6.3** | **−62%** |
| Whole DB GB/day | **17.7** | 15.8 | **6.6** | **−63%** |
| positions GB/day | 5.4 | 4.6 | **1.7** | −68% |
| outbox GB/day | 8.7 | 7.6 | **3.0** | −66% |
| processed_events GB/day | 2.6 | 3.2 | **1.6** | −38% |
| Active trips | — | 460 | **171** (all with km) | moving subset |

**Verdict:** With plan-like stationary mix, hot write lands in the **S5 expected band** (−50–65%). Moving-only after-run understated S5 because D8 kept full-rate history on active trips.

---

## 1. Goal

Cut Ostoul’s telemetry **write amplification and long-term disk** so a healthy **~1,500-device** deployment fits on **~0.5–1 TB** instead of **~1.5–2 TB**, without losing:

- Live map freshness
- Trips, geofences, alerts
- Cold-chain / waste / school / construction / rental position-driven workers
- Recent high-resolution history and honest trip distance

---

## 2. Current state (problem)

Per **accepted** GPS fix today:

| Write | Amplification |
|-------|----------------|
| `positions` | 1 row; **full** Traccar `attributes` JSONB |
| `vehicle_current_state` | 1 UPSERT (correct for live map) |
| `event_outbox` | 1 row; payload **duplicates** lat/lng/speed/**attributes** |
| Kafka raw + events | 2 message paths |
| `processed_events` | ~8–12 claims per position (consumer × key) |
| `vehicle_geofence_state` | UPSERT **every** fence **every** tick even if `inside` unchanged |

Already good:

- VCS dual-write in ingest TX; live list from VCS
- Timescale compress @ 7d, retain @ 90d
- NOTIFY diet (`000031`)
- Webhook audit sampling (~1%)
- `cmd/prune-telemetry` for outbox / processed / audit / positions safety net
- ETA worker in-process throttle

Gaps:

- No motion / significant-change gate on history
- No attribute allowlist
- Fat outbox payloads
- Geofence rewrite amplification
- Prune cron not mandatory in go-live checklist execution
- Timescale 90d drop vs `tenant_retention_settings` / legal hold inconsistency
- Secondary tables (`notifications`, `device_diagnostic_events`, `geofence_events`) largely unpruned
- Chunk interval untuned

Key code:

| Concern | Path |
|---------|------|
| Pipeline / outbox event | `internal/ingestion/pipeline.go` |
| Position + outbox TX | `internal/telemetry/postgres/store.go` |
| Normalize / attributes | `internal/traccar/normalize.go` |
| VCS dual-write | `internal/vehicles/postgres/state.go` |
| Geofences | `internal/geofences/worker/worker.go` |
| Idempotency | `internal/outbox/outbox.go` |
| Workers | `cmd/worker/main.go` |
| Prune | `cmd/prune-telemetry/main.go` |
| Hypertable | `migrations/000030_positions_hypertable.sql` |

---

## 3. Waves

### S0 — Ops hardening (no product behavior change) — **shipped 2026-08-25**

**Goal:** Stop unbounded secondary growth; make retention operable.

| Work | Detail | Status |
|------|--------|--------|
| S0.1 | Document + ship compose/cron example for `make prune-telemetry` daily (go-live §7) | Done — `prune-telemetry` compose service + `scripts/cron/prune-telemetry.example` |
| S0.2 | Extend prune: `device_diagnostic_events`, `geofence_events`, `notifications` (defaults 90d / 90d / 30d via `OSTOUL_RETAIN_*`) | Done |
| S0.3 | `SELECT set_chunk_time_interval('positions', INTERVAL '1 day');` migration | Done — `000109` |
| S0.4 | Deploy.md: recommended retain/compress knobs; disk alerts | Done |
| S0.5 | Optional: shorten default Timescale retain to **45d** only with product sign-off (else keep 90d) | Deferred — keep **90d** (Q1) |

**Exit:** Prune runnable on staging via compose one-shot; secondary tables bounded; chunk interval = 1d; metrics show prune lag = 0 after cron lives.

**Risk:** Low. Legal-hold tenants must continue to skip position prune (already in soft-delete-retention).

---

### S1 — Slim `position.received` outbox payload — **shipped 2026-08-25 (flag default ON)**

**Goal:** Stop triple-storing the full attribute bag on the hot event path.

| Work | Detail | Status |
|------|--------|--------|
| S1.1 | Payload: `deviceId`, `vehicleId`, `positionId`, `lat`, `lng`, `speedKmh`, `heading`, `altitudeM`, `ignition`, `recordedAt`, plus **allowlisted** sensors | Done — `internal/ingestion/pipeline.go` |
| S1.2 | Audit workers that read `payload["attributes"]` | Done — alerts/coldchain/construction already use attrs map + VCS fallbacks; allowlist covers product keys |
| S1.3 | Feature flag `OSTOUL_POSITION_EVENT_SLIM=1` (default **on**) | Done — `config.PositionEventSlim` |
| S1.4 | Tests: slim vs fat payload; allowlist unit tests | Done — unit; enable flag + load-acceptance before default-on |

**Exit:** Outbox row size ↓ ≥50% on sample fleet when flag on; load-acceptance PASS; no worker regressions. *(Measure in after-baseline chat.)*

**Savings:** ~**25–40 GB/day** write (outbox + Kafka events) at 1,500 @ 5s.

**Rollback:** Flag off; old fat payload restored.

---

### S2 — Attribute allowlist at normalize — **shipped 2026-08-25 (flag default ON)**

**Goal:** Persist only product-used keys on `positions` (and thus VCS JSON residue).

| Work | Detail | Status |
|------|--------|--------|
| S2.1 | Central allowlist in `internal/telemetry` | Done — `PositionEventAttrAllowlist` (shared with S1) |
| S2.2 | Apply in `internal/traccar/normalize.go`; drop unknown keys | Done — `DefaultNormalizer.AttrAllowlist` |
| S2.3 | Metric: `ostoul_traccar_attrs_dropped_total` | Done |
| S2.4 | Flag `OSTOUL_ATTR_ALLOWLIST=1` | Done — default **on** |

**Exit:** Row size ↓ on attribute-heavy devices when flag on; fuel/cold/diag keys retained; GDPR erase paths unchanged for known keys.

**Savings:** ~**3–8 GB/day** positions + more when stacked with S1.

**Note:** Do not strip keys still queried via `attributes ?|` in alerts/fuelanalytics until those paths use typed VCS columns or allowlist — current allowlist covers those `?|` arrays.

---

### S3 — Geofence UPSERT only on transition — **shipped 2026-08-25 (flag default ON)**

**Goal:** Cut write amplification without changing enter/exit events.

| Work | Detail | Status |
|------|--------|--------|
| S3.1 | Compare previous `inside` → UPSERT only when changed; always emit enter/exit on edge | Done — `geofenceTick` + `TransitionUpsertOnly` |
| S3.2 | Benchmark: G fences × N positions → UPSERT count ≈ transitions only | Manual / load harness when flag on |
| S3.3 | Tests: enter, exit, stay-inside, stay-outside | Done — unit table on `geofenceTick` |
| Flag | `OSTOUL_GEOFENCE_TRANSITION_UPSERT=1` (D12) | Done — default **on** |

**Exit:** Identical geofence events; UPSERT rate ≪ position rate when flag on.

**Savings:** Disk ≈ 0; **WAL/IOPS** large (G writes/position removed).

---

### S4 — Smarter `processed_events` claims — **shipped 2026-08-25 (always on)**

**Goal:** Fewer idempotency rows when workers no-op before real work.

| Work | Detail | Status |
|------|--------|--------|
| S4.1 | Early return **before** `ClaimIdempotency` when out of scope | Done — ETA (no jobs), geofence (stale/empty), construction/rental/school/cold (no entitlement / no channels / no breach), maintenance CX3 |
| S4.2 | Claim **before** side effects; after pure filters only | Done |
| S4.3 | Add claim to `construction-hours` | Done — claim after entitlement filter, before `AdvanceHours` |
| S4.4 | Time-partitioned `processed_events` / BRIN | Deferred — revisit if prune vacuum hurts |

**Exit:** processed_events insert rate ↓ on mixed fleet (measure with after-baseline); no duplicate trip/geofence/alert under Kafka replay.

**Savings:** ~**8–12 GB/day** write at full 5s rate; less after S5.

**Note:** S4 is hygiene/correctness (always on), not a storage shape flag like S1–S3.

---

### S5 — Significant-change history gate + parked heartbeat — **shipped 2026-08-25 (flag default ON)**

**Goal:** Largest row-count reduction while keeping live map + domain workers correct.

| Work | Detail | Status |
|------|--------|--------|
| S5.1 | Decide `historySample` vs `liveOnly` (D6) using VCS `last_history_*` | Done — `Pipeline.applyHistoryGate` |
| S5.2 | **Always** apply VCS dual-write for accepted fixes | Done — store applies VCS before conditional insert |
| S5.3 | Insert `positions` + outbox **only** when history sample / D7 / D8 | Done — `SkipHistory` |
| S5.4 | liveOnly = VCS only (no outbox); workers wake on heartbeat / significant change (Q2) | Done |
| S5.5 | `OSTOUL_HISTORY_SIGNIFICANT_CHANGE=1` + move/speed/heartbeat envs | Done |
| S5.6 | Unit tests: parked skip, trip exception, significant-change math | Done |
| S5.7 | Document history density may thin when parked | Done — feature doc |

**Exit:** Measure with after-baseline when flag on; load-acceptance after enable.

**Rollback:** Flag off → full-rate history.

---

### S6 — Tiered history + retention honesty

**Goal:** Cap long-term disk; make legal hold real.

| Work | Detail |
|------|--------|
| S6.1 | **Done** — CAGG `positions_1min` (`000111`); policy refresh 8d→1m; raw prune after hot window when `OSTOUL_HISTORY_TIERED=1` |
| S6.2 | **Done** — `Store.History` unions raw hot + CAGG cold; OpenAPI trip route/series note resolution |
| S6.3 | **Done** — remove Timescale global 90d drop; prune-driven raw + CAGG with legal-hold skip |
| S6.4 | **Done** — default retain **90d** recorded in deploy.md (Q1) |
| S6.5 | **Done** — trip `Route` prefers stored match when ended > hot window |

**Exit:** Steady positions disk ≤ ~0.45 TB at 1,500@5s with S5; legal-hold tenant retains positions beyond global policy; history UI labeled by resolution.

**Savings:** Additional **~40–60%** of remaining cold storage vs compress-only 90d raw.

**Flag:** `OSTOUL_HISTORY_TIERED` (default **on**). CAGG migration is always applied; tiered reads + raw hot-window prune activate with the flag on api + prune-telemetry.

---

### S7 — Optional entitlement-aware fan-out (post-measure)

**Goal:** Avoid waking cold/school/waste consumers for every vehicle.

| Work | Detail |
|------|--------|
| S7.1 | Deferred — no `coldchain.sample`; keep slim `position.received` (D3 / S7.2 preferred) |
| S7.2 | **Done** — `internal/platform/verticalfilter.Gate` TTL caches (plan, cold channels, school run, waste stops, rental active) before heavy SQL; wired on worker verticals |
| S7.3 | Enable after S5/S6 measure if vertical DB QPS / Kafka handler time still hot |

**Exit:** Kafka consumer CPU ↓; processed_events ↓ further; no missed vertical events in simday packs.

**Flag:** `OSTOUL_VERTICAL_FANOUT_FILTER` (default **on**) + optional `OSTOUL_VERTICAL_FANOUT_FILTER_TTL` (60s). Worker only.

---

## 4. Product / API / UI impact

| Area | Change |
|------|--------|
| Live map / SSE | **None** (VCS still every fix) |
| `GET …/positions` history | May be sparser when parked (S5); coarser when older than 7d (S6) — document |
| Alerts | Must still meet rule semantics; idle rules need heartbeat ≤ threshold/2 |
| Cold-chain | Full-rate exception (D7) |
| Trip distance | Full-rate while active (D8) |
| ostoul-web | Optional badge: “Parked — lower history density” on playback (S5/S6) |
| Native apps | No API shape break if history remains same DTOs |

No new sold entitlement required for S0–S6 (platform efficiency). Optional tenant overrides later under `data_governance`.

---

## 5. Database / migrations checklist

| Wave | Migration / ops |
|------|-----------------|
| S0 | `000109` `set_chunk_time_interval` 1d; prune secondary tables; env examples; compose `prune-telemetry` + cron script |
| S1–S2 | None required (payload/normalize); optional metrics only |
| S3–S4 | None |
| S5 | `000110` VCS `last_history_*` for gate state |
| S6 | `000111` `positions_1min` CAGG; remove global retain policy; prune-driven |
| S7 | None (consumer TTL cache; no new event types) |

---

## 6. Event changes

| Wave | Produced | Consumed |
|------|----------|----------|
| S1 | Same `position.received`, **slimmer payload** | All position workers |
| S5 | Optional `position.tick` (liveOnly) **or** only significant `position.received` | Workers subscribe to tick and/or received |
| S7 | Unchanged `position.received` | Vertical workers skip via `verticalfilter` before heavy SQL |

Envelope versioning: workers must tolerate missing fat `attributes` (S1). Add contract test in `test/integration`.

---

## 7. Rollout plan

1. **Staging** — enable S0 → measure disk 7d → S1 flag → S2 → S3 → S4 → S5 → S6  
2. **Canary tenant** — one pilot org for S5 before global  
3. **Metrics dashboard** — positions/s inserted vs webhook/s; outbox bytes; processed_events/s; geofence UPSERT/s; DB size  
4. **Load gate** — `seed-heavy` + `compose-sim-heavy` + `load-acceptance` after S1 and after S5  
5. **Rollback** — env flags off within one deploy; S6 downsample job stoppable without dropping hot data  

---

## 8. Monitoring / alerts

| Signal | Alert |
|--------|-------|
| `positions` insert rate ≪ webhook ok rate unexpectedly (S5 misconfig) | Warn if ratio &lt; configured floor while fleet moving |
| Outbox pending / consumer lag | Existing scale-500 gates |
| Prune lag (oldest processed_events age &gt; retain+1d) | Page ops |
| Hypertable size / disk % | Existing deploy alerts |
| Cold excursion false negatives in canary | Product QA checklist |

---

## 9. Testing matrix

| Case | Waves |
|------|-------|
| Unit: allowlist, significant-change math, geofence transition | S1–S5 |
| Integration: ingest → VCS → outbox → trips/geofence/alerts | S1, S5 |
| Simday packs (chaos, dispatch, waste, cold, school) | S5, S7 |
| Load-acceptance 500@5s | S1, S5 |
| Kafka pause/recover + idempotency | S4, S5 |
| History API hot vs cold window | S6 |
| Legal-hold tenant not dropped | S0, S6 |

---

## 10. Open questions

| # | Question | Default until decided |
|---|----------|----------------------|
| Q1 | Global retain 90d or 45d for new deploys? | Keep **90d**; offer 45d as ops knob |
| Q2 | S5 liveOnly: new `position.tick` vs always emit slim `position.received` without history row? | Prefer **slim `position.received` without history** to avoid dual subscriptions |
| Q3 | Idle alert max heartbeat (10 min vs 5 min)? | **5 min** if any tenant has idle rules &lt; 15 min |
| Q4 | CAGG vs app downsample job for S6? | Prefer **Timescale CAGG** if ops comfortable; else nightly SQL job |
| Q5 | Store full raw attributes in cold object storage for forensics? | **Out of scope** v1 |

---

## 11. Explicit non-goals

- Replacing Timescale with another store  
- Removing outbox / Kafka  
- Collapsing workers into ingest  
- Meter-accurate “always 5s forever” marketing for parked assets after S5  
- Changing Traccar as product SoR  

---

## 12. Exit criteria (program done)

- [x] S0–S7 shipped (S1–S3/S5–S7 flags; S4 claim hygiene always on; S6 CAGG always)
- [x] S5 **default on** for tenants; cold/trip exceptions verified (unit tests)
- [x] S6 **default on** (CAGG + tiered reads/raw hot prune); legal-hold skip tested
- [x] S7 **default on** (vertical fan-out filter) after S5/S6 measure
- [~] Measured 500@5s **moving/heavy** after: hot write **−9%** (understates S5; D8 full-rate on trips)
- [x] Measured 500@5s **parked-heavy 60%** after: hot write **−62%** / DB **−63%** (within S5 expected band)
- [x] Feature doc status → `implemented`; deploy.md + scale-500 updated with storage guidance
- [x] Legal hold vs Timescale behavior documented and tested (`000111` removes global drop; `tenantPositionRetain`)
- [x] Local compose passes TSO flags into api/ingest-http/worker (defaults **1**)
- [x] `OSTOUL_SIM_PARKED_RATIO` + `make compose-sim-parked-heavy` for S5 storage proofs

---

## 13. Suggested ticket breakdown

| ID | Title | Wave |
|----|-------|------|
| TSO-0a | Prune cron + secondary table retention | S0 |
| TSO-0b | Positions chunk interval 1d | S0 |
| TSO-1a | Slim outbox payload + worker audit | S1 |
| TSO-1b | Flag + integration tests | S1 |
| TSO-2 | Attribute allowlist | S2 |
| TSO-3 | Geofence transition-only UPSERT | S3 |
| TSO-4 | Claim hygiene / construction-hours claim | S4 |
| TSO-5a | Significant-change gate design + VCS helpers | S5 |
| TSO-5b | Exceptions cold/trip + simday QA | S5 |
| TSO-6a | Downsample / CAGG + history API | S6 |
| TSO-6b | Retention / legal-hold alignment | S6 |
| TSO-7 | Optional fan-out (only if needed) | S7 |
