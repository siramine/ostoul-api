# Telemetry storage optimization plan

| Field | Value |
|-------|-------|
| **Status** | draft (audit only — **no code changes yet**) |
| **Date** | 2026-08-15 |
| **Updated** | 2026-08-15 — review corrections: per-partition Kafka caps, write-vs-retained model, actual idempotency fan-out, executable gates, and exhausted-disk recovery |
| **Trigger** | Disk exhaustion after ~1,500-vehicle simulation (Postgres largest, then Kafka, then Traccar) |
| **Scope** | Inspect actual codebase, migrations, Compose, retention jobs; propose prioritized fixes **without regressing Ostoul product features** |
| **Scale targets** | 1,500 now → 5,000 soon → 10,000+ later @ ≤1 GPS report / 5s |

**Legend**

- **Confirmed** — verified in migrations, Compose, or Go source in this repo.
- **Recommendation** — proposed change; not implemented.
- **External** — Traccar/Kafka defaults or vendor behavior not owned by Ostoul schema; inferred from Compose wiring + public Traccar docs.
- **Feature-safe** — allowed only if §0.1 constraints and §5.4 acceptance gates pass.

---

## 0. Verdict

Ostoul already has the right *shape* for scale (Traccar → Kafka raw → Timescale `positions` + `vehicle_current_state` + transactional outbox → `ostoul.events` → workers). Disk exhaustion at 1,500 vehicles is explained by **volume × duplication × weak ops retention**, not by a missing live-state table:

1. **Postgres** stores each new fix in `positions`, mirrors latest into `vehicle_current_state`, and duplicates a full `position.received` envelope (including `attributes`) in `event_outbox` for days unless pruned. Twelve workers subscribe, but only **three claim idempotency on every fix** (trips, geofences, alerts); ETA is throttled and the other claims are conditional/bucketed.
2. **Kafka (prod Compose)** retains **7 days** of both raw webhooks and domain events with **no `retention.bytes` cap** — Kafka is acting as a historical buffer, not a short stream.
3. **Traccar** persists its own position/event history on `ostoul_traccar` with **no cleanup configured** in Ostoul Compose/`traccar.xml`, while ADR-0001 already declares Ostoul the system of record.

Fastest storage wins (ops-only, low feature risk): stop the simulation, measure the real volumes, cut Kafka inventory (esp. `ostoul.positions.raw`), schedule `prune-telemetry`, compress Timescale earlier, and bound Traccar history aggressively.

**Important:** keep three quantities separate throughout implementation:

1. **Bytes written/day** — storage I/O and write amplification.
2. **Retained logical inventory** — how much live data policy allows.
3. **Filesystem bytes** — what the Docker volume actually occupies after deletes, vacuum, segment cleanup, and bloat.

P0/P1 mostly bound **retained inventory**. Short Kafka retention and hourly Traccar purge do **not** reduce bytes written/day; each message/fix is still written before deletion. Generation cuts require fewer device reports, a true Kafka/raw bypass, slimmer records, or skipped Ostoul persistence. All signal-thinning must obey §0.1.

**Exhausted-host warning:** PostgreSQL `DELETE` normally makes pages reusable inside the relation but does not immediately return their bytes to the OS. `VACUUM FULL` rewrites and exclusively locks the table and needs temporary free disk, so it is unsafe as a first response on a full volume. Follow P0-0 before running large deletes.

### 0.1 Feature-safety constraints (mandatory)

These are **hard requirements** for any implementation of this plan. A change that saves disk but violates them is **out of scope** until redesigned.

| # | Constraint | Protects |
|---|------------|----------|
| F1 | **Every accepted device ping upserts `vehicle_current_state`** (even if `positions` / outbox / events are skipped) | Live map, SSE/WS, presence, “where is it now?” |
| F2 | **Trips + geofences stay on a dense hot path** — every persisted moving fix (or every emit that trips/geofences subscribe to) at moving cadence; do not put them on warm/coalesced-only feeds | Trip start/end, playback breadcrumbs, geofence enter/exit |
| F3 | **Overspeed and safety-critical alerts** must stay hot. Harsh-braking and fuel-drop currently query prior `positions`, so dense moving persistence (or an explicit previous-value replacement) is required in addition to hot events | Overspeed, harsh braking, fuel-drop, immobilize-adjacent safety |
| F4 | **Cold-chain / waste dwell / school arrival** may be warm only if documented freshness SLOs are met. Waste dwell requires periodic `position.received` while inside an active stop; geofence enter alone is insufficient | Vertical correctness |
| F5 | **Do not shorten raw `positions` retention below product need without** durable trip summaries (+ optional archive) and UI that does not promise missing raw history | History, compliance, playback |
| F6 | **Slim/omit event `attributes` only after** workers that need attrs read VCS or `positions` (no silent empty battery/fuel/temp) | Alerts, fuel, cold-chain |
| F7 | **Feature flags default off** for P2/P3 signal-thinning; promote only after §5.4 gates | Safe rollout |
| F8 | **Prefer cutting duplicates** (Traccar history, Kafka inventory, outbox retain, `processed_events` no-op claims, raw topic size) **before** cutting device report rate or coalescing away events | Storage first, product second |

**Current-code caveat for F1:** `InsertBatchWithEvents` applies VCS/outbox only to IDs newly inserted into `positions`. A P2 path that intentionally skips a history insert therefore needs a separate monotonic VCS upsert; “always VCS” is a required new behavior, not merely a flag around today’s insert.

**Default freshness SLOs (feature-safe targets):**

| Signal | While moving | While parked / idle |
|--------|--------------|---------------------|
| Live map (VCS) | ≤ device interval (typ. 5s) | ≤ device interval (typ. 60–120s after P3-1) |
| Trip + geofence reaction | ≤ 5–10s of a qualifying fix | Edge on motion/ignition; dwell rules unchanged |
| Overspeed / safety alerts | ≤ 5–10s | N/A / ignition edges |
| Warm verticals (ETA, school, waste auto, construction, cold-chain eval) | ≤ **15s** (not 30s+) until proven | ≤ **60–120s** |
| Trip playback inside retain window | Full density for active/recent trips; no visible gaps from P2 skip on **moving** segments | Parked segments may be sparse |

**Known gap:** ETA is currently throttled by `OSTOUL_ETA_MIN_INTERVAL_SEC` with a 20s default. Lower it to 15s or explicitly approve/document a 20s ETA SLO before treating F4 as met.

**Explicitly allowed to degrade (non-product):** Traccar admin UI history; Kafka as multi-day forensic buffer; inspecting published outbox rows older than retain window.

---
## 1. End-to-end: one GPS position

### 1.1 Confirmed path

```
Device (OsmAnd / protocol)
  → Traccar (own DB under /opt/traccar/data) + FORWARD JSON
  → POST ingest-http:8083/internal/traccar/webhook
  → Kafka ostoul.positions.raw          (raw webhook body; key = Traccar deviceId)
  → ingest-http Bridge (group ostoul-webhook-raw)
  → map device_mappings → normalize → ingestion.Pipeline
  → ONE Postgres TX:
        INSERT positions
      + UPSERT vehicle_current_state     (dual-write)
      + optional device_diagnostic_events (presence recovery, sparse)
      + INSERT event_outbox              (position.received envelope)
  → cmd/ingest outbox relay
  → Kafka ostoul.events
  → cmd/worker consumers (trips, geofences, alerts, …)
  → processed_events rows per consumer that handles the event
```

Evidence: `docs/features/scale-500.md`, ADR-0013/0014, `internal/traccar/webhook.go`, `internal/ingestion/pipeline.go`, `internal/telemetry/postgres/store.go`, `cmd/ingest`, `cmd/worker/main.go`.

Alternate paths (confirmed):

- Sync Bridge in HTTP handler when `OSTOUL_EVENTBUS_DRIVER≠kafka`.
- Optional API backfill: Traccar `GET /api/positions` → same Bridge (`OSTOUL_TRACCAR_BACKFILL_INTERVAL`).
- Presence-only: Traccar EventData → `device.online` / `device.offline` via outbox (no `positions` row).

### 1.2 Every persist / duplicate of the same fix

