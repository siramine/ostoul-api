# O13 — Next Verticals Implementation Plan

**Status:** WM1–WM4 **done** (2026-08-15) — waste registry + run-day + verify/misses + evidence/completion reports; next sell polish or CX4/FS4 if deal needs  
**Created:** 2026-08-13  
**Updated:** 2026-08-15  
**Prior verticals:** [o12-verticals-implementation-plan.md](o12-verticals-implementation-plan.md) (rental + school + immobilize — shipped)  
**Competitive refs:** [§10.1 Cold-chain](competitive-assessment.md#101-cold-chain-monitoring), [§10.4 Construction](competitive-assessment.md#104-construction-and-heavy-equipment), [§10.8 Waste](competitive-assessment.md#108-waste-collection-and-municipal-fleets), dispatch / POD / tracking links (core + O6–O8)  
**Related:** [fuel-probes.md](features/fuel-probes.md) (W7 pattern to extend), [entitlement-matrix.md](api/entitlement-matrix.md), [events.md](events.md)

### Recommended build order (single team)

```text
F0 (shared docs + entitlements)           ← done
  → CC0–CC4 (sensor + cold-chain complete) ← done
  → CX1–CX3 (construction hours + worksite + hour maint) ← done
  → FS1–FS3 (field-service + SLA) ← done
  → WM1–WM4 (waste registry + run-day + verify/misses + evidence/reports) ← done; NEXT sell or CX4/FS4
```

Tracks are **independent after F0**. Parallelize only when capacity allows.

### Readiness (pre-coding)

| Track | Ready to code? | Score | First safe slice |
|-------|----------------|-------|------------------|
| Shared F0 | **Done** | — | Feature docs + entitlement stubs + event stubs |
| Cold-chain CC0 | **Done** | — | Sensor registry + VCS + series API |
| Cold-chain CC1 | **Done** | — | Thresholds + excursion worker + alerts + live panel |
| Cold-chain CC2 | **Done** | — | Series charts UI + door correlation + excursion timeline |
| Cold-chain CC3 | **Done** | — | Job / shipment profile link + job strip |
| Cold-chain CC4 | **Done** | — | Compliance CSV + calibration register |
| Construction CX1 | **Yes** | ~6/10 | Engine-hours on VCS + utilization report (no new mobile) |
| Field service FS1 | **Yes** | ~7/10 | Vertical templates + customer portal packaging on existing jobs |
| Waste WM1 | **Done** | — | Collection zones + planned routes registry (map-first) |
| Waste WM2 | **Done** | — | Run generate + progress board |
| Waste WM3 | **Done** | — | Dwell/confirm verify + miss detection |

**CC4 complete** (Path A cold-chain). Next: **CX1** or **FS1**.

**Locked defaults for coding** (override only via explicit decision):

| # | Topic | Default |
|---|--------|---------|
| D1 | Sensor samples | MVP bucket from `positions.attributes` (same as W7 fuel); dedicated hypertable only if volume forces it |
| D2 | Cold-chain entitlement | `cold_chain` Professional+; hardware honesty via `cap_temp` (do not invent temps without attrs) |
| D3 | Construction entitlement | `construction` Professional+ |
| D4 | Waste entitlement | `waste` Professional+ |
| D5 | Field-service entitlement | `field_service` Professional+ (gates vertical APIs/UI; core `/jobs*` stay on `dispatch`) |
| D6 | Multi-probe | Up to 4 named channels per vehicle (`cargo`, `ambient`, `return`, `custom_n`); channel config on vehicle/asset |
| D7 | Excursion | Alert when reading outside `[min,max]` for configured duration (default 5 min continuous) |
| D8 | Engine hours source | Prefer CAN / `io*` / `engineHours` attrs; fallback accumulate ignition-on time from VCS when no attr |
| D9 | Waste stop verify | Geofence dwell ≥ N seconds (default 45s) OR driver confirm; no video required for MVP |
| D10 | Field-service customer surface | Reuse `tracking_links` + branded portal; no separate native customer app in O13 |
| D11 | Map-first geo UX | Same as O12 D11 — no lat/lng typing for zones/stops/routes |
| D12 | Events | New types allowed (unlike O1–O11 ops-CRUD freeze) |
| D13 | Out of O13 | Video/ADAS, route *optimization* solvers, HOS/ELD, taxi marketplace, Stripe invoice items for vertical charges |

---

## 1. Goal

Ship **four** commercial vertical wedges as sellable plan add-ons, reusing Ostoul’s shared fleet OS:

| Vertical | Entitlement | Sellable claim |
|----------|-------------|----------------|
| **Cold-chain / refrigerated** | `cold_chain` (Pro+) | Multi-probe temp (humidity when present), thresholds, excursion + door-open alerts, graphs, compliance export, sensor-disconnect honesty |
| **Construction / heavy equipment** | `construction` (Pro+) | Engine hours, utilization, worksite geofences, after-hours / unauthorized movement, idle, hour-based maintenance hooks |
| **Waste / municipal** | `waste` (Pro+) | Planned collection routes, run-day completion, missed segments, stop verification, service evidence, contract reporting |
| **Field service / last-mile** | `field_service` (Pro+) | Industry job templates, SLA clocks, customer ETA portal packaging, proof packs, branch-aware dispatch board — **not** a second job engine |

**Not in this plan:** video/ADAS, route optimization solvers, ambulance/HOS, rental/school changes (those stay on O12 polish).

---

## 2. Architecture overview

```mermaid
flowchart TB
  subgraph Web["ostoul-web"]
    CCUI[Cold-chain screens]
    CXUI[Construction screens]
    WMUI[Waste screens]
    FSUI[Field-service screens]
  end

  subgraph API["ostoul-api"]
    CCP[internal/coldchain]
    CXP[internal/construction]
    WMP[internal/waste]
    FSP[internal/fieldservice]
    DISP[dispatch / trackinglinks]
    PIPE[ingestion.Pipeline]
    VCS[vehicle_current_state]
    OB[outbox]
  end

  subgraph Workers["cmd/worker"]
    AL[alerts]
    CCW[coldchain excursion]
    CXW[construction hours / after-hours]
    WMW[waste completion]
    NT[notifications]
    GF[geofences]
  end

  PG[(Postgres)]
  KF[Kafka ostoul.events]
  TC[Traccar]

  CCUI --> CCP
  CXUI --> CXP
  WMUI --> WMP
  FSUI --> FSP
  FSP --> DISP
  TC --> PIPE --> VCS
  PIPE --> OB
  CCP & CXP & WMP & FSP --> PG
  CCP & CXP & WMP --> OB
  OB --> KF
  KF --> AL & CCW & CXW & WMW & NT & GF
```

**Rules reused from existing product:**

| Pattern | Source |
|---------|--------|
| Tenant row model | ADR-0003 |
| Postgres SoR + outbox | ADR-0004, ADR-0005 |
| Entitlement gate | `billing.PlanEntitlements` + `requireEntitlement` |
| Sensor normalize on VCS | W6 diagnostics + W7 fuel probes |
| Alert rules catalog | `alert_rules` + alerts worker |
| Audit mutations | `recordAudit` |
| File uploads / evidence | `platform/storage` |
| Public share links | `internal/trackinglinks` |
| Map-first geo | O12 D11 / `LocationMap` / geofences |
| FormSpec + nav + i18n | ostoul-web |
| Soft-delete / retention | O11 `data_governance` where PII |

---

## 3. Shared foundation (build once)

### 3.0 F0 — Doc & billing gate (do first, ~2–3 days) — **DONE 2026-08-13**

| Task | Detail | Done when |
|------|--------|-----------|
| Feature docs | Create `docs/features/cold-chain.md`, `construction-equipment.md`, `waste-municipal.md`, `field-service.md` (status `approved`) | ✓ |
| Entitlements | Add `cold_chain`, `construction`, `waste`, `field_service` to `PlanEntitlements` (Professional+) and `entitlement-matrix.md` | ✓ (+ billing tests + web labels) |
| Event stubs | List O13 types in [events.md](events.md) as **planned** | ✓ |
| Hardware honesty | Confirm `cap_temp` on `device_models`; humidity opportunistic from attrs (no `cap_humidity` in F0) | ✓ documented in cold-chain.md |
| Roadmap pointer | Link this plan from [roadmap.md](roadmap.md) + features README | ✓ |

**Next after F0:** start **CC0** (sensor shared slice). CX1 / FS1 OK in parallel if capacity allows.

### 3.1 Shared sensor platform (CC0 — required by cold-chain; reused later) — **DONE 2026-08-13**

Fuel probes proved the pattern. Generalize **once** so cold-chain is not a one-off:

| Task | Detail | Status |
|------|--------|--------|
| Attribute registry | Central map: attribute aliases → typed channels (`fuel_level_pct`, `temp_c`, `humidity_pct`, `door_open`, `engine_hours`) | ✓ `internal/telemetry/sensors.go` |
| VCS columns | Nullable typed columns + `*_updated_at` (same COALESCE pattern as battery/fuel) | ✓ mig `000079` + dual-write |
| Series API helper | Shared bucket-from-positions helper parameterized by attr extractors | ✓ `telemetry.BucketFloatSamples` + `GET /cold-chain/series` |
| Disconnect honesty | If channel configured + `cap_*` but no sample within N minutes → `sensor_disconnected` candidate alert | ✓ `SensorSilent` helper (alert event in CC1) |

**Exit CC0:**

- [x] Temp + humidity aliases normalize onto VCS when present
- [x] `GET` series helper works for at least one temp channel
- [x] No invented values without attributes
- [x] Unit tests for alias precedence + clamp

**Next after CC0:** **CC1** (cold-chain vertical product). Construction CX1 may start in parallel if a second engineer is free (engine hours can use the same registry).

### 3.2 Packages & HTTP mounts

| Vertical | Go package | HTTP prefix | Gate helper |
|----------|------------|-------------|-------------|
| Cold-chain | `internal/coldchain` | `/api/v1/cold-chain/…` | `requireColdChain` |
| Construction | `internal/construction` | `/api/v1/construction/…` | `requireConstruction` |
| Waste | `internal/waste` | `/api/v1/waste/…` | `requireWaste` |
| Field service | `internal/fieldservice` | `/api/v1/field-service/…` | `requireFieldService` |

Core `/jobs*`, `/geofences*`, `/alerts*` remain on existing entitlements; vertical packages **compose** them.

### 3.3 Cross-cutting acceptance (every track)

- [ ] Tenant isolation tests on list/get
- [ ] Audit on every mutating Admin/Dispatcher action
- [ ] OpenAPI + [api/implemented.md](api/implemented.md)
- [ ] en / fr / ar strings
- [ ] Entitlement 403 when plan lacks flag (extend W12 deny tables)
- [ ] Soft-delete / retention hooks for PII where applicable

---

## 4. Path A — Cold-chain / refrigerated

**Competitive:** §10.1  
**Depends on:** F0 → CC0  
**Sellable when:** CC1–CC3 done (CC4 export optional for first paid pilots)

### 4.1 Domain model

```mermaid
erDiagram
  vehicles ||--o{ coldchain_channels : configures
  coldchain_channels ||--o{ coldchain_thresholds : has
  vehicles ||--o{ coldchain_excursions : records
  jobs ||--o| coldchain_shipment_profiles : optional
  coldchain_excursions ||--o{ coldchain_export_rows : evidence
```

**Tables (sketch):**

| Table | Purpose |
|-------|---------|
| `coldchain_channels` | Per vehicle: channel key, label, unit, source aliases override, enabled |
| `coldchain_thresholds` | Per channel: min/max, duration_sec, severity, active hours |
| `coldchain_excursions` | Open/closed excursion windows with min/max observed, started_at/ended_at |
| `coldchain_shipment_profiles` | Optional job-linked setpoint profile (pharma vs food) |
| `coldchain_calibrations` | Probe id, calibrated_at, due_at, certificate object key |

**Alert types (new):** `temp_excursion`, `humidity_excursion`, `door_open_while_cooling`, `sensor_disconnected`, `calibration_due`.

### 4.2 Waves

| Wave | ID | Scope | Effort | Depends | **What’s next when done** |
|------|----|-------|--------|---------|---------------------------|
| **CC0** | Shared sensor registry | Aliases → VCS temp/humidity/door; series helper | M | F0 | → **CC1** |
| **CC1** | Thresholds + excursions | Channel CRUD, rules, worker eval, alerts, live panel | L | CC0 | → **CC2** |
| **CC2** | Graphs + door logic | Series UI, door-open correlation, excursion timeline (**done**) | M | CC1 | → **CC3** |
| **CC3** | Job / shipment link | Attach profile to job; POD + excursion strip on job detail (**done**) | M | CC1, dispatch | → **CC4** or sell MVP |
| **CC4** | Compliance export | CSV excursion report + calibration register (**done**; PDF deferred) | M | CC2 | → polish / next vertical |

### 4.3 APIs (sketch)

```
GET/POST   /api/v1/cold-chain/channels?vehicleId=
PATCH      /api/v1/cold-chain/channels/{id}
GET/PUT    /api/v1/cold-chain/thresholds?vehicleId=&channelId=
GET        /api/v1/cold-chain/live?vehicleId=          # current VCS channels
GET        /api/v1/cold-chain/series?vehicleId=&channel=&from=&to=&bucket=
GET        /api/v1/cold-chain/excursions?vehicleId=&from=&to=
POST       /api/v1/cold-chain/excursions/{id}/ack
GET/POST   /api/v1/cold-chain/calibrations?vehicleId=
GET/POST   /api/v1/cold-chain/shipment-profiles
POST       /api/v1/jobs/{id}/cold-chain-profile       # link (CC3)
GET        /api/v1/cold-chain/reports/compliance?from=&to=
```

### 4.4 Events

| Type | When | Consumers |
|------|------|-----------|
| `coldchain.excursion_started` | threshold breached for duration | alerts, notifications |
| `coldchain.excursion_ended` | back in range | notifications, reports |
| `coldchain.sensor_disconnected` | no sample window | alerts |
| `coldchain.door_open` | door attr true while cooling | alerts |
| `coldchain.calibration_due` | cron / read path | notifications |

**Worker:** `coldchain-eval` on `position.received` (throttled) — compare channels vs thresholds; manage excursion open/close; emit events.

### 4.5 Web (ostoul-web)

| Nav | Items |
|-----|-------|
| **Cold-chain** (new) | Fleet temp board, Vehicle probes, Excursions, Calibrations, Compliance export |

Screens: live multi-channel strip on vehicle detail; excursion drawer with graph; job detail “temperature” tab when profile linked.

### 4.6 Acceptance (MVP = CC1+CC2)

- [x] Vehicle with temp attrs shows live °C; without attrs shows empty (not 0)
- [x] Threshold breach ≥ duration creates alert + excursion row
- [x] Series chart matches sampled attrs
- [x] Starter plan → 403 on all `/cold-chain/*`
- [x] Tenant isolation on excursions list
- [x] Door-open intervals overlay on series; excursion timeline UI

### 4.7 Path A checklist — “where am I?”

| If you just finished… | Do next | Blocked until |
|-----------------------|---------|---------------|
| Nothing | **F0** | — |
| F0 | **CC0** sensor registry | — |
| CC0 | **CC1** thresholds + worker | Hardware sample attrs in staging |
| CC1 | **CC2** graphs + door | — |
| CC2 | **CC3** job / shipment link | — |
| CC3 | **CC4** compliance export | — |
| CC4 | Start **CX1** or **FS1** per capacity | — |

---

## 5. Path B — Construction / heavy equipment

**Competitive:** §10.4  
**Depends on:** F0 (CC0 optional but useful for engine-hours attrs)  
**Sellable when:** CX1–CX2 done (CX3 maintenance hook done)

### 5.1 Domain model

```mermaid
erDiagram
  vehicles ||--o| construction_assets : extends
  geofences ||--o{ construction_worksites : marks
  construction_worksites ||--o{ construction_assignments : hosts
  vehicles ||--o{ construction_hour_ledger : accumulates
  construction_assets ||--o{ maintenance_work_orders : hour_based
```

**Tables (sketch):**

| Table | Purpose |
|-------|---------|
| `construction_assets` | Vehicle subtype: equipment class, hour meter source, attachable parent |
| `construction_worksites` | Geofence FK + site metadata (project code, contractor) |
| `construction_assignments` | Asset ↔ worksite window |
| `construction_hour_ledger` | Daily engine-hours deltas + source (`can` \| `estimated`) |
| `construction_movement_events` | After-hours / unauthorized movement cases |

**Alert types (new):** `after_hours_movement`, `unauthorized_site_exit`, `excessive_idle`, `hour_meter_gap`.

### 5.2 Waves

| Wave | ID | Scope | Effort | Depends | **What’s next when done** |
|------|----|-------|--------|---------|---------------------------|
| **CX1** | Hours + utilization | VCS `engine_hours`, ledger job, utilization API/UI | M | F0 (+ CC0 attrs ideal) | **done** |
| **CX2** | Worksites + movement | Site geofences, assignments, after-hours rules, alerts | L | CX1, geofences | **done** |
| **CX3** | Maintenance by hours | Hook `maintenance_depth` templates to hour thresholds | M | CX1, maintenance | **done** → sell or CX4 |
| **CX4** | Attachments / low-freq | Trailer/attachment tracking, sparse device intervals | M | CX2 | Defer if not sold |

### 5.3 APIs (sketch)

```
GET/PATCH  /api/v1/construction/assets/{vehicleId}
GET        /api/v1/construction/hours?vehicleId=&from=&to=
GET        /api/v1/construction/reports/utilization?from=&to=&siteId=
GET/POST   /api/v1/construction/worksites
GET/PATCH  /api/v1/construction/worksites/{id}
POST       /api/v1/construction/assignments
GET        /api/v1/construction/movement-events?from=&to=
POST       /api/v1/construction/movement-events/{id}/ack
```

### 5.4 Events

| Type | When | Consumers |
|------|------|-----------|
| `construction.hours_updated` | ledger write | maintenance hooks |
| `construction.after_hours_movement` | outside site window + motion | alerts, notifications |
| `construction.unauthorized_exit` | left assigned worksite | alerts |
| `construction.excessive_idle` | idle rule | alerts |

**Workers:**

1. **`construction-hours`** — periodic or on position: advance ledger from attr or ignition estimate  
2. **`construction-site`** — consume geofence enter/exit + schedule windows → movement events  

### 5.5 Web

| Nav | Items |
|-----|-------|
| **Construction** (new) | Utilization, Worksites, Hour meters, Movement board |

Reuse map + geofence editors (map-first). Vehicle detail shows hour meter + site assignment.

### 5.6 Acceptance (MVP = CX1+CX2)

- [x] Engine hours visible and non-decreasing on CAN vehicles; estimated path labeled honestly (CX1)
- [x] Worksite assignment + after-hours movement creates alert (CX2)
- [x] Utilization report: working hours from ledger deltas (idle/off-site in CX2)
- [x] Starter → 403 on `/construction/*`

### 5.7 Path B checklist — “where am I?”

| If you just finished… | Do next | Blocked until |
|-----------------------|---------|---------------|
| F0 | **CX1** hours | **done** |
| CX1 | **CX2** worksites | **done** |
| CX2 | **CX3** hour-based WO | **done** |
| CX3 | **Sell construction MVP** or CX4 if attachment SKU sold | Hardware SKU clarity for CX4 |
| CX2/CX3 done | Prefer **FS1** next (faster $) or **WM1** | — |

---

## 6. Path C — Waste / municipal

**Competitive:** §10.8  
**Depends on:** F0; benefits from FS patterns (templates, evidence) but can start registry alone  
**Sellable when:** WM1–WM3 done

### 6.1 Domain model

```mermaid
erDiagram
  waste_contracts ||--o{ waste_routes : covers
  waste_routes ||--o{ waste_stops : orders
  geofences ||--o{ waste_stops : verifies
  waste_routes ||--o{ waste_runs : schedules
  waste_runs ||--o{ waste_stop_events : records
  waste_runs ||--o{ waste_misses : flags
```

**Tables (sketch):**

| Table | Purpose |
|-------|---------|
| `waste_contracts` | Municipal contract metadata, SLA, reporting period |
| `waste_routes` | Named collection route, vehicle/driver defaults, weekday mask |
| `waste_stops` | Ordered stops + geofence_id / service radius |
| `waste_runs` | Run-day instance: date, status, vehicle, driver |
| `waste_stop_events` | arrived / serviced / skipped + evidence object keys |
| `waste_misses` | Missed segment records for contract reporting |

**Alert types (new):** `waste_stop_missed`, `waste_route_incomplete`, `waste_unauthorized_dump` (optional geofence).

### 6.2 Waves

| Wave | ID | Scope | Effort | Depends | **What’s next when done** |
|------|----|-------|--------|---------|---------------------------|
| **WM1** | Registry | Contracts, routes, stops (map-first) — **done** 2026-08-15 | L | F0 | → **WM2** |
| **WM2** | Run-day | Generate runs, assign, live progress board — **done** 2026-08-15 | L | WM1 | → **WM3** |
| **WM3** | Verify + misses | Dwell/confirm verification, miss detection, alerts — **done** 2026-08-15 | L | WM2, geofences | → **WM4** or sell |
| **WM4** | Evidence + reports | Photos/POD-like evidence, contract completion PDF/CSV — **done** 2026-08-15 | M | WM3 | → polish |

### 6.3 APIs (sketch)

```
GET/POST   /api/v1/waste/contracts
GET/PATCH  /api/v1/waste/contracts/{id}
GET/POST   /api/v1/waste/routes
GET/PATCH  /api/v1/waste/routes/{id}
GET/POST   /api/v1/waste/routes/{id}/stops
POST       /api/v1/waste/routes/{id}/reorder-stops
POST       /api/v1/waste/runs/generate          # date + routeIds
GET        /api/v1/waste/runs?date=&status=
GET/PATCH  /api/v1/waste/runs/{id}
POST       /api/v1/waste/runs/{id}/start|complete
POST       /api/v1/waste/runs/{id}/stops/{stopId}/service
POST       /api/v1/waste/runs/{id}/stops/{stopId}/skip
GET        /api/v1/waste/runs/{id}/progress
GET        /api/v1/waste/reports/completion?contractId=&from=&to=
```

### 6.4 Events

| Type | When | Consumers |
|------|------|-----------|
| `waste.run_started` | start | notifications |
| `waste.stop_serviced` | verify | progress UI |
| `waste.stop_missed` | end-of-window / complete | alerts, reports |
| `waste.run_completed` | complete | reports |
| `waste.route_incomplete` | complete with misses | alerts, notifications |

**Worker:** `waste-progress` — on `geofence.entered` / position dwell for active run stops → auto-suggest service; end-of-day miss sweep.

### 6.5 Web

| Nav | Items |
|-----|-------|
| **Waste** (new) | Contracts, Routes (map editor), Today’s runs, Misses, Completion reports |

Driver surface: reuse ops PWA / driver jobs patterns where possible (`POST …/service` with optional photo). Prefer **no** new native app in O13.

### 6.6 Acceptance (MVP = WM1–WM3)

- [x] Build route with ordered map stops (WM1)
- [x] Generate run for a weekday (WM2)
- [x] Dwell or confirm marks stop serviced; incomplete run creates misses (WM3)
- [x] Completion report counts serviced vs missed by contract (WM4)
- [x] Starter → 403 on `/waste/*`

### 6.7 Path C checklist — “where am I?”

| If you just finished… | Do next | Blocked until |
|-----------------------|---------|---------------|
| F0 | **WM1** registry | Prefer after CC/CX MVP if solo |
| WM1 | **WM2** run-day | — |
| WM2 | **WM3** verify + misses | Geofence quality for stop radii |
| WM3 | **Sell municipal MVP** or **WM4** evidence | Sample contract report from first city |
| WM4 | Stop — do not start video route cams | — |

**Progress:** WM1–WM4 complete — registry + generate/start/complete + dwell/confirm verify + misses/alerts + optional stop photo evidence + Completion reports (JSON/CSV/PDF) + Today’s runs + Misses board. Next sell or CX4/FS4 if deal needs.

---

## 7. Path D — Field service / last-mile distribution

**Competitive:** core dispatch positioning (not §10.x vertical); packaging gap  
**Depends on:** F0; existing `dispatch`, `dispatch_ops`, `tracking_links`, POD, branches  
**Sellable when:** FS1–FS3 done

### 7.1 Design rule

**Do not fork the job engine.** Field service is a **product skin + policy layer** on jobs:

| Concern | Implementation |
|---------|----------------|
| Job lifecycle | Existing `jobs` status machine |
| Templates / import | Extend `dispatch_ops` templates with vertical presets |
| Customer ETA | Existing tracking links + org branding |
| Evidence | Existing POD + attachments |
| Branch routing | Existing `branches` entitlement |
| Vertical gate | `field_service` unlocks presets, SLA fields, packaged boards/reports |

```mermaid
erDiagram
  field_service_presets ||--o{ job_templates : seeds
  jobs ||--o| field_service_job_ext : extends
  jobs ||--o{ tracking_links : shares
  jobs ||--o{ proof_of_delivery : proves
```

**Tables (sketch):**

| Table | Purpose |
|-------|---------|
| `field_service_presets` | Named industry packs (HVAC, parcel, pharma delivery) → default stops, SLA, forms |
| `field_service_job_ext` | job_id PK: sla_due_at, customer_ref, service_window_start/end, priority |
| `field_service_sla_events` | breached / rescued timestamps for reporting |

### 7.2 Waves

| Wave | ID | Scope | Effort | Depends | **What’s next when done** |
|------|----|-------|--------|---------|---------------------------|
| **FS1** | Presets + ext fields | Presets CRUD, job_ext on create, nav “Field service” board | M | F0, dispatch | **done** → **FS2** |
| **FS2** | Customer pack | Branded tracking defaults, proof pack zip/PDF, dispatcher board filters | M | FS1, tracking_links, branding | **done** → **FS3** |
| **FS3** | SLA clocks | Due timers, breach alerts, weekly SLA report | M | FS1 | **done** → polish / FS4 |
| **FS4** | Driver offline pack | Tie-in ops PWA offline queue for POD (already W9) | S | FS2, ops-pwa | Only if field techs need it |

### 7.3 APIs (sketch)

```
GET/POST   /api/v1/field-service/presets
GET/PATCH  /api/v1/field-service/presets/{id}
POST       /api/v1/field-service/jobs              # creates job + job_ext from preset
GET        /api/v1/field-service/board?date=&branchId=&sla=
GET        /api/v1/field-service/jobs/{id}/proof-pack
GET        /api/v1/field-service/reports/sla?from=&to=
```

Existing `/jobs*`, `/jobs/{id}/tracking-links`, POD routes remain canonical for mutations where possible.

### 7.4 Events

| Type | When | Consumers |
|------|------|-----------|
| `fieldservice.job_created` | preset create | analytics |
| `fieldservice.sla_breached` | due passed in_progress/assigned | alerts, notifications |
| `fieldservice.sla_rescued` | completed before/after breach clear | reports |

**Worker:** `fieldservice-sla` — poll/open jobs with `sla_due_at` → breach event once.

### 7.5 Web

| Nav | Items |
|-----|-------|
| **Field service** (new) | Board (SLA-aware), Presets, Proof packs, SLA report |

Deep-link into existing Job detail; do not duplicate full job CRUD screens.

### 7.6 Acceptance (MVP = FS1+FS2; FS3 = SLA depth)

- [x] Create job from preset with service window + customer ref (FS1)
- [x] Board filters by SLA state; tracking link works with branding (FS2 branding; FS1 basic sla filter)
- [x] Proof pack downloads POD + photos for one job (FS2)
- [x] Starter → 403 on `/field-service/*`; core jobs still work with `dispatch` only
- [x] SLA breach once + rescue events; alerts on breach; `GET /field-service/reports/sla` (FS3)

### 7.7 Path D checklist — “where am I?”

| If you just finished… | Do next | Blocked until |
|-----------------------|---------|---------------|
| F0 | **FS1** presets | — |
| FS1 | **FS2** customer pack | Org branding entitlement for demos |
| FS2 | **FS3** SLA | — |
| FS3 | **Sell field-service SKU** or FS4 if offline POD gaps | Ops PWA adoption |
| FS2/FS3 done | Good time to start **WM1** (shared evidence lessons) | — |

---

## 8. Shared vs path-specific (quick map)

| Capability | Shared | CC | CX | WM | FS |
|------------|--------|----|----|----|----|
| F0 entitlements + feature docs | ✓ | | | | |
| Sensor attr → VCS + series helper | ✓ (CC0) | ✓ | hours | | |
| Alert rules + worker | ✓ | excursions | movement | misses | SLA |
| Geofences map-first | ✓ | | worksites | stops | |
| Jobs / POD / tracking links | ✓ | shipment profile | | optional | **core** |
| Compliance / contract export | pattern | ✓ | util report | ✓ | SLA report |
| Immobilize | O12 only | — | — | — | — |
| Native mobile apps | — | — | — | — | — (PWA OK) |

---

## 9. Event catalog additions (all O13)

Append to [events.md](events.md) as **planned**, then promote with first producer:

**Cold-chain:** `coldchain.excursion_started`, `coldchain.excursion_ended`, `coldchain.sensor_disconnected`, `coldchain.door_open`, `coldchain.calibration_due`  

**Construction:** `construction.hours_updated`, `construction.after_hours_movement`, `construction.unauthorized_exit`, `construction.excessive_idle`  

**Waste:** `waste.run_started`, `waste.stop_serviced`, `waste.stop_missed`, `waste.run_completed`, `waste.route_incomplete`  

**Field service:** `fieldservice.job_created`, `fieldservice.sla_breached`, `fieldservice.sla_rescued`

---

## 10. Entitlements & packaging

| Flag | Starter | Professional | Enterprise | Notes |
|------|---------|--------------|------------|-------|
| `cold_chain` | — | ✓ | ✓ | Needs temp-capable devices for honesty |
| `construction` | — | ✓ | ✓ | |
| `waste` | — | ✓ | ✓ | |
| `field_service` | — | ✓ | ✓ | Does not replace `dispatch` |

Update: `internal/billing/billing.go`, `entitlement_gates.go`, W12 deny tests, Billing UI labels (en/fr/ar), Stripe price metadata only if sold as separate add-on SKUs later (default: included in Pro+ matrix like `rental`).

---

## 11. Suggested milestone schedule (solo / small team)

| Milestone | Waves | Outcome |
|-----------|-------|---------|
| **M0** | F0 | Docs + flags; coding unlocked |
| **M1** | CC0 + CC1 | First refrigerated demo (live temp + excursion) |
| **M2** | CC2 | Graphs + door; cold-chain MVP sellable |
| **M3** | CX1 + CX2 | Construction MVP sellable |
| **M4** | FS1 + FS2 | Field-service SKU sellable (fast packaging win) |
| **M5** | WM1–WM3 | Waste MVP sellable |
| **M6** | CC3–CC4, CX3, FS3, WM4 | Depth / reports / SLA / compliance |

If two engineers: after M0, pair **CC0→CC*** with **FS1→FS2** (sensor vs packaging), then CX, then WM.

---

## 12. Global “what’s next” board

Use this as the standing order when unsure:

1. **Is F0 merged?** If no → do F0.  
2. **Do you need a demo this month?** Prefer cold-chain live/excursions (if hardware attrs available) or **FS1** (if software-only demo).  
3. **Is cold-chain Path A done (CC4)?** Start **CX1** or **FS1**.  
4. **Is construction or field-service sold?** Start **WM1** only with a municipal prospect; otherwise deepen CC/CX reports.  
5. **Never** start video, route-opt, or a second job engine under this plan.

### Per-track status stub (update as you go)

| Track | Current wave | Next wave | Blocker |
|-------|--------------|-----------|---------|
| Shared | **F0 done** | — | — |
| Cold-chain | **CC4 done** | polish / PDF later | — |
| Construction | **CX1–CX3 done** | sell MVP or CX4 | — |
| Waste | **WM4 done** | sell polish | — |
| Field service | **FS1–FS3 done** | FS4 if offline gap / sell | — |

---

## 13. Exit criteria for “O13 done”

- [ ] All four entitlements enforced and documented in the matrix  
- [x] Cold-chain: live channels + excursions + series + compliance export (CSV) + calibrations  
- [x] Construction: hours + worksites + after-hours alerts + utilization (+ CX3 hour-based maintenance)  
- [x] Waste: routes + runs + miss detection + completion report (WM1–WM4)  
- [x] Field service: presets + board + proof pack + SLA clocks/report — **FS1–FS3 done**  
- [ ] Events catalog updated from planned → produced  
- [ ] Scorecard rows added in [OSTOUL_FEATURE_PROGRESS_ASSESSMENT.md](OSTOUL_FEATURE_PROGRESS_ASSESSMENT.md)  
- [ ] Honest marketing: no claim of video, route optimization, or HOS

---

## 14. Feature docs to create in F0

| Doc | Path |
|-----|------|
| Cold-chain monitoring | `docs/features/cold-chain.md` |
| Construction / heavy equipment | `docs/features/construction-equipment.md` |
| Waste / municipal | `docs/features/waste-municipal.md` |
| Field service / last-mile | `docs/features/field-service.md` |

Each doc should copy `docs/features/templates/FEATURE.md`, set status `approved`, and link back to this plan’s wave IDs (CC*/CX*/WM*/FS*).
