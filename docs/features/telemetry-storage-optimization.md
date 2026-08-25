# Feature: Telemetry storage optimization

| Field | Value |
|-------|-------|
| **Status** | in_progress |
| **Owner** | platform |
| **Created** | 2026-08-25 |
| **Updated** | 2026-08-25 |
| **Related ADRs** | [0014](../adr/0014-timescale-position-history.md), [0013](../adr/0013-kafka-positions-topic.md), [0002](../adr/0002-event-driven-telemetry.md) |
| **Implementation plan** | [telemetry-storage-optimization-plan.md](../telemetry-storage-optimization-plan.md) |

## Goal / problem statement

At pilot/production scale (hundreds–thousands of vehicles @ ~5s), full-rate history plus duplicated JSONB on outbox/Kafka and per-consumer idempotency rows drive **~1.5–2 TB** steady disk for ~1,500 devices. Operators need the same live map, trips, geofences, alerts, and verticals on a **smaller, predictable** storage footprint.

## Scope

### In scope

- Ops: prune cron, secondary table retention, Timescale chunk tuning (S0) — **shipped**
- Slim `position.received` outbox payloads (S1) — **shipped behind `OSTOUL_POSITION_EVENT_SLIM` (default off)**
- Traccar attribute allowlist at normalize (S2) — **shipped behind `OSTOUL_ATTR_ALLOWLIST` (default off)**
- Geofence state UPSERT only on transition (S3) — **shipped behind `OSTOUL_GEOFENCE_TRANSITION_UPSERT` (default off)**
- Smarter `processed_events` claims (S4) — **shipped (always on; construction-hours claim + early no-op filters)**
- Significant-change history gate + parked heartbeat; VCS always hot (S5) — **shipped behind `OSTOUL_HISTORY_SIGNIFICANT_CHANGE` (default off)**
- Tiered history / downsample after hot window; retention vs legal-hold honesty (S6) — **shipped: CAGG always; reads/raw prune behind `OSTOUL_HISTORY_TIERED` (default off)**
- Optional entitlement-aware fan-out (S7) — **shipped S7.2 behind `OSTOUL_VERTICAL_FANOUT_FILTER` (default off); S7.1 `coldchain.sample` deferred**

### Out of scope

- Replacing Timescale, outbox, or Kafka
- Traccar as product system of record
- Live-traffic ETAs / routing changes
- Forensics object-store for raw attributes (v1)

## Dependencies

- Domains: telemetry, vehicles (VCS), outbox, geofences, trips, alerts, cold-chain, school, waste, construction, rental
- External systems: TimescaleDB, Kafka, Traccar (wire format only in `internal/traccar`)
- Feature docs: [scale-500.md](scale-500.md), [soft-delete-retention.md](soft-delete-retention.md), [vehicle-current-state.md](vehicle-current-state.md), [traccar-position-ingestion.md](traccar-position-ingestion.md)

## API changes

- Endpoints: history GETs keep DTOs; document density/resolution (S5/S6)
- DTOs: no breaking fields; optional metadata `historyResolution: full|thinned|aggregated`
- Auth / tenant notes: optional later overrides under `data_governance`

## Database changes

- Tables / indexes: prune targets extended (S0); VCS gate columns (`000110`); **`positions_1min` CAGG** (`000111`); Timescale global 90d drop **removed** — prune-driven + legal-hold skip
- Migrations: `000109` chunk interval 1d; `000110` VCS last history sample; `000111` CAGG + retention honesty
- Hot window default **7d** (`OSTOUL_HISTORY_HOT_WINDOW`); cold retain **90d** default (`OSTOUL_RETAIN_POSITIONS` / tenant settings)

## Event changes

- Produced: `position.received` always includes `positionId`, `altitudeM`, `recordedAt`; when `OSTOUL_POSITION_EVENT_SLIM=1`, `attributes` is allowlisted only (`telemetry.PositionEventAttrAllowlist`). When `OSTOUL_ATTR_ALLOWLIST=1`, Traccar normalize persists the same allowlist on `positions` / VCS JSON.
- Consumed: existing position workers; alerts/coldchain/construction already read `attributes` map (+ VCS fallback for battery/ext power). Must tolerate missing fat keys when slim/allowlist is on.
- Optional later: `position.tick` (prefer slim received without history row — plan D / Q2)

## UI changes

- Screens / components in ostoul-web: optional playback density hint when parked / aged history
- Native apps: none required if DTOs stable

## Edge cases