| # | Store | What is written | Lifetime (current) | Confirmed? |
|---|-------|-----------------|--------------------|------------|
| 1 | **Traccar DB** (`ostoul_traccar` volume) | Vendor position + events | **Unbounded** — no Ostoul retention config | Confirmed volume + forward; retention External |
| 2 | **Kafka `ostoul.positions.raw`** | Raw webhook JSON body | Dev **24h** / Prod **168h** broker default | Confirmed Compose |
| 3 | **`traccar_webhook_audit`** | Sampled raw body (default 1%; errors always) | App prune default **1d** (if scheduled) | Confirmed |
| 4 | **`positions`** | Normalized history (SoR trail) | Timescale drop **90d** + app prune default **90d** | Confirmed `000030` + prune CLI |
| 5 | **`vehicle_current_state`** | Latest lat/lng/speed/attrs (+ typed sensors) | ~1 row/vehicle (overwrite) | Confirmed |
| 6 | **`event_outbox`** | Full Envelope JSON (`position.received` + attrs) | Published rows kept **3d** by prune (if scheduled); else forever | Confirmed |
| 7 | **Kafka `ostoul.events`** | Same envelope after relay | Dev 24h / Prod 168h | Confirmed |
| 8 | **`processed_events`** | `(consumer_name, idempotency_key)` × N consumers | App prune default **3d** (if scheduled) | Confirmed |
| 9 | **Derived sparse** | `trips`, `geofence_events`, `alerts.lat/lng`, vertical tables | Product retention (not GPS-tick volume) | Confirmed |
| 10 | **NOTIFY** | `ostoul_position` on VCS change | Ephemeral | Confirmed `000029`/`000031` |

**Not duplicated as a full trail:** trip playback re-reads `positions`; `trips.matched_geometry` is a road-matched polyline on trip end only.

**Confirmed amplification on hot path:** every new position produces **positions row + VCS upsert + outbox row + Kafka raw + Kafka events**. Twelve workers receive the event, but idempotency writes are **three unconditional claims/fix plus throttled/conditional claims and alert bursts** (see §2.6).

---

## 2. PostgreSQL / Timescale

### 2.1 Largest telemetry-related tables (by design)

| Table | Role | Growth driver |
|-------|------|---------------|
| `positions` | Hypertable history | Every GPS tick |
| `event_outbox` | Transactional outbox | Every new position (+ business events) |
| `processed_events` | Consumer idempotency | 3 unconditional claims/position + throttled/conditional claims and alert bursts |
| `traccar_webhook_audit` | Sampled raw webhooks | 1% of accepts + all errors |
| `vehicle_current_state` | Live map SoR for “latest” | O(vehicles) — not O(ticks) |
| `trips` | Trip summaries | O(trips), not O(ticks) |
| `analytics_distance_day` | Daily distance | From `trip.ended` only |
| `analytics_position_day` | Intended position sample rollup | **Table exists; unused writer** |
| `device_diagnostic_events` | Presence/diag timeline | Sparse |
| `audit_entries` | API mutation audit | Not GPS; **no prune job** |
| `event_dlq` | Durable DLQ | Failure path |

### 2.2 `positions` schema, indexes, Timescale

**Columns** (`migrations/000002_core_schema.sql`):  
`id`, `tenant_id`, `device_id`, `vehicle_id`, `lat`, `lng`, `speed_kmh`, `heading`, `altitude_m`, `ignition`, `recorded_at`, `received_at`, `attributes JSONB`.

**PK after Timescale** (`000030`): `(id, recorded_at)`.

**Indexes (confirmed):**

1. `positions_tenant_recorded_idx (tenant_id, recorded_at DESC)`
2. `positions_vehicle_recorded_idx (tenant_id, vehicle_id, recorded_at DESC)` — primary history / trip route path
3. `positions_tenant_device_recorded_idx (tenant_id, device_id, recorded_at DESC)` — added for old `ListLatest` DISTINCT ON device (`000017`)

**Confirmed:** the production API wires live `ListLatest` to **`vehicle_current_state`**, not `positions` (`cmd/api/main.go` → `internal/vehicles/postgres/state.go`). `internal/telemetry/postgres/store.go` also has a VCS-backed implementation. Index (3) is therefore **weakly justified** for the live path; it may still help rare device-scoped history queries — measure before drop.

**Timescale policies (`000030`) — confirmed applied in migration SQL:**

| Policy | Value |
|--------|-------|
| Hypertable | `recorded_at` |
| Compression | enabled; `compress_orderby = recorded_at DESC`; `compress_segmentby = tenant_id,vehicle_id` |
| `add_compression_policy` | **7 days** |
| `add_retention_policy` | **90 days** |

### 2.3 Outbox / processed_events / current state

**`event_outbox`:** `id`, `topic`, `payload JSONB`, `created_at`, `published_at`, later `tenant_id`, `claimed_at`.

Indexes:

- `event_outbox_unpublished_idx (created_at) WHERE published_at IS NULL` (`000002`)
- `event_outbox_claimable_idx (created_at) WHERE published_at IS NULL` (`000014`) — **Confirmed duplicate** of the unpublished partial index
- `event_outbox_tenant_created_idx (tenant_id, created_at)`

**Outbox payload for GPS** (`internal/ingestion/pipeline.go`): full Envelope including `attributes` map — duplicates JSON already on `positions.attributes`.

**`processed_events`:** PK `(consumer_name, idempotency_key)` + `processed_at`.

**`vehicle_current_state`:** already the realtime query surface (live map / SSE); dual-written in the same ingest TX. Vehicle-state Kafka handler **skips** `position.received` to avoid double apply (`cmd/worker/main.go`).

### 2.4 Retention & pruning — what actually runs

| Mechanism | Default | Scheduled? |
|-----------|---------|------------|
| Timescale compress | 7d | **Yes** (DB background job from `000030`) |
| Timescale drop positions | 90d by `recorded_at` chunk | **Yes** (DB policy) |
| `cmd/prune-telemetry` positions | per-tenant / env default 90d by **`received_at`** | **No Compose cron** — Makefile only; go-live §7.1 still unchecked |
| Prune `processed_events` | 3d | Same CLI — **not auto** |
| Prune `traccar_webhook_audit` | 1d | Same |
| Prune published `event_outbox` | 3d | Same |
| Legal hold / per-tenant days | `tenant_retention_settings` | Honored by prune CLI only |

**Confirmed ops gap:** `docs/go-live-plan.md` §7.1: `[ ] Schedule make prune-telemetry`. Without that job, published outbox + processed_events grow without bound even though Timescale drops old `positions`.

**Confirmed current compliance gap:** Timescale retention is global 90d on `recorded_at`; app prune uses `received_at` and allows 7–365 days plus legal hold. Legal-hold tenants are skipped by the CLI but **not** by Timescale’s drop policy. Retention drops whole time chunks and cannot exempt one tenant’s rows in the current shared hypertable.

Before shortening the global policy, choose one enforceable model:

1. Global ceiling only: cap tenant settings at the Timescale horizon and do not offer legal hold.
2. Remove the global drop policy and enforce row deletion with an operationally proven app job.
3. Copy/archive protected rows before chunk drop.
4. Physically separate legal-hold / longer-retention data into another hypertable or store.

Do not describe a “per-tenant Timescale exception” as available in the current schema.

### 2.5 JSONB duplication (confirmed)

| Location | Duplicates |
|----------|------------|
| `positions.attributes` | Vendor bag (fuel/temp/battery/…) |
| `vehicle_current_state.attributes` + typed columns | Same attrs + extracted sensors/diag |
| `event_outbox.payload` | Full event JSON including attrs again |
| `traccar_webhook_audit.body` | Raw webhook (sampled) |
| `trips.matched_geometry` | Derived polyline (trip end) |

### 2.6 Estimated bytes per GPS position (planning model)

Assumptions: Traccar attrs ~200 B JSON; position id like `traccar:{deviceId}:{id}`.

| Component | Approx size | Notes |
|-----------|-------------|-------|
| `positions` heap | ~200–350 B | Fixed floats + texts + attrs |
| 3 B-tree indexes | ~2–3× heap contribution | Uncompressed chunks |
| **Subtotal uncompressed positions** | **~500–900 B** | Measure with §6 SQL |
| After Timescale compression (7d+) | often **5–10×** smaller on numeric GPS; JSONB less so | Effective ~50–200 B/row lean attrs |
| `event_outbox` row | ~400–900 B | Full Envelope + attrs |
| Kafka `ostoul.positions.raw` | ~0.5–2 KB | Raw Traccar JSON |
| Kafka `ostoul.events` | ~0.4–1 KB | Envelope |
| `processed_events` | ~40–80 B per claim, excluding index/WAL | **3 unconditional claims/fix** (trips, geofences, alerts) + ETA throttle + conditional/bucketed claims + alert sub-claims |
| `vehicle_current_state` | ~0 amortized | Overwrite |

**Rough hot-path Postgres cost before compression / before outbox prune:**  
**~1.2–2.5 KB/position** (positions+indexes + outbox + baseline/conditional `processed_events`). Treat this as a planning range only; calibrate it with §6.5 grouped by `consumer_name`.

### 2.7 Scale projection (raw insert rate)

| Vehicles @ 5s | Positions/s | Rows/day | Uncompressed positions (~700 B) / day | 90d raw (no compress) |
|---------------|-------------|----------|----------------------------------------|------------------------|
| 500 (validated) | 100 | 8.6M | ~6 GB | ~540 GB |
| **1,500** | **300** | **26M** | **~18 GB** | **~1.6 TB** |
| 5,000 | 1,000 | 86M | ~60 GB | ~5.4 TB |
| 10,000 | 2,000 | 173M | ~120 GB | ~11 TB |

Compression + shorter retention + parked sampling change the disk curve dramatically; the table is the **worst-case if policies do not keep up**.

---

## 3. Kafka

### 3.1 Topics (confirmed `kafka-init`)

| Topic | Partitions | Replication | Role |
|-------|------------|-------------|------|
| `ostoul.events` | 24 | **1** | Domain events from outbox |
| `ostoul.events.dlq` | 6 | 1 | Worker failures |
| `ostoul.positions.raw` | 24 | 1 | Raw Traccar webhook bodies |
| `ostoul.positions.raw.dlq` | 6 | 1 | Poison raw webhooks |

### 3.2 Retention / cleanup (confirmed Compose)

| Env | `KAFKA_LOG_RETENTION_HOURS` | `KAFKA_LOG_SEGMENT_BYTES` | `retention.bytes` | Cleanup policy |
|-----|----------------------------|---------------------------|-------------------|----------------|
| Local `docker-compose.yml` | **24** | 100 MiB | **not set** | broker default `delete` |
| Prod `docker-compose.prod.yml` | **168 (7 days)** | 100 MiB | **not set** | broker default `delete` |

Topic-create scripts set partitions/replication only — **no per-topic retention overrides**.

**Doc drift (confirmed):** `docs/go-live-plan.md` §7.1 says Compose Kafka is 24h “set intentionally for prod”, but **prod Compose is 168h**.

### 3.3 Why Kafka disk grows

1. **Every fix is stored twice** in Kafka (raw body + domain envelope) for the full retention window.
2. Prod retention **7 days** × 300 pos/s ≈ **181M messages/topic** over the window (order-of-magnitude), each hundreds of bytes to a few KB.
3. **No `retention.bytes` / disk quota** — time retention alone cannot protect a small NVMe during backlog or sim bursts.
4. Single-node KRaft (`replication-factor 1`) still keeps a full local copy of every segment.
5. Consumer lag does not shrink disk until segments age out; under sustained insert, segment rotation still fills disk until retention deletes.

### 3.4 Recommended Kafka posture (Recommendation)

Treat Kafka as a **short-lived stream**, not history:

| Topic | Suggested retention | Total topic budget example | Configure per partition |
|-------|---------------------|----------------------------|-------------------------|
| `ostoul.positions.raw` (24 partitions) | **6–24h** (prefer 12h) | **20–50 GiB total** | roughly **0.8–2.1 GiB/partition** |
| `ostoul.events` (24 partitions) | **24–48h** | **20–50 GiB total** | roughly **0.8–2.1 GiB/partition** |
| DLQs (6 partitions each) | **7d** or until ops drained | choose from measured failure rate | total budget ÷ **6** |

**Kafka cap semantics:** topic `retention.bytes` and broker `log.retention.bytes` are enforced **per partition**, not per topic or broker. A configured value of 20–50 GiB on a 24-partition topic permits roughly **480 GiB–1.2 TiB** for that topic. Deletion is asynchronous and segment-granular; the active segment is retained. Therefore these are inventory targets, not strict filesystem caps. Budget:

`sum(partition cap × partition count) + active segments + DLQs + internal topics + safety headroom`

Prefer per-topic settings via `kafka-configs --alter`; use the broker value only as a default for new/unconfigured topics.

History SoR remains Postgres/Timescale (and optional cold archive later).

---

## 4. Traccar

### 4.1 What Ostoul configures (confirmed)

Compose (`deploy/docker/docker-compose.yml` / `.prod.yml`) configures Traccar through environment variables:

- `FORWARD_*` / `EVENT_FORWARD_*` → ingest-http webhook
- `DATABASE_REGISTER_UNKNOWN` (true local / false prod)
- Volume `ostoul_traccar:/opt/traccar/data`
- **No** database URL override → **default embedded H2** under the data volume (External/default Traccar behavior)
- **No** history cleanup keys, cron, or clear-history script in this repo

`deploy/docker/traccar.xml` is an optional reference for non-env deployments and is **not mounted by Compose**. Production pins `traccar:6.6`; local currently uses `latest`, so clear-history behavior must be validated on 6.6 and local should be pinned for parity.

### 4.2 What Traccar stores (External + Compose evidence)

Typical Traccar tables (vendor schema, not Ostoul migrations): `tc_positions`, `tc_events`, devices/users, plus **daily log files**. With forward enabled, Traccar still writes local history unless operators purge it.

Modern Traccar removed built-in `database.positionsHistoryDays` / `database.historyDays` auto-cleanup; operators must run external clear-history jobs (Traccar docs / forums).

### 4.3 Redundancy assessment

**Confirmed product intent (ADR-0001):** Traccar is ingestion-only; Ostoul owns multi-tenant history and UX.

**Conclusion:** Long-term Traccar position history is **redundant** with `positions` once the Bridge is healthy. Keeping 1–3 days of Traccar history is enough for forward-retry / debugging; multi-week Traccar DB is pure disk waste at 1,500+ devices.

---

## 5. Evaluation of proposed optimizations

| Proposal | Status vs codebase | Feature-safe verdict |
|----------|--------------------|----------------------|
| **Timescale compression after 1–3 days** | Today **7 days** (`000030`) | **Yes after lateness/backfill measurement** — move to **2–3d** only if old inserts are operationally acceptable. |
| **Raw telemetry retention 30–90 days** | Timescale **90d**, while tenant settings allow 7–365d/legal hold | **Blocked on retention-model fix** — **45d** only after §2.4; **30d** only with archive or explicit product/compliance sign-off. |
| **Aggressive outbox cleanup after publish** | Prune **3d**; not scheduled | **Yes** — schedule + **12–24h** published retain. Unpublished kept. |
| **Kafka as short-lived stream** | Prod **7d**, no byte cap | **Yes** — raw **12–24h**, events **24–48h**, **per-partition** byte budgets. Not product history. |
| **Traccar retention 1–3 days** | **None configured** | **Yes** — bounds retained inventory; purge alone does not reduce write generation and may not shrink H2 files. |
| **`vehicle_current_state` for realtime** | **Already implemented** | **Required (F1)** — never regress. |
| **Adaptive GPS persistence while parked/idling** | **Not implemented** | **Yes with F1–F2** — skip **history/outbox** only when parked; **never** skip VCS; **never** thin moving segments. |
| **Long-term trip summaries instead of raw GPS** | `trips` + geometry | **Yes with F5** — hybrid; UI must not imply raw beyond window. |
| **Optional Parquet/S3 cold archive** | S3 for uploads only | **Yes** — enables shorter hot raw without feature lie. |
| **Bypass transactional outbox for raw GPS** | Every position uses outbox | **Yes only after** reliable fan-out to **hot** consumers (trips/geofences/safety) proven under load. |
| **Device parked interval (5s moving / 60–120s idle)** | Configure API exists | **Yes with F2–F4** — default idle **60–120s** (not 300s). Moving stays **5s**. |
| **Bound Traccar inventory / continuous purge** | No cleanup | **Yes** — feature-safe if Bridge healthy; does not cut write generation and may not shrink DB files. |
| **Drop / minute-retain `positions.raw`** | ADR-0013 | Short retain is inventory-only; full drop requires target-rate load + post-failure recovery gates. |
| **Hot vs warm consumers + claim-on-change** | 12 subscribers; 3 unconditional claimers; several existing buckets | **Yes with F2–F4** — trips+geofences+safety hot; warm paths only where state-machine SLOs pass. |
| **Coalesce `position.received` emission** | Emit every persist | **Yes with F2–F4** — never coalesce away hot consumers or required waste-dwell ticks; use separate dense hot and coalesced warm feeds. |
| **Narrow positions + two-tier / off-box history** | Wide rows; 90d dense | **Yes with F5–F6** — precision/API tests; downsample only outside recent window. |