- Cold-chain channels active → full-rate history (plan D7)
- Active trip → full-rate history (D8)
- Idle alert rules shorter than heartbeat → set `OSTOUL_HISTORY_HEARTBEAT` ≤ threshold/2
- When S5 flag on and parked: `positions` + `position.received` thin to significant change / heartbeat; **live map unchanged** (VCS every fix)
- Legal hold vs Timescale global drop — **fixed in S6**: global retention policy removed; `prune-telemetry` skips `legal_hold` tenants for raw + CAGG
- When `OSTOUL_HISTORY_TIERED=1`: History unions raw (≤ hot window) + `positions_1min` (~1/min); prune drops raw after hot window and CAGG after retention_days
- Trip route for trips ended > hot window with stored OSRM match: prefer matched path (S6.5)
- Out-of-order / late Traccar fixes: VCS newer-wins unchanged
- Trip distance integration must **not** gate on VCS stale (Kafka lag); trips worker reads history

## Rollout plan

- Feature flag: per-wave `OSTOUL_*` (see plan D12); default off until staging gate
- S1 enable: set `OSTOUL_POSITION_EVENT_SLIM=1` on ingest-http/api after worker tests + load-acceptance
- S2 enable: set `OSTOUL_ATTR_ALLOWLIST=1` on ingest-http/api (Traccar normalize path)
- S3 enable: set `OSTOUL_GEOFENCE_TRANSITION_UPSERT=1` on worker
- S5 enable: set `OSTOUL_HISTORY_SIGNIFICANT_CHANGE=1` on ingest-http/api; tune `OSTOUL_HISTORY_MOVE_M` / `SPEED_DELTA_KMH` / `HEARTBEAT` (defaults 25m / 3km/h / 10m). Idle alert rules shorter than 2× heartbeat need a shorter heartbeat.
- S6 enable: migrate `000111` (CAGG + remove global drop); set `OSTOUL_HISTORY_TIERED=1` on **api** + **prune-telemetry** after CAGG policy has caught up (~8d refresh window). Optional `OSTOUL_HISTORY_HOT_WINDOW=168h` (default 7d).
- S7 enable: set `OSTOUL_VERTICAL_FANOUT_FILTER=1` on **worker** after S5/S6 measure if cold/school/waste/rental DB QPS still high; optional `OSTOUL_VERTICAL_FANOUT_FILTER_TTL=60s`.
- Migration strategy: additive → flag on → measure → default on
- Monitoring / alerts: insert vs webhook ratio, prune lag, disk, existing scale-500 gates
- Rollback: flags off (tiered reads/raw prune stop; vertical filter stops); CAGG remains harmless; hot raw retained again at next prune cycle until retention_days

## Open questions

See plan §10 (retain 90 vs 45d, tick vs slim received, idle heartbeat, CAGG vs job).

## Success metrics (1,500 @ 5s)

| Metric | Target after S5+S6 |
|--------|-------------------|
| Daily all-in write | ~40–60 GB (from ~120 GB) |
| Steady positions-related disk | ~0.25–0.45 TB (from ~1.5–2 TB class) |
| Live map freshness | Unchanged (VCS every fix) |
| Load-acceptance (500@5s) | PASS |

### Measured before (500 @ 5s, 2026-08-25)

Local compose harness — see [plan §Measured baseline](../telemetry-storage-optimization-plan.md#measured-baseline-before--2026-08-25-local-compose):

| Metric | Before |
|--------|-------:|
| Ingest ok rate | ~100/s (0 errors/DLQ) |
| Postgres hot growth (positions + outbox + processed) | **~16.8 GB/day** |
| Whole DB growth | **~17.7 GB/day** |
| Hot bytes / accepted position | **~2.1 KB** |
| Dominant writer | `event_outbox` (~8.7 GB/day) > `positions` (~5.4 GB/day) |

### Measured after — flags ON (2026-08-25)

Same 500@5s heavy sim (mostly moving + active trips → D8 full-rate). See [plan §Measured after](../telemetry-storage-optimization-plan.md#measured-after-flags-on--2026-08-25-local-compose):

| Metric | After | vs before |
|--------|------:|----------:|
| Ingest ok rate | ~100/s (0 errors/DLQ) | OK |
| Hot growth | **~15.4 GB/day** | **−9%** |
| Whole DB growth | **~15.8 GB/day** | **−11%** |
| Positions insert vs webhook | ~92/s vs ~100/s | slight S5 thin |
| Attr JSON on positions | ~172 B | −14% |

**Not yet proven on moving-only sim** (D8). **Proven on parked-heavy 60%:** hot **~6.3 GB/day (−62% vs 16.8)** — see plan §Measured after parked-heavy.

Re-run parked proof: `make compose-sim-parked-heavy` then `scripts/tso-storage-baseline.ps1`.