### 5.1 Outbox bypass — design note (Recommendation)

Today outbox gives: atomic “position persisted iff event durable in Postgres”, then relay to Kafka.

Options:

1. **Keep outbox but slim payload** (drop `attributes` from envelope; workers load attrs from `positions`/VCS when needed) — lower risk; **required path for F6**.
2. **Publish `position.received` from ingest-http after successful TX** with `RequireOne`, rely on position idempotency keys + `processed_events` — removes outbox row amp; loses “replay from outbox” for GPS (raw Kafka + positions remain). **Hot consumers must not miss events** under lag/retry.
3. **Split topics:** high-volume `ostoul.positions` (slim, dense for hot workers) vs `ostoul.events` (business, outbox-backed) vs optional warm coalesced feed.

Prefer (1), then (3) with **dense hot topic**, then (2) only with load + feature gates.

### 5.2 Generated per day — before / after (1,500 @ 5s ≈ 26M fixes/day)

Planning estimates of **new bytes written each day** (not cumulative disk). Live map (`vehicle_current_state`) is already O(vehicles) and omitted.

**Feature-safe P3 target** uses idle **60–120s**, hot dense trips/geofences/safety, warm ≤15s — not the most aggressive “starve all workers” variant.

#### A. New bytes written per day (I/O model)

Retention/purge does not reduce this table. Values remain estimates until §6 is run on the target host.

| Store | Today | P0 only | P0+P1 slim payload | + P2 parked history skip | + feature-safe P3 |
|-------|-------|---------|--------------------|--------------------------|-------------------|
| `positions` (+ indexes) | ~18 GB | ~18 GB | ~18 GB | ~9 GB | ~6–10 GB |
| `event_outbox` | ~16 GB | ~16 GB | ~10–12 GB | ~5–6 GB | ~2–6 GB |
| `processed_events` | **~5–10 GB** | ~5–10 GB | ~5–10 GB | ~3–6 GB | ~2–5 GB |
| Kafka `positions.raw` | ~26 GB | **~26 GB** | ~26 GB | ~26 GB | **~8–16 GB with fewer device pings; 0 only if bypassed/dropped** |
| Kafka `ostoul.events` / positions hot | ~18 GB | ~18 GB | ~11–14 GB | ~6–9 GB | ~4–8 GB |
| Traccar DB | ~20 GB | **~20 GB** | ~20 GB | ~20 GB | **~6–12 GB with fewer device pings; purge alone does not cut writes** |
| **Planning total** | **~103–108 GB** | **~103–108 GB** | **~90–100 GB** | **~69–76 GB** | **~28–57 GB with raw retained; ~20–41 GB only with a true raw bypass** |

P2 adaptive skip occurs after Traccar/raw Kafka, so those layers still write every ping. P3-1 lowers both by reducing idle device reports. P3-2 purge and P3-3 short retention bound inventory but do not reduce writes; only non-persistence/bypass does.

#### B. Retained inventory / filesystem model

| Store | Main bound | Important caveat |
|-------|------------|------------------|
| Published outbox / `processed_events` | write rate × retain window | `DELETE` leaves reusable pages and dead index entries until vacuum; relation files may not shrink |
| Kafka topics | min(time retention, per-partition byte retention) | segment-granular/asynchronous; active segment + safety headroom remain |
| Traccar DB | write rate × 1–3d purge horizon | H2/SQL deletes may not shrink the DB file immediately and add delete/compaction I/O |
| `positions` | hot chunks + compressed chunks inside retention | Timescale chunk drop returns old chunk files; legal-hold conflict must be solved first |

**P0 bounds future inventory only after its jobs/config are verified. It is not by itself an emergency filesystem-reclaim procedure.**

### 5.3 What still burns after P0+P1 — inventory and generation levers (Recommendation)

| Still written every 5s | ~GB/day @ 1.5k | Why it's still there |
|------------------------|----------------|----------------------|
| Traccar H2 history | ~20 written; retained inventory depends on purge | Forward does **not** disable local store |
| Kafka `positions.raw` | ~26 | Full webhook body buffer |
| `positions` + 3 indexes | ~18 | Full trail every tick |
| Kafka `ostoul.events` | ~12–18 | Every tick fanned out |
| `processed_events` | ~5–10 estimate | 3 unconditional claims/fix; trips still claims then may no-op; other consumers are throttled/conditional |
| `event_outbox` (if GPS still uses it) | ~10–16 | Second Postgres copy of the event |

**Levers (beyond P0–P2), ordered by feature safety (F8):**

1. **Bound Traccar inventory** — no Ostoul feature impact if Bridge healthy; purge is not a generation cut.
2. **Shrink/drop `ostoul.positions.raw`** — short retain bounds inventory; only full bypass/drop cuts generation. Prove load gate.
3. **Claim-on-change / fewer warm idempotency rows** — keep hot consumers dense.
4. **Slim attrs (F6)** — workers read VCS/`positions`.
5. **Device idle interval 60–120s** — moving stays 5s (F2–F4).
6. **Split hot vs warm** — warm ≤15s moving; trips/geofences/safety hot (F2–F3).
7. **Coalesce warm emits only** — never starve hot topic (F2–F3).
8. **Narrow rows / two-tier / off-box** — with F5 playback/archive story.

### 5.4 Feature impact matrix + acceptance gates

| Feature | Depends on | Hurt if unconstrained | Feature-safe rule |
|---------|------------|----------------------|-------------------|
| Live map / SSE | VCS | Skipping VCS upsert | **F1** always |
| Trips start/end / playback | Dense fixes + `positions` | Idle 300s; coalesce all emits; skip moving persist | Hot path + dense moving `positions` |
| Geofences | Dense boundary crossings | Sparse ticks near fence | Hot path; no warm-only geofences |
| Overspeed / harsh / safety | Timely speed + prior `positions` for harsh braking | Warm 30s-only; skipping prior moving row | Hot ≤5–10s + dense moving history or explicit previous-speed replacement (**F3**) |
| Battery / fuel / cold-chain | Attrs on event or VCS; prior `positions` for fuel drop | Slim attrs or history without fallback | **F3/F6**; assert each attr-dependent worker |
| Dispatch ETA / detour | Position freshness | Warm too slow | Target warm ≤15s moving; current ETA default is 20s and must be changed/approved |
| School arrival / deviation | Position freshness | Same | Warm ≤15s; simday cover |
| Waste dwell / auto-service | Geofence entry + later position tick after dwell threshold | Treating stop as “parked skip” too hard | While inside an active waste stop, keep periodic position events at or below dwell granularity |
| History / compliance | Raw retain window | 30d drop without notice | **F5** + UI honesty |
| Admin DLQ / replay | Kafka/outbox windows | Ultra-short retain | Ops-only; document |
| Traccar UI history | Traccar DB | Purge | Allowed |

**Gate readiness today:**

| Gate | Current state | Required work |
|------|---------------|---------------|
| Throughput | `make load-acceptance` exists but hard-codes **100/s** (~500 vehicles) | Parameterize target rate; use **≥300/s** for 1,500 vehicles at 5s |
| Feature scenarios | Simday drives scenarios and supports visual observation | Add assertions against trips, geofence events, alerts, cold-chain/fuel, waste, and school outputs |
| Hot/warm telemetry metrics | **Not implemented** | Add persisted/skipped/hot/warm counters before P2/P3 promotion |
| Live-state freshness | VCS timestamp is queryable | Test skipped-history path; distinguish VCS polling freshness from NOTIFY/SSE freshness |

Until the required work exists, a manual observation is **not** a passing automated gate.

**Acceptance gates (must pass before enabling a flag in prod/sim-at-scale):**

1. `make load-acceptance` (or staging equivalent) PASSes at the explicit target rate (**300/s for the 1,500×5s profile**, then 1,000/s for 5,000).
2. **Automated simday acceptance** proves: trip start/end, geofence enter/exit, overspeed, harsh braking, one cold-chain or fuel attr alert, waste dwell, and school arrival as applicable.
3. Live map: VCS `last_position_at` tracks accepted device pings within SLO (§0.1), including fixes whose history insert is intentionally skipped. SSE/WS stationary-update expectations are tested separately because current NOTIFY ignores timestamp-only changes.
4. Implement and assert metrics equivalent to `positions_received`, `positions_persisted`, `positions_skipped`, `position_events_emitted_hot`, and `position_events_emitted_warm`; hot emit rate ≈ moving persist rate.
5. No increase in DLQ/`handle_errors` attributable to missing attrs (F6).
6. For retention cuts: playback of a trip **inside** the new window still renders; outside window returns clear “archived / unavailable” (not empty 200 with lies).
7. For outbox bypass: inject a process failure after the position commit but before Kafka publish and prove hot consumers catch up from a durable source.

---

## 6. Diagnostic SQL and commands

Run on the exhausted host before/after changes. Use the same Compose file and `--env-file` as the deployed stack. Do not guess volume names: `docker run -v missing_name:/data` silently creates a new empty volume.

### 6.1 Docker volume / filesystem

```bash
# Compose project disk consumers
docker system df -v
docker compose -f deploy/docker/docker-compose.yml ps
docker compose --env-file /opt/ostoul/.env -f deploy/docker/docker-compose.prod.yml ps

# Measure through the actual running service mounts (no guessed volume names)
docker compose -f deploy/docker/docker-compose.yml exec postgres du -sh /var/lib/postgresql/data
docker compose -f deploy/docker/docker-compose.yml exec kafka du -sh /var/lib/kafka/data
docker compose -f deploy/docker/docker-compose.yml exec traccar du -sh /opt/traccar/data

# Production variants
docker compose --env-file /opt/ostoul/.env -f deploy/docker/docker-compose.prod.yml exec postgres du -sh /var/lib/postgresql/data
docker compose --env-file /opt/ostoul/.env -f deploy/docker/docker-compose.prod.yml exec kafka du -sh /var/lib/kafka/data
docker compose --env-file /opt/ostoul/.env -f deploy/docker/docker-compose.prod.yml exec traccar du -sh /opt/traccar/data

# Confirm actual named mounts when needed
docker inspect "$(docker compose --env-file /opt/ostoul/.env -f deploy/docker/docker-compose.prod.yml ps -q postgres)" \
  --format '{{range .Mounts}}{{println .Name .Destination}}{{end}}'
```

### 6.2 Largest PostgreSQL tables / indexes

```sql
-- Relation sizes (table + indexes + toast)
SELECT
  n.nspname AS schema,
  c.relname AS relation,
  pg_size_pretty(pg_total_relation_size(c.oid)) AS total,
  pg_size_pretty(pg_relation_size(c.oid)) AS heap,
  pg_size_pretty(pg_indexes_size(c.oid)) AS indexes,
  pg_size_pretty(pg_total_relation_size(c.oid) - pg_relation_size(c.oid) - pg_indexes_size(c.oid)) AS toast_other
FROM pg_class c
JOIN pg_namespace n ON n.oid = c.relnamespace
WHERE n.nspname = 'public'
  AND c.relkind IN ('r', 'm', 'p')
ORDER BY pg_total_relation_size(c.oid) DESC
LIMIT 40;

-- Top indexes alone
SELECT
  schemaname, relname AS table, indexrelname AS index,
  pg_size_pretty(pg_relation_size(indexrelid)) AS index_size
FROM pg_stat_user_indexes
ORDER BY pg_relation_size(indexrelid) DESC
LIMIT 40;
```

### 6.3 Average position row size

```sql
-- Hypertable parent stats can under-report because most bytes live in chunks.
-- Start with total hypertable/chunk sizes.
SELECT * FROM hypertable_detailed_size('positions');
SELECT * FROM chunks_detailed_size('positions')
ORDER BY total_bytes DESC
LIMIT 30;

-- Parent approximation only (after ANALYZE); do not use alone for capacity.
SELECT
  relname,
  n_live_tup,
  pg_size_pretty(pg_relation_size(relid)) AS heap,
  CASE WHEN n_live_tup > 0
    THEN round(pg_relation_size(relid)::numeric / n_live_tup)
    ELSE NULL END AS approx_heap_bytes_per_row
FROM pg_stat_user_tables
WHERE relname = 'positions';

-- Bounded recent sample
WITH sample AS (
  SELECT attributes, p
  FROM positions p
  WHERE recorded_at > now() - interval '1 hour'
  LIMIT 100000
)
SELECT
  count(*) AS n,
  round(avg(pg_column_size(attributes))) AS avg_attrs_bytes,
  round(avg(pg_column_size(p))) AS avg_row_bytes
FROM sample;
```

### 6.4 Timescale chunks / compression

```sql
SELECT hypertable_name, compression_enabled
FROM timescaledb_information.hypertables
WHERE hypertable_name = 'positions';

SELECT * FROM timescaledb_information.jobs
WHERE proc_name IN ('policy_compression', 'policy_retention');

SELECT
  c.chunk_schema,
  c.chunk_name,
  c.range_start,
  c.range_end,
  c.is_compressed,
  s.compression_status,
  s.before_compression_total_bytes,
  s.after_compression_total_bytes
FROM timescaledb_information.chunks c
LEFT JOIN chunk_compression_stats('positions') s
  ON s.chunk_schema = c.chunk_schema
 AND s.chunk_name = c.chunk_name
WHERE c.hypertable_name = 'positions'
ORDER BY c.range_start DESC
LIMIT 30;

-- Live relation sizes; compression stats above are captured at compression time.
SELECT * FROM chunks_detailed_size('positions')
ORDER BY total_bytes DESC
LIMIT 30;

SELECT * FROM hypertable_detailed_size('positions');
```

### 6.5 Outbox / processed_events growth

```sql
SELECT
  count(*) FILTER (WHERE published_at IS NULL) AS unpublished,
  count(*) FILTER (WHERE published_at IS NOT NULL) AS published,
  count(*) AS total,
  pg_size_pretty(pg_total_relation_size('event_outbox')) AS total_size,
  min(created_at) AS oldest,
  max(created_at) AS newest
FROM event_outbox;

SELECT
  count(*) AS processed_rows,
  count(DISTINCT consumer_name) AS consumers,
  pg_size_pretty(pg_total_relation_size('processed_events')) AS total_size,
  min(processed_at), max(processed_at)
FROM processed_events;

SELECT consumer_name, count(*)
FROM processed_events
GROUP BY 1
ORDER BY 2 DESC;

-- Dead tuples / vacuum health after prune
SELECT relname, n_live_tup, n_dead_tup, last_autovacuum, last_vacuum
FROM pg_stat_user_tables
WHERE relname IN ('event_outbox', 'processed_events', 'traccar_webhook_audit')
ORDER BY relname;
```

### 6.6 Kafka topic disk usage

```bash
# From inside the Kafka container. Port 29092 works in local and prod;
# prod does not expose 9092.
docker compose -f deploy/docker/docker-compose.yml exec kafka \
  /opt/kafka/bin/kafka-topics.sh --bootstrap-server kafka:29092 --describe

docker compose -f deploy/docker/docker-compose.yml exec kafka \
  /opt/kafka/bin/kafka-log-dirs.sh --bootstrap-server kafka:29092 \
  --describe --topic-list ostoul.positions.raw,ostoul.events,ostoul.positions.raw.dlq,ostoul.events.dlq

# Config actually applied
docker compose -f deploy/docker/docker-compose.yml exec kafka \
  /opt/kafka/bin/kafka-configs.sh --bootstrap-server kafka:29092 \
  --entity-type topics --entity-name ostoul.positions.raw --describe
docker compose -f deploy/docker/docker-compose.yml exec kafka \
  /opt/kafka/bin/kafka-configs.sh --bootstrap-server kafka:29092 \
  --entity-type brokers --entity-name 1 --describe

# For prod, replace the compose prefix above with:
# docker compose --env-file /opt/ostoul/.env -f deploy/docker/docker-compose.prod.yml exec kafka ...
```

### 6.7 Traccar table / file sizes

```bash
# Data volume size through the mounted service
docker compose -f deploy/docker/docker-compose.yml exec traccar \
  sh -c 'du -sh /opt/traccar/data; ls -lah /opt/traccar/data'

# If still on default H2: stop Traccar before shell access (embedded DB).
# If migrated to MySQL/Postgres for Traccar:
#   SELECT pg_size_pretty(pg_total_relation_size('tc_positions'));
#   SELECT count(*) FROM tc_positions;
#   SELECT min(fixtime), max(fixtime) FROM tc_positions;
```

Compose configures Traccar through environment variables; `deploy/docker/traccar.xml` is an optional reference and is **not mounted**. Production pins Traccar 6.6 while local currently uses `latest`; validate any clear-history procedure against 6.6 and pin local for parity before automation.

Official clear-history patterns are external/vendor guidance. Adapt to **1–3 days**, never delete a device’s current `positionId`, and measure whether the chosen H2/MySQL/Postgres maintenance actually returns filesystem space.

---

## 7. Prioritized implementation plan

Priority order balances **storage impact × risk × effort**, then **§0.1 feature safety**. Do **P0** before another 1,500-vehicle sim. **P2/P3 signal-thinning ships only behind flags after §5.4 gates.**

---

### P0-0 — Emergency disk recovery + trustworthy baseline

| | |
|--|--|
| **Issue** | The trigger is an already-exhausted host; normal pruning may require WAL/free pages and does not necessarily shrink PostgreSQL relation files |
| **Evidence** | §5.2 inventory model; current prune uses batched `DELETE`; no emergency reclaim runbook exists |
| **Expected impact** | Restores safe operating headroom and prevents measurements against newly created/incorrect Docker volumes |
| **Proposed change** | Stop sim/producers, capture §6 measurements, free or add disk outside Postgres first where possible (expired Kafka segments, disposable sim data, volume expansion), then prune in controlled batches. Treat `VACUUM FULL`/reindex as planned maintenance only with lock and temporary-space budget |
| **Risks** | Large deletes generate WAL; Kafka deletion is asynchronous; guessed volume names can create empty volumes; `VACUUM FULL` can worsen a full-disk incident |
| **Steps** | 1) Stop sim 2) Confirm actual mounts 3) Record filesystem + table/topic sizes 4) Create headroom/expand volume 5) Apply Kafka retention and verify segment deletion 6) Run bounded prune 7) vacuum/analyze and inspect dead tuples 8) decide separately whether physical rewrite is needed |
| **Files** | New incident runbook in `docs/deploy.md`; optional `scripts/telemetry-storage-diagnose.*` |

---

### P0-1 — Schedule `prune-telemetry` and shorten published outbox retention

| | |
|--|--|
| **Issue** | Published `event_outbox` + `processed_events` + webhook audit grow without bound; go-live checklist still open |
| **Evidence** | `cmd/prune-telemetry/main.go`; Makefile target only; no Compose cron; `docs/go-live-plan.md` §7.1 unchecked |
| **Expected impact** | High on Postgres after multi-day sims (outbox ≈ positions write amp). At 1,500×5s, outbox alone can be tens of GB if retained for days |
| **Proposed change** | Add an **hourly** scheduled one-shot (Compose profile / systemd timer / cron); use explicit durations such as `OSTOUL_RETAIN_EVENT_OUTBOX=12h`, `OSTOUL_RETAIN_PROCESSED_EVENTS=72h`, audit `24h` |
| **Risks** | `processed_events` must outlive `ostoul.events` retention + maximum lag/recovery/replay window or old messages can execute side effects again. Published prune loses inspection history. Current delete predicates lack dedicated age indexes and may repeatedly scan large tables; adding B-tree indexes also adds hot-path write amp, so compare B-tree/BRIN/partitioning with `EXPLAIN` |
| **Steps** | 1) Complete P0-0 + §6.5 2) Apply P0-2 so Kafka replay window is known 3) `EXPLAIN` prune predicates and add measured index/partition fix 4) Run bounded prune 5) Add hourly timer + alert on failure/age 6) vacuum/analyze 7) document + close go-live checkbox |
| **Files** | `deploy/docker/docker-compose*.yml` (optional prune service), `.env.example`, `.env.production.example`, `docs/deploy.md`, `docs/go-live-plan.md` |

---

### P0-2 — Cut Kafka retention + add `retention.bytes`

| | |
|--|--|
| **Issue** | Prod Kafka retains **7 days** of raw+events with no byte cap → second-largest disk consumer |
| **Evidence** | `docker-compose.prod.yml` `KAFKA_LOG_RETENTION_HOURS=168`; kafka-init creates topics without retention overrides; go-live doc incorrectly implies 24h for prod |
| **Expected impact** | **Very high** on Kafka volume (often 5–7× reduction if moving 168h→24h) |
| **Proposed change** | Per-topic: raw **12h**, events **24–48h**, DLQ **7d**; configure `retention.bytes` as **per-partition** budget (§3.4), not a topic-total or broker-disk cap |
| **Risks** | Shorter window for lag recovery / forensic replay; active segments and asynchronous deletion exceed the nominal cap; size for max expected outage (Traccar `FORWARD_RETRY_LIMIT=3000` already bounds forward queue) |
| **Steps** | 1) §6.6 measure 2) Choose total topic budgets + reserve disk headroom 3) divide each budget by partition count 4) `kafka-configs --alter --add-config retention.ms=...,retention.bytes=...` on live topics 5) verify applied config and log-dir bytes on **29092** 6) update Compose/broker defaults for new clusters 7) fix docs |
| **Files** | `deploy/docker/docker-compose.yml`, `docker-compose.prod.yml`, kafka-init scripts, `docs/deploy.md`, `docs/go-live-plan.md` |

---

### P0-3 — Traccar history retention 1–3 days

| | |
|--|--|
| **Issue** | Traccar stores full position history with no Ostoul cleanup → third disk consumer; redundant with Ostoul SoR |
| **Evidence** | Compose volume `ostoul_traccar`; no clear-history in repo; ADR-0001 ingestion-only; `traccar.xml` is not mounted |
| **Expected impact** | **High on retained inventory**, not bytes written/day |
| **Proposed change** | Validate against pinned Traccar 6.6. Prefer dedicated MySQL/Postgres for online batched `DELETE` (1–3d). If staying on H2: scheduled stop + tested H2 purge/compaction (ops-heavy). Keep device config rows and current `positionId` |
| **Risks** | Deleting current rows; H2 downtime/file bloat; purge adds I/O and may not return filesystem space; forward must stay healthy so Ostoul remains SoR |
| **Steps** | 1) Pin local Traccar to prod version 2) measure volume 3) choose DB backend 4) test purge + physical reclaim on a copy 5) add clear-history script + timer 6) document |
| **Files** | `deploy/docker/docker-compose*.yml`, new `scripts/traccar-clear-history.*`, `docs/deploy.md` |

---

### P1-1 — Faster Timescale compression (7d → 2–3d)

| | |
|--|--|
| **Issue** | Seven days of uncompressed chunks dominate Postgres at 300+ pos/s |
| **Evidence** | `migrations/000030_positions_hypertable.sql` `INTERVAL '7 days'` |
| **Expected impact** | **High** on Postgres warm storage (often multi‑× on numeric columns) |
| **Proposed change** | New migration: `remove_compression_policy` + `add_compression_policy(..., INTERVAL '2 days')` (or 3d); optionally compress older uncompressed chunks once |
| **Risks** | Compressed chunks slower for wide ad-hoc scans; Traccar/API backfill or late fixes older than 2d can target compressed chunks; trip playback usually recent |
| **Steps** | 1) §6.4 baseline + measure recorded/received lateness 2) choose horizon beyond normal backfill window 3) migration 4) `compress_chunk(...)` older chunks in bounded batches 5) re-measure |
| **Files** | new `migrations/000XXX_positions_compress_sooner.sql`, `docs/adr/0014-*.md` (amend note), `docs/deploy.md` |

---

### P1-2 — Align raw GPS retention (90d → 45d for pilot; 30d only with F5)

| | |
|--|--|
| **Issue** | 90d raw at 1,500–10k vehicles overwhelms single-VM NVMe even with compression |
| **Evidence** | Timescale retention 90d; prune default 90d; scale math §2.7 |
| **Expected impact** | **High** long-term Postgres ceiling |
| **Proposed change** | Set Timescale retention to **45d** only after choosing one enforceable retention model from §2.4; align `OSTOUL_RETAIN_POSITIONS=45`. **30d only** with archive or explicit product/compliance sign-off (**F5**) |
| **Risks / feature guard** | Current global policy already violates >90d/legal-hold settings. The shared hypertable has no per-tenant chunk exception. Must not break in-window trip playback; UI must not promise raw beyond window |
| **Steps** | Resolve legal-hold model → product/compliance confirm → migration removing/replacing the old policy + aligned env → retention docs → §5.4 gate 6 |
| **Files** | new migration, `.env*.example`, `docs/features/soft-delete-retention.md`, `docs/deploy.md` |

---

### P1-3 — Drop duplicate outbox index; validate device index

| | |
|--|--|
| **Issue** | Duplicate partial indexes waste space/WAL; device index may be unused |
| **Evidence** | `event_outbox_unpublished_idx` ≡ `event_outbox_claimable_idx`; `ListLatest` uses VCS |
| **Expected impact** | **Medium** on outbox; smaller on positions |
| **Proposed change** | Drop `event_outbox_claimable_idx` (keep one); `pg_stat_user_indexes` then consider drop `positions_tenant_device_recorded_idx` |
| **Risks** | Rare query regressions on device history |
| **Steps** | Check `idx_scan` → migration DROP INDEX |
| **Files** | new migration, optional store query audit |

---

### P1-4 — Slim `position.received` outbox / Kafka payload

| | |
|--|--|
| **Issue** | Envelope duplicates `attributes` already on `positions` / VCS |
| **Evidence** | `internal/ingestion/pipeline.go` Payload includes `"attributes": pos.Attributes` |
| **Expected impact** | **Medium–high** on outbox + `ostoul.events` size |
| **Proposed change** | Omit attrs from envelope **only after** workers that need attrs read VCS/`positions` (**F6**); keep lat/lng/speed/heading/ignition on envelope for hot path |
| **Risks / feature guard** | Cold-chain and construction-hours currently read payload attrs directly; alerts has only partial fallback. Battery/fuel/cold-chain/construction must not silently stop firing |
| **Steps** | Inventory each attr consumer → add VCS/`positions` fallback + tests → change envelope → automated cold-chain/fuel/construction acceptance → §5.4 gate 5 |
| **Files** | `internal/ingestion/pipeline.go`, `internal/coldchain/worker/worker.go`, `internal/construction/worker/worker.go`, affected alerts/workers, `docs/events.md` |

---

### P2-1 — Adaptive persistence when parked/idling (**feature-safe**)

| | |
|--|--|
| **Issue** | Parked fleets still write full GPS history + outbox every 5s |
| **Evidence** | No sampling gate in Pipeline; VCS motion already tracks parked/moving |
| **Expected impact** | **Very high** at night/depot-heavy fleets (often 40–70% fewer history rows) |
| **Proposed change** | Add a monotonic VCS-only path (**F1**) independent of `positions` insert success. Persist `positions` (+ hot events) for **all moving** fixes so harsh/fuel lookbacks remain valid. While parked: skip dense history only if displacement &lt; N m and not inside an active dwell/stop; still persist/emit at the feature’s dwell granularity, every **M** minutes (default 2–5), and on ignition/motion edges |
| **Risks / feature guard** | Today VCS/outbox run only for newly inserted positions. Must not thin moving segments or break 15s prior-position rules. Waste/school dwell must remain correct. Flag default **off** |
| **Steps** | Specify thresholds + current coupling test → implement VCS-only monotonic upsert → add received/persisted/skipped metrics → automated harsh/fuel/trip/geofence/waste acceptance → enable |
| **Files** | `internal/telemetry/postgres/store.go`, VCS store, `internal/ingestion/pipeline.go`, `internal/traccar/bridge.go`, config, feature doc |

---

### P2-2 — Bypass outbox for GPS (keep for business events)

| | |
|--|--|
| **Issue** | Outbox doubles Postgres writes and keeps large JSON for every tick |
| **Evidence** | `InsertBatchWithEvents` always inserts outbox for new positions |
| **Expected impact** | **High** on Postgres write amp + outbox table size |
| **Proposed change** | After positions+VCS commit, publish slim `position.received` to a **dense hot** Kafka topic for trips/geofences/safety; retain outbox for trip/alert/job business events. Do not ship if hot consumers miss under lag |
| **Risks / feature guard** | Postgres commit followed by process/network failure before Kafka publish loses hot events unless raw Kafka/positions provide a durable catch-up path. ADR-0007; **F2–F3** |
| **Steps** | Define durable recovery source → ADR update → dual-path publisher → inject post-commit/pre-publish failure → prove trips/geofences/safety catch up → §5.4 gates → remove GPS from outbox writer |
| **Files** | `internal/telemetry/postgres/store.go`, `internal/ingestion/pipeline.go`, `cmd/ingest-http`, new ADR, `docs/events.md` |

---

### P2-3 — Trip-centric long-term + optional Parquet/S3 archive

| | |
|--|--|
| **Issue** | Multi-month raw GPS is expensive; trips already summarize distance/geometry |
| **Evidence** | `trips` + `matched_geometry`; S3 config exists for uploads only; no telemetry archive job |
| **Expected impact** | Enables shorter hot raw (**F5**) without losing long-term analytics |
| **Proposed change** | Before Timescale drop: export chunk → Parquet on S3/MinIO; keep `trips` / `analytics_distance_day` indefinitely; API/UI return explicit archived state outside hot window |
| **Risks / feature guard** | Empty playback without messaging is a product bug — require §5.4 gate 6 |
| **Steps** | Prototype exporter → lifecycle policy → UI copy for “archived” |
| **Files** | new `cmd/archive-positions`, S3 usage, migrations if archive registry table, web copy |

---

### P3 — Inventory and generation cuts (**feature-safe only**)

P0/P1 barely change daily write volume. P3-2 and short-retain P3-3 bound inventory only; P3-1, full raw bypass, slimming, and selective persistence reduce generation. **Order by F8:** bound duplicate inventory first, then remove writes only after recovery/feature gates. Do **not** ship “aggressive” coalesce that starves trips/geofences/safety.

---

### P3-1 — Device report interval when parked/idle

| | |
|--|--|
| **Issue** | Devices (and sim) still emit every 5s while parked → full stack write amp |
| **Evidence** | `POST /devices/{id}/configure` already pushes Traccar `custom`; sim uses fixed `OSTOUL_SIM_INTERVAL` |
| **Expected impact** | **High** — often **40–70%** fewer fixes end-to-end with **60–120s** idle |
| **Proposed change** | Moving **5s**; parked/idle **60–120s** default (not 300s). Optional distance filter. Simday/simulate honor motion-based intervals |
| **Risks / feature guard** | Device/protocol capability varies; not every tracker honors dynamic custom rates. **F2–F4**: trip start and geofence edges must still meet SLO |
| **Steps** | 1) Inventory supported devices/protocols 2) defaults 60–120s 3) verify command acknowledgement/effective rate 4) update sim 5) automated §5.4 gates |
| **Files** | device configure handlers, `cmd/simulate` / `internal/simday`, `docs/features/device-integ.md` |

---

### P3-2 — Bound Traccar inventory (beyond 1–3d retain)

| | |
|--|--|
| **Issue** | Even with 1–3d retain, Traccar still **writes ~20 GB/day** of redundant history |
| **Evidence** | ADR-0001 ingestion-only; Compose has no “forward without store”; default H2 grows until purged |
| **Expected impact** | **High on retained inventory; no generation reduction from purge itself** |
| **Proposed change** | Continuous/hourly purge of `tc_positions`/`tc_events` (keep current `positionId`); sim may wipe volume between runs. A true generation cut would require a supported forward-without-persist design, which is not present |
| **Risks / feature guard** | Delete/compaction I/O, DB file may not shrink, Traccar UI history empty (allowed). Must not break device registry/forward |
| **Steps** | Complete P0-3 → hourly keep 24h → measure logical rows and filesystem bytes separately → document |
| **Files** | `scripts/traccar-clear-history.*`, Compose, `docs/deploy.md` |

---

### P3-3 — Drop or minute-retain `ostoul.positions.raw`

| | |
|--|--|
| **Issue** | Raw topic duplicates every webhook (~**26 GB/day**) purely as a buffer |
| **Evidence** | ADR-0013; `PublishWebhook` full body; Bridge consumers |
| **Expected impact** | **Short retention:** large retained-inventory cut only. **Full bypass/drop:** large Kafka write-generation cut |
| **Proposed change** | Prefer **shrink to 1–2h + per-partition cap** first. Full drop / sync webhook only after load and failure-recovery gates at target pos/s. Not a product-UX change |
| **Risks / feature guard** | Ingest resilience during Postgres blips — size Traccar retry + raw retain for max outage SLO |
| **Steps** | Alter retention → measure → optional sync flag → `load-acceptance` |
| **Files** | webhook/raw publisher, Compose kafka-init, ADR-0013 amend |

---

### P3-4 — Split hot vs warm consumers + claim-on-change

| | |
|--|--|
| **Issue** | 12 workers receive every `position.received`; **3 claim every fix**, ETA claims after a 20s throttle, and others use conditional/bucketed/no claims. Kafka fan-out remains 12 even when DB claims are avoided |
| **Evidence** | `cmd/worker/main.go`; trips/geofences/alerts unconditional; ETA throttle; conditional buckets in detour/rental/site/school; construction-hours no claim |
| **Expected impact** | Moderate measured `processed_events` cut plus larger CPU/query reduction if warm consumers stop receiving every tick |
| **Proposed change** | First inventory current behavior. **Hot:** trips, geofences, overspeed/safety and dense-history-dependent rules. **Warm:** ETA, detour, rental, waste, cold-chain, construction, school only where their SLO/state machine allows. Existing bucket throttles remain; topic/subscription split prevents needless delivery |
| **Risks / feature guard** | Target warm ≤15s moving; current ETA 20s must change/approval. Waste dwell still needs periodic events. Do not move geofences/trips/safety to warm-only |
| **Steps** | Consumer/claim/interval matrix → add missing metrics/assertions → wire split → automated vertical packs → enable |
| **Files** | `cmd/worker/main.go`, workers, `docs/events.md`, `position-domain-workers.md` |

---

### P3-5 — Coalesce bus emission (warm only; hot stays dense)

| | |
|--|--|
| **Issue** | Every persisted tick emits `position.received` → outbox + Kafka + all consumers |
| **Evidence** | `internal/ingestion/pipeline.go` always builds envelope per position |
| **Expected impact** | Cuts warm fan-out; **must not** reduce hot density |
| **Proposed change** | Always upsert VCS through the new independent path; persist `positions` per P2. Emit **dense** events (or dedicated hot topic) for trips/geofences/safety. Coalesce warm emits on motion edge / every ≤15s moving / displacement threshold, while preserving periodic waste-dwell ticks. **Forbidden:** one coalesced stream as the only feed for trips/geofences |
| **Risks / feature guard** | **F2–F4**; metrics must show hot emit ≈ moving persist and dwell assertions must pass |
| **Steps** | Spec → flag off → dual emit paths → §5.4 gates |
| **Files** | `internal/ingestion/pipeline.go`, bridge, config, feature doc |

---

### P3-6 — Narrow `positions` row + indexes

| | |
|--|--|
| **Issue** | Wide TEXT ids, float8×5, fat JSONB attrs, up to 3 indexes → ~18 GB/day |
| **Evidence** | `000002` / `000017` schema; attrs duplicated on VCS |
| **Expected impact** | **`positions` ~18 → ~6–10 GB/day** |
| **Proposed change** | Prefer `real` where acceptable after precision tests; attrs via VCS/snapshot policy (**F6**); drop unused indexes after `idx_scan` |
| **Risks / feature guard** | Map/playback precision; series APIs |
| **Steps** | Measure sizes → migration → API/playback tests |
| **Files** | new migrations, `internal/telemetry/postgres/store.go` |

---

### P3-7 — Two-tier / downsampled history

| | |
|--|--|
| **Issue** | Full 5s density for weeks is unnecessary for most playback/analytics |
| **Evidence** | Trip playback window-scans `positions`; analytics use `trip.ended` |
| **Expected impact** | Collapses retained dense history after day 1–3 |
| **Proposed change** | Full density for **≥72h** (or active trip windows); downsample only **older** data; recent trip playback unchanged (**F5**) |
| **Risks / feature guard** | UI must label lower-detail older history |
| **Steps** | Job/aggregate → API age-aware read → UI copy |
| **Files** | new migration/job, telemetry read APIs, web history |

---

### P3-8 — Move GPS history off primary Postgres

| | |
|--|--|
| **Issue** | Even optimized, 10k@5s GPS will dominate a single VM’s Postgres volume |
| **Evidence** | Scale math §2.7; compose co-locates PG+Kafka+Traccar |
| **Expected impact** | Postgres GPS growth → small; telemetry on dedicated store |
| **Proposed change** | Repository interface; dual-write pilot; cutover reads only when playback/series/workers match parity tests |
| **Risks / feature guard** | Dual-store consistency; do not cutover until §5.4 + playback parity |
| **Steps** | Interface → dual-write → parity → cutover |
| **Files** | `internal/telemetry/*`, compose, deploy, new ADR |

---

### P4 — 5k / 10k structural follow-ons

| Item | Why |
|------|-----|
| Separate Kafka cluster or managed Kafka with RF≥2 | Disk + durability beyond single VM |
| Managed Timescale / dedicated Postgres volume | Avoid co-tenancy with Kafka+Traccar on one disk |
| Time-partition `processed_events` / measured age index strategy | Makes pruning predictable; per-consumer TTL must still exceed each replay window |
| Sensor hypertable only if attrs force it | O13 already buckets from `positions.attributes` |
| Drop unused `analytics_position_day` or wire it | Avoid schema confusion |

---

## 8. Suggested rollout for the next sim

1. **P0-0:** stop the sim, confirm actual mounts, measure §6, and create safe disk headroom. Do not start with `VACUUM FULL`.
2. **P0-2:** set Kafka time retention + per-partition budgets on existing topics; verify on port 29092 and wait for segment cleanup.
3. **P0-1:** align `processed_events` with the now-known replay window, prove prune plans/indexes, run bounded cleanup, then schedule hourly.
4. **P0-3:** validate Traccar 6.6 cleanup on a copy; bound history and measure logical inventory separately from H2 filesystem size.
5. **Gate prerequisites:** parameterize load acceptance to **300/s**, implement hot/warm metrics, and add automated simday assertions.
6. **P1:** compress earlier after lateness measurement; resolve legal-hold/global retention before 45d; slim attrs only after per-worker fallback tests.
7. Run a bounded 1,500-vehicle sim + complete §5.4 gates. Expect retained inventory down; measure write generation separately.
8. **P2-1** behind a default-off flag: new VCS-only path, moving history dense, harsh/fuel/waste assertions pass.
9. **P3:** bound duplicate inventory → shrink raw retain → measured hot/warm split → device idle rates → optional true raw bypass → warm-only coalesce.
10. **P3-7/P3-8** only with playback parity and honest UI for older history.

---

## 9. Confirmed findings checklist

| Finding | Confidence |
|---------|------------|
| Path Device→Traccar→raw Kafka→Bridge→positions+VCS+outbox→events→workers | Confirmed |
| Timescale hypertable + compress 7d + retain 90d in `000030` | Confirmed |
| `prune-telemetry` exists but is **not** auto-scheduled in Compose | Confirmed |
| Prod Kafka retention **168h**; no `retention.bytes` | Confirmed |
| Traccar forward configured; **no** history retention in Ostoul configs | Confirmed |
| `vehicle_current_state` dual-write; live `ListLatest` uses VCS | Confirmed |
| `position.received` outbox payload includes attributes | Confirmed |
| 12 workers accept `position.received`; 3 claim every fix; others are throttled/conditional/no-claim | Confirmed |
| Trips/geofences/alerts create baseline idempotency amp; trips may claim then no-op | Confirmed |
| Duplicate `event_outbox_*` partial indexes | Confirmed |
| Device configure API exists (path for parked interval) | Confirmed |
| Adaptive parked sampling / GPS outbox bypass / Parquet archive / coalesce / consumer split | **Not present** (recommendations) |
| VCS-only update when intentionally skipping `positions` | **Not present** (required for F1/P2) |
| Hot/warm counters and automated feature assertions in §5.4 | **Not present** (gate prerequisites) |
| `load-acceptance` validates 100/s, not the 300/s 1,500-vehicle target | Confirmed gap |
| Global Timescale policy can override 365d/legal-hold tenant settings | Confirmed current gap |
| Feature-safety constraints F1–F8 + §5.4 gates | **Plan requirement** (partly unimplemented) |
| Exact bytes/row on the exhausted host | **Measure** with §6 (estimates only above) |

---

## 10. References (repo)

- ADRs: `0001`, `0007`, `0008` (superseded), `0013`, `0014`
- Features: `docs/features/scale-500.md`, `traccar-position-ingestion.md`, `kafka-outbox-relay.md`, `soft-delete-retention.md`, `position-domain-workers.md`, `device-integ.md`
- Code: `internal/traccar/*`, `internal/ingestion/pipeline.go`, `internal/telemetry/postgres/store.go`, `internal/outbox/outbox.go`, `cmd/prune-telemetry`, `cmd/ingest`, `cmd/ingest-http`, `cmd/worker`
- Deploy: `deploy/docker/docker-compose.yml`, `docker-compose.prod.yml`, `traccar.xml`, `docs/deploy.md`, `docs/go-live-plan.md` §7

External behavior references to verify during implementation:

- Apache Kafka 3.8 topic config: `retention.bytes` is per partition; deletion is segment-granular.
- PostgreSQL routine vacuuming: normal `VACUUM` usually reuses space internally; `VACUUM FULL` rewrites with an exclusive lock and extra disk.
- Timescale compression API: use `chunk_compression_stats('positions')`; statistics are captured at compression time.
- Traccar clear-history procedure: vendor guidance, validated against the pinned 6.6 image before production use.
