# O12 — Full Verticals Implementation Plan (Rental + School)

**Status:** planned — rental R0–R5 **done**; school **S1–S6 done** + polish/deferred follow-up (SMS OTP, real FCM) (2026-08-12)  
**Created:** 2026-08-11  
**Updated:** 2026-08-12  
**Supersedes for O12:** registry-only brief in [ops-crud-commercial-expansion.md](ops-crud-commercial-expansion.md) §O12  
**Competitive refs:** [§10.5 School](competitive-assessment.md#105-school-and-passenger-transport), [§10.6 Rental](competitive-assessment.md#106-vehicle-rental), [§10.2 Immobilization](competitive-assessment.md#102-remote-immobilization)  
**Assessment:** Vehicle rental + Remote immobilization = **MOSTLY_COMPLETE**; School / passenger = **MOSTLY** after S1–S5 + follow-up ([scorecard](OSTOUL_FEATURE_PROGRESS_ASSESSMENT.md))

### Readiness (pre-coding)

| Track | Ready to code? | Score | First safe slice |
|-------|----------------|-------|------------------|
| Rental R1–R2 (registry + checkout) | **Yes** after F0 | ~6/10 | Customers / agreements / checkout — no mobile platform needed |
| School S1 (registry only) | **Yes** after F0 | ~5/10 | Students / routes / assignments — no phone/push yet |
| School S2b–S3 mobile apps | **S3–S5 + follow-up done** | ~9/10 | SSE + share links shipped; SMS OTP / real FCM still open |
| Phone GPS S3b | **Done** | — | Driver positions → Pipeline + virtual devices + hybrid D3 |
| Rental R5 live immobilize | **Done** | — | Stolen + live Traccar after R0/R3 |

**Do this before any vertical PR:** §3.0 Foundation F0 (feature docs + entitlements + open-question defaults below).

**Locked defaults for coding** (override only via explicit decision):

| # | Topic | Default |
|---|--------|---------|
| D1 | Guardian auth | Email magic-link first; SMS OTP as follow-up when Twilio ready |
| D2 | Refresh tokens | JSON body refresh (native secure storage); not HttpOnly cookie |
| D3 | School `position_source` default | `hybrid` |
| D4 | Boarding default | Driver-app confirm only (no auto-board on geofence) |
| D5 | Immobilize entitlement | Enterprise + device capability; rental may *request* when both flags on |
| D6 | Parent without app | Defer SMS web link; Parent app APIs first (`school_share_links` later if needed) |
| D7 | SOS MVP | Driver-app button only (no Traccar alarm dual-write yet) |
| D8 | Rental charges | CSV / draft lines only (no Stripe invoice items) |
| D9 | Parent live v1 | Poll `GET …/live` every 5–10s; SSE as S3 follow-up |
| D10 | Region limits | Geofence set only (no reverse-geocode country) |
| D11 | School routes/stops admin UX | **Map-first** create/edit (no lat/lng typing). Same rule for any related ordered-stop admin surfaces that place geo points. Reuse `LocationMap` / sites + geofences patterns; jobs keep `MapStopsField`. |
---

## 1. Goal

Ship **both** commercial vertical wedges end-to-end:

| Vertical | Entitlement | Sellable claim |
|----------|-------------|----------------|
| **Vehicle rental** | `rental` (Professional+) | Agreements, availability, checkout/return, mileage & geofence limits, overdue, damage, stolen workflow, usage billing, **safety-gated immobilize** |
| **School / passenger** | `school_transport` (Professional+) | Routes/stops, students/guardians, run-day boarding, attendance, **driver + parent native apps** (APIs on Ostoul; apps in other repos), phone-GPS ingest option, arrival notices, deviation / SOS, privacy controls |

This plan **includes** event-bus types, workers, alert types, and immobilization — unlike the ops-CRUD track that froze the event engine for O1–O11.

**School mobile:** native **Driver** and **Parent** apps are built in **separate projects**. Ostoul ships the full backend contract, auth, phone position ingest, push fan-out, and admin config — see [features/school-mobile-apps.md](features/school-mobile-apps.md).

**Not in this plan:** video/ADAS, route *optimization* solvers, cold-chain, waste, construction verticals; native iOS/Android UI code (external repos).

---

## 2. Architecture overview

```mermaid
flowchart TB
  subgraph Web["ostoul-web"]
    RUI[Rental screens]
    SUI[School admin screens]
  end

  subgraph Mobile["External mobile repos"]
    DA[School Driver app]
    PA[School Parent app]
  end

  subgraph API["ostoul-api"]
    RH[rental package + HTTP]
    SH[school package + HTTP]
    SM[school driver/parent mobile APIs]
    IM[immobilize package]
    TL[trackinglinks extend]
    PIPE[ingestion.Pipeline]
    OB[outbox]
  end

  subgraph Workers["cmd/worker"]
    RW[rental limits / overdue]
    SW[school boarding / deviation]
    IW[immobilize command ack]
    AL[alerts]
    NT[notifications + push]
    GF[geofences]
    TR[trips]
  end

  PG[(Postgres)]
  KF[Kafka ostoul.events]
  TC[Traccar]
  HW[Hardware trackers]

  RUI --> RH
  SUI --> SH
  DA --> SM
  PA --> SM
  DA -->|phone GPS| PIPE
  HW --> TC --> PIPE
  RH --> PG
  SH --> PG
  SM --> PG
  IM --> PG
  PIPE --> PG
  PIPE --> OB
  RH --> OB
  SH --> OB
  IM --> OB
  OB --> KF
  KF --> RW & SW & IW & AL & NT & GF & TR
  IW --> TC
```

**Rules reused from existing product:**

| Pattern | Source |
|---------|--------|
| Tenant row model | ADR-0003 |
| Postgres SoR + outbox | ADR-0004, ADR-0005 |
| Entitlement gate | `billing.Entitlement*` + `requireEntitlement` |
| Audit mutations | `recordAudit` |
| File uploads | `platform/storage` |
| Public share links | `internal/trackinglinks` |
| Cron / SMTP without Kafka | report schedules pattern (reminders only) |
| FormSpec + nav + i18n | ostoul-web |

---

## 3. Shared foundation (build once, both verticals)

### 3.0 F0 — Doc & billing gate (do first, ~1–2 days)

| Task | Detail |
|------|--------|
| Feature docs | Create + approve `docs/features/vehicle-rental.md`, `school-transport.md`, `remote-immobilization.md`; promote `school-mobile-apps.md` → `approved` |
| Entitlements | Add `rental`, `school_transport`, `immobilize` to `internal/billing/billing.go` `PlanEntitlements` (Pro+ / Enterprise per §3.1) |
| Event stubs | List new types in [events.md](events.md) as **planned** (constants land with first producer PR) |
| ops-crud | O12 row points here only — do **not** implement the registry-only stub as a separate track |

### 3.0b Platform gaps (exist in docs, **not** in codebase yet)

Reusable today: `ingestion.Pipeline`, VCS dual-write, `PermDriverWrite`, `users.driver_id`, entitlement gate, audit, SSE hub (fleet), notifications in_app/email/sms, `trackinglinks.SnapCoordinate`, Traccar `SendCommand`.

| Gap | Needed by | Notes |
|-----|-----------|-------|
| Refresh tokens | S2b, mobile apps | New `POST /auth/refresh` + store; body tokens (D2) |
| Guardian OTP / magic-link | S2b | Not org users; new audience JWT |
| Push / FCM / APNs | S2b (can stub no-op) | Today: in_app / email / sms only |
| `devices.kind` + synthetic IMEI | S3b | **Shipped** — `kind=mobile_driver`, IMEI `MOBILE-{vehicleId}` |
| Parent-scoped live | S3 | Poll first (D9); don’t reuse fleet SSE as-is |
| Non-job share links | Optional D6 | **New** `school_share_links` if needed — do **not** overload job `tracking_links` |

### 3.1 Packages & entitlements

| Item | Detail |
|------|--------|
| Go packages | `internal/rental`, `internal/school`, `internal/immobilize` (shared safety) |
| HTTP | Mount under `/api/v1/rental/…`, `/api/v1/school/…`, `/api/v1/immobilize/…` |
| Entitlements | `rental`, `school_transport`, `immobilize` (Enterprise-only recommended for immobilize; rental can *request* if both flags on) |
| Plans | Professional+: `rental`, `school_transport`; Enterprise+: those + `immobilize` + branches/custom roles already present |
| Feature docs | `vehicle-rental.md`, `school-transport.md`, `remote-immobilization.md`, **`school-mobile-apps.md`** (driver/parent API contract) |

### 3.2 Shared immobilize module (P1 safety)

Required for **rental full**; optional policy hook for school (usually off).

```mermaid
sequenceDiagram
  participant U as Admin / Approver
  participant API as immobilize API
  participant OB as outbox
  participant W as immobilize worker
  participant TC as Traccar
  participant VS as vehicle_current_state

  U->>API: POST /immobilize/requests (vehicleId, reason, agreementId?)
  API->>VS: read speedKmh, ignition
  alt speedKmh > 0 OR unsafe policy
    API-->>U: 409 unsafe_to_immobilize
  else safe
    API->>API: create request pending_approval
    API->>OB: rental.immobilize_requested (or immobilize.requested)
    U->>API: POST …/approve (second actor if two-person)
    API->>OB: immobilize.approved
    W->>TC: engineStop / custom cmd
    TC-->>W: commandResult / timeout
    W->>OB: immobilize.acked | immobilize.failed
  end
```

**Hard rules (competitive §10.2):**

- Never immobilize when `speedKmh > 0` (treat as critical defect if violated)
- Permission + mandatory confirmation UI + full audit
- Optional two-person approval (`requester_user_id ≠ approver_user_id`)
- Ack / timeout / failure handling; emergency **restore mobility** command path
- Tenant policy: enabled devices only; capability flag from hardware catalogue (O9)

### 3.3 Event catalog additions (both verticals)

Append to [events.md](events.md) and `internal/eventbus` constants:

| Type | Producer | Consumers |
|------|----------|-----------|
| `immobilize.requested` | immobilize API | notifications, audit fan-out |
| `immobilize.approved` | immobilize API | immobilize worker |
| `immobilize.acked` | immobilize worker | notifications, rental |
| `immobilize.failed` | immobilize worker | notifications, alerts |
| `immobilize.restored` | immobilize API/worker | notifications |
| *(rental — §4.4)* | | |
| *(school — §5.8)* | | |

### 3.4 Cross-cutting acceptance

- [x] Tenant isolation tests on every list/get *(rental/immobilize trust tests; school TBD)*
- [x] Audit on every mutating Admin/Dispatcher (and immobilize) action *(incl. `rental.stolen.immobilize`)*
- [x] OpenAPI + [api/implemented.md](api/implemented.md) *(rental attribution fields documented)*
- [x] en / fr / ar strings *(rental attribution labels)*
- [x] Entitlement 403 when plan lacks flag *(rental + immobilize trust tests)*
- [ ] Soft-delete / retention hooks for PII entities (align O11 `data_governance`)

---

## 4. Vertical A — Vehicle rental

### 4.1 Domain model

```mermaid
erDiagram
  rental_customers ||--o{ rental_agreements : signs
  rental_rate_plans ||--o{ rental_agreements : prices
  vehicles ||--o{ rental_agreements : rents
  rental_agreements ||--o| rental_checkouts : checkout
  rental_agreements ||--o| rental_returns : return
  rental_agreements ||--o{ rental_damage_reports : has
  rental_agreements ||--o{ rental_limit_breaches : breaches
  rental_agreements ||--o{ rental_usage_charges : bills
  geofences ||--o{ rental_agreement_geofences : limits
  branches ||--o{ rental_agreements : pickup_return
  immobilize_requests }o--|| rental_agreements : optional
```

**Tables (sketch):**

| Table | Purpose |
|-------|---------|
| `rental_customers` | Renter identity, docs refs, blacklist |
| `rental_rate_plans` | Daily/hourly/km, overtime, excess-km |
| `rental_agreements` | Status machine, vehicle, customer, window, deposit, odo/fuel baselines |
| `rental_vehicle_blocks` | Availability: reserved / out / maintenance / blocked |
| `rental_checkouts` / `rental_returns` | Forms + photo object keys + signatures |
| `rental_damage_reports` | Checklist JSON + attachments + cost lines |
| `rental_agreement_geofences` | Allowed geofence IDs / region codes |
| `rental_limit_breaches` | Mileage / geofence / region / overdue records |
| `rental_usage_charges` | Draft charge lines from metering |
| `rental_stolen_cases` | Case log + linked immobilize requests |

**Agreement status:** `draft → reserved → active → returned → closed` (+ `cancelled`, `stolen`).

### 4.2 Waves

| Wave | ID | Scope | Effort* | Depends |
|------|----|-------|---------|---------|
| **R0** | Shared immobilize scaffold | Module + policy + cmd stub | M | O9 capability flags helpful |
| **R1** | Registry | Customers, rate plans, agreements CRUD, availability calendar | L | branches optional |
| **R2** | Checkout / return / damage | Forms, storage, status transitions | M | R1 |
| **R3** | Telemetry limits | Mileage, geofence, region, overdue worker + alerts | L | R2, trips, geofences |
| **R4** | Usage billing + reports | Meter from trips, charge drafts, utilization reports | M | R3 |
| **R5** | Stolen + immobilize live | Stolen workflow + real Traccar cmd + restore | L | R0, R3 |

\*XS–XL combined api+web.

### 4.3 APIs (sketch)

```
# Registry
GET/POST   /api/v1/rental/customers
GET/PATCH  /api/v1/rental/customers/{id}
GET/POST   /api/v1/rental/rate-plans
GET/PATCH  /api/v1/rental/rate-plans/{id}
GET/POST   /api/v1/rental/agreements
GET/PATCH  /api/v1/rental/agreements/{id}
POST       /api/v1/rental/agreements/{id}/reserve|activate|cancel|close
GET        /api/v1/rental/availability?from=&to=&branchId=

# Ops
POST       /api/v1/rental/agreements/{id}/checkout
POST       /api/v1/rental/agreements/{id}/return
GET/POST   /api/v1/rental/agreements/{id}/damage
POST       /api/v1/rental/agreements/{id}/extend

# Limits & cases
GET        /api/v1/rental/agreements/{id}/breaches
POST       /api/v1/rental/agreements/{id}/stolen
POST       /api/v1/rental/stolen/{id}/resolve

# Billing
GET        /api/v1/rental/agreements/{id}/charges
POST       /api/v1/rental/agreements/{id}/charges/recompute
GET        /api/v1/rental/reports/utilization

# Immobilize (shared)
POST       /api/v1/immobilize/requests
POST       /api/v1/immobilize/requests/{id}/approve|reject|restore
GET        /api/v1/immobilize/requests/{id}
```

### 4.4 Rental events

| Type | When | Consumers |
|------|------|-----------|
| `rental.agreement_activated` | activate / checkout | notifications |
| `rental.checked_out` | checkout | analytics later |
| `rental.returned` | return | usage recompute |
| `rental.overdue` | overdue worker | alerts, notifications |
| `rental.mileage_exceeded` | limits worker | alerts, charges |
| `rental.geofence_violated` | geofence + rental consumer | alerts, optional immobilize policy |
| `rental.region_violated` | region evaluator | alerts |
| `rental.stolen_declared` | stolen API | notifications, immobilize suggest |
| `rental.damage_reported` | damage create | notifications |

**Workers:**

1. **`rental-overdue`** — poll active agreements past `end_at` + grace → emit `rental.overdue` / alert  
2. **`rental-limits`** — consume `trip.ended`, `geofence.exited`, `position.received` (throttled) for active agreements → breaches  
3. **`immobilize`** — consume approve → Traccar → ack/fail  

### 4.5 Alert types (new)

`rental_overdue`, `rental_mileage_exceeded`, `rental_geofence_limit`, `rental_region_limit`, `rental_stolen`, `immobilize_failed`.

### 4.6 Web (ostoul-web)

| Nav group | Items |
|-----------|-------|
| **Rental** (new) | Customers, Rate plans, Agreements, Availability, Overdue board, Stolen cases, Utilization |

Screens: agreement detail (timeline + map snippet + breaches + charges), checkout/return wizards, damage FormSpec + uploads, immobilize confirm modal (speed gate messaging).

### 4.7 Customer attribution

For any alert/trip/position in `[checkout_at, return_at]` on the agreement’s `vehicle_id`, UI and APIs expose `rentalAgreementId` + `customerId` (join, not rewrite telemetry).

**Shipped:** read-time join via `FindAttributionByVehicle(s)`; enrich on alerts/trips/positions (+ streams + overview recent-alerts); ostoul-web surfaces customer on alerts drawer, trips, map when present.

### 4.8 Rental acceptance criteria

- [x] Create customer + rate plan + agreement; reserve vehicle blocks calendar conflict *(create path in trust tests; reserve conflict covered by R1 service)*
- [ ] Checkout → active; return → returned with odo/fuel/photos; damage attached *(R2 shipped; no dedicated HTTP smoke in closeout)*
- [x] Mileage cap breach from trip distance creates breach + alert *(worker unit test)*
- [x] Exit allowed geofence creates breach + alert *(worker unit test)*
- [x] Past end_at → overdue alert within cron interval *(OverdueWorker unit test)*
- [x] Stolen case + optional immobilize request; moving vehicle rejected  
- [x] Charges recompute: base + excess km + overtime + damage lines (R4; drafts/CSV only — D8)
- [x] Cross-tenant IDs 404; Viewer cannot mutate; actions audited  
- [x] Assessment **Vehicle rental** → at least PARTIAL after R1–R2, MOSTLY after R3–R5  

---

## 5. Vertical B — School / passenger transport

**Canonical mobile contract:** [features/school-mobile-apps.md](features/school-mobile-apps.md)  
**Apps:** Driver + Parent native apps live in **other repositories**; Ostoul prepares APIs, auth, ingest, push, and admin.

### 5.1 Domain model

```mermaid
erDiagram
  school_students ||--o{ school_guardian_links : has
  school_guardians ||--o{ school_guardian_links : guardians
  school_guardians ||--o{ school_guardian_sessions : auth
  school_routes ||--o{ school_stops : ordered
  school_routes ||--o{ school_route_assignments : daily
  vehicles ||--o{ school_route_assignments : vehicle
  drivers ||--o{ school_route_assignments : driver
  school_stops ||--o{ school_stop_passengers : lists
  school_students ||--o{ school_stop_passengers : rides
  school_route_assignments ||--o{ school_runs : materializes
  school_runs ||--o{ school_attendance : records
  school_students ||--o{ school_attendance : student
  school_stops ||--o{ geofences : optional_link
  vehicles ||--o| devices : tracker_or_virtual_phone
  school_guardians ||--o{ mobile_push_tokens : parent_push
  drivers ||--o{ mobile_push_tokens : driver_push
```

**Tables (sketch):**

| Table | Purpose |
|-------|---------|
| `school_students` | Identity, class/grade, medical notes (restricted), home/stop link, status |
| `school_guardians` | Contacts, notification prefs |
| `school_guardian_links` | student ↔ guardian + relationship |
| `school_guardian_auth_challenges` | OTP / magic-link challenges |
| `school_routes` | Named routes, calendar / term meta |
| `school_stops` | Ordered stops, lat/lng or site_id, window, geofence_id, radius |
| `school_stop_passengers` | Students expected at stop |
| `school_route_assignments` | vehicle + driver + route + effective dates |
| `school_calendar_exceptions` | Holidays / alt routes |
| `school_runs` | Instantiated run day (`scheduled` → `in_progress` → `completed`) |
| `school_attendance` | boarded / alighted / absent / no_show + source (`geo`\|`driver_app`\|`admin`) |
| `school_tenant_settings` | `position_source` (`tracker`\|`phone`\|`hybrid`), precision, medical-share, auto-board |
| `school_privacy_policies` | Retention, guardian scopes |
| `mobile_push_tokens` | FCM/APNs for `school_driver` / `school_parent` |
| `devices` (extend) | `kind=mobile_driver` virtual device per phone-tracked vehicle |

### 5.2 Waves

| Wave | ID | Scope | Effort* | Depends |
|------|----|-------|---------|---------|
| **S1** | Registry | Students, guardians, routes, stops, assignments, CSV import, tenant settings | L | branches optional |
| **S2** | Run day + attendance APIs | Materialize runs; **driver** board/attendance/SOS APIs (web ops console optional) | L | S1 |
| **S2b** | Mobile platform | Refresh tokens, guardian magic-link auth, push token store (no-op OK), OpenAPI tags | M | S2 |
| **S3** | Parent live + attendance APIs | Parent JWT APIs: live location, ETA/distance, attendance history, prefs | L | S2b, vehicle_current_state |
| **S3b** | Phone GPS ingest | Driver `POST …/positions` → `ingestion.Pipeline`; virtual devices; hybrid policy | L | S2, Pipeline |
| **S4** | Safety workers | Route deviation, arrival_imminent, missed pickup, privacy tests | L | S2, S3b |
| **S5** | Calendar + reports + admin polish | Exceptions, reports, deep-link invites, per-vehicle position-source polish | M | S3–S4 |
| **S6** | Map-based routes/stops | Replace FormSpec lat/lng stop create with dedicated **School Routes** map view (D11) — **done** | M | S1 |

\*XS–XL combined api+web. Native app UI effort is **outside** these estimates (separate projects).

**External app parallel track:** Once **S2 + S2b** land on staging, Driver app can start. Once **S3** lands, Parent app can start. **S3b** unblocks phone-only fleets.

### 5.3 Clients

| Client | Repo | Ostoul delivers |
|--------|------|-----------------|
| **ostoul-web** | this monorepo | Admin: registry, assignments, today’s runs monitor, settings, invites |
| **School Driver app** | external | APIs under `/api/v1/school/driver/*` + phone positions + push |
| **School Parent app** | external | APIs under `/api/v1/school/parent/*` + push; optional SMS web link fallback |

ostoul-web is **not** the driver/parent product UX — only ops/admin (and optional read-only run monitor).

### 5.4 Admin / registry APIs

```
GET/POST   /api/v1/school/students
GET/PATCH  /api/v1/school/students/{id}
GET/POST   /api/v1/school/guardians
GET/PATCH  /api/v1/school/guardians/{id}
POST       /api/v1/school/students/{id}/guardians
POST       /api/v1/school/guardians/{id}/invite   # SMS/email deep link for Parent app
GET/POST   /api/v1/school/routes
GET/PATCH  /api/v1/school/routes/{id}
GET/POST   /api/v1/school/routes/{id}/stops
PUT        /api/v1/school/routes/{id}/stops/reorder
PUT        /api/v1/school/stops/{id}/passengers
GET/POST   /api/v1/school/assignments
POST       /api/v1/school/import/{entity}
POST       /api/v1/school/runs/materialize
GET        /api/v1/school/runs?date=
GET/PATCH  /api/v1/school/runs/{id}
GET/PATCH  /api/v1/school/settings                 # position_source, privacy defaults
GET        /api/v1/school/reports/attendance
GET        /api/v1/school/reports/on-time
```

### 5.5 Driver mobile APIs (ostoul must ship)

Full contract: [school-mobile-apps.md](features/school-mobile-apps.md) § Driver.

```
GET    /api/v1/school/driver/me
GET    /api/v1/school/driver/runs/today
GET    /api/v1/school/driver/runs/{id}
GET    /api/v1/school/driver/runs/{id}/board
POST   /api/v1/school/driver/runs/{id}/start|complete
POST   /api/v1/school/driver/runs/{id}/stops/{stopId}/arrive|depart
POST   /api/v1/school/driver/runs/{id}/attendance
POST   /api/v1/school/driver/runs/{id}/attendance/batch
POST   /api/v1/school/driver/runs/{id}/sos
POST   /api/v1/school/driver/runs/{id}/positions    # phone GPS → Pipeline
POST   /api/v1/school/driver/push-tokens
DELETE /api/v1/school/driver/push-tokens/{id}
```

**Driver app features (implemented by external team, backed by above):**

- Map of today’s route + stop pins + passenger list per stop  
- Confirm arrive/depart; confirm student board / alight / absent  
- SOS button  
- Background/foreground location upload when `positionSource` is `phone` or `hybrid`  
- Offline queue for attendance + positions (idempotency keys)  
- Push: run starting, missed pickup, ops messages  

### 5.6 Parent mobile APIs (ostoul must ship)

```
POST   /api/v1/school/parent/auth/magic-link/request
POST   /api/v1/school/parent/auth/magic-link/verify
POST   /api/v1/auth/refresh                         # shared refresh (new platform)
GET    /api/v1/school/parent/me
GET    /api/v1/school/parent/students
GET    /api/v1/school/parent/students/{id}/today
GET    /api/v1/school/parent/students/{id}/live      # v1 primary (poll)
GET    /api/v1/school/parent/students/{id}/live/stream   # follow-up SSE
GET    /api/v1/school/parent/students/{id}/attendance
PATCH  /api/v1/school/parent/me/preferences
POST   /api/v1/school/parent/push-tokens
DELETE /api/v1/school/parent/push-tokens/{id}
```

**Parent app features (external):**

- Live bus marker + distance/ETA to **their** stop or home address  
- Today’s status + attendance history  
- Notification preferences; push for arrival / boarded / missed pickup  
- Multi-child switcher (linked students only)  

Optional fallback: tokenized HTTPS parent links — **shipped** as `school_share_links` (not job `tracking_links`). SMS delivery of the URL remains optional.

### 5.7 Phone GPS vs hardware trackers

```mermaid
flowchart TD
  CFG[school_tenant_settings.position_source]
  CFG -->|tracker| HW[Traccar → Pipeline]
  CFG -->|phone| PH[Driver app POST positions → Pipeline]
  CFG -->|hybrid| BOTH[Both → Pipeline]
  BOTH --> PREF[Prefer fresher tracker fix within N seconds]
  HW --> PIPE[ingestion.Pipeline]
  PH --> PIPE
  PREF --> PIPE
  PIPE --> POS[positions + outbox position.received]
  POS --> W[trips / geofences / school workers / live APIs]
```

| Policy | Behavior |
|--------|----------|
| `tracker` | Reject driver position POSTs; require mapped hardware device |
| `phone` | Allow driver positions; auto virtual `devices.kind=mobile_driver` |
| `hybrid` | Allow both; demote stale phone if tracker fresher |

Phone points use the **same** `position.received` event — school deviation/arrival workers do not care about source.

**Ingest adapter rules (lock before S3b coding):**

1. Handler builds `telemetry.Position` and calls `ingestion.Pipeline.HandlePositions` — same as Traccar bridge.
2. **Idempotency:** request `idempotencyKey` → `Position.ID = "pos_" + hex(sha256(tenantID + "|" + key))[:22]` (or equivalent stable scheme). Empty ID today causes Pipeline to mint `ids.New("pos")`, which breaks offline retry.
3. **Envelope producer:** Pipeline currently hardcodes `Producer: "ingestion"`. Keep that; set `Attributes["source"]="mobile_driver"` and `Attributes["runId"]=…` for diagnostics. Do **not** require a Pipeline producer-string change for MVP.
4. **Virtual device:** add nullable `devices.kind` (`hardware` default, `mobile_driver`). Synthetic unique IMEI: `MOBILE-{vehicleId}` (fits UNIQUE `(tenant_id, imei)`). Skip `device_mappings` / Traccar EnsureDevice.
5. **VCS:** relies on existing ingest dual-write (`AfterPositionsTx`) — no separate write.
6. **Granularity:** `position_source` on `school_tenant_settings`; optional per-vehicle override column later — tenant-level is enough for S3b.

### 5.8 School events

| Type | When | Consumers |
|------|------|-----------|
| `school.run_started` | start run (driver app / admin) | push to ops; driver confirm |
| `school.run_completed` | complete | reports |
| `school.stop_arrived` | geofence or driver arrive | attendance assist |
| `school.stop_departed` | geofence or driver depart | missed-pickup check |
| `school.student_boarded` | attendance board | parent push (opt-in) |
| `school.student_alighted` | attendance alight | parent push |
| `school.missed_pickup` | depart w/ expected not boarded | parent + driver + ops |
| `school.arrival_imminent` | ETA / distance worker | parent push |
| `school.route_deviated` | corridor / skip-stop | alerts, ops, policy parent |
| `school.sos` | driver SOS | alerts, high-sev push |

**Workers:** `school-boarding`, `school-deviation`, `school-arrival`, notifications **+ push** channel.

### 5.9 Alert types (new)

`school_route_deviation`, `school_sos`, `school_missed_pickup`, `school_run_late` (optional).

### 5.10 Web (ostoul-web) — admin only

| Nav group | Items |
|-----------|-------|
| **School** | Students, Guardians, **Routes (map)**, Assignments, Today’s runs, Settings (position source), Privacy, Reports, App invites, **Calendar** |

No requirement to build a full driver/parent PWA — native apps own those surfaces.

#### 5.10a S6 — Map-based routes & stops (D11) — **done**

**Shipped:** ostoul-web `SchoolRoutesView` (sites/geofences layout) + API `GET/PATCH/DELETE /school/stops/{id}`.

| Action | Behavior |
|--------|----------|
| Open **Routes** | Split view: route list + map showing selected route’s ordered stop pins |
| Create route | Name/direction FormSpec — no geometry yet |
| Add stop | Click map → pin draft → name / window / radius form (coords from click; **no lat/lng fields**) |
| Edit stop | Select pin → side panel; relocate on map; passengers via student multi-picker |
| Reorder | Move up/down → `PUT …/stops/reorder` |
| Delete stop | Confirmed delete; **409** if referenced by runs/attendance |

**Rules:** Stop coords from map only in admin UI; jobs keep `MapStopsField`.

### 5.11 Privacy controls

- Medical notes: Admin-only by default; never on parent live API; driver only if policy allows  
- Guardian JWT scoped to linked students; 404 otherwise  
- Live location snapped to `precisionM`  
- Erase/export hooks for student/guardian (GDPR)  
- Audit PII access; contract tests that parent payloads cannot contain other student ids  

### 5.12 Platform prep checklist (blocking for external apps)

- [x] OpenAPI tags `SchoolDriver` / `SchoolParent` published; staging env for app teams  
- [x] `POST /auth/refresh` (or school-specific refresh) shipped  
- [x] Guardian OTP + invite deep links *(email magic-link; SMS OTP later)*  
- [x] Driver run board + attendance + SOS *(S2)*  
- [x] Parent live + attendance history *(poll + SSE `/live/stream`)*  
- [x] Phone GPS → Pipeline + virtual device *(S3b; **60 req/min** per tenant:driver:run)*  
- [x] `mobile_push_tokens` + FCM/APNs config in deploy docs *(store shipped; provider no-op OK)*  
- [x] Golden JSON fixtures / contract tests for board + live  
- [x] CORS not required for native apps; document required headers (`Authorization`, `X-Ostoul-App`)  
- [x] Rate limits documented for positions + OTP  
- [x] `school_share_links` public live fallback (parent without app)  
- [x] GDPR `student:{id}` / `guardian:{id}` export + erase

### 5.13 School acceptance criteria

- [ ] Import/create students + guardians + route with ordered stops and passenger lists  
- [ ] Assign vehicle/driver; materialize today’s runs  
- [ ] **Driver API:** start run, board/alight, SOS; board payload includes stop coordinates  
- [x] **Phone mode:** driver positions update `vehicle_current_state` and emit `position.received` *(S3b trust + Pipeline dual-write)*  
- [x] **Tracker mode:** driver position POST returns 409 *(S3b trust)*  
- [ ] **Parent API:** live distance/ETA for linked child only; attendance history works *(S3 shipped; e2e against staging TBD)*  
- [x] Parent payload fuzz test: no other student identifiers  
- [x] Arrival / boarded / missed-pickup can reach push token (or no-op provider in dev)  
- [x] Deviation + SOS alerts fire  
- [x] Cross-tenant 404; privacy policy enforced; audited  
- [ ] Assessment **School / passenger** → PARTIAL after S1–S2b, MOSTLY after S3–S4 + app integration QA  

---
## 6. Recommended delivery order

Both verticals are large (**L× many waves**). Suggested sequencing to reduce risk:

```mermaid
gantt
  title O12 dual vertical delivery
  dateFormat  YYYY-MM-DD
  axisFormat  %b %d

  section Foundation
  Feature docs + entitlements     :f1, 2026-08-11, 5d
  Immobilize scaffold R0          :f2, after f1, 10d

  section Rental
  R1 Registry                     :r1, after f1, 14d
  R2 Checkout return damage       :r2, after r1, 10d
  R3 Limits workers               :r3, after r2, 14d
  R4 Usage billing                :r4, after r3, 10d
  R5 Stolen + immobilize live     :r5, after f2 r3, 14d

  section School
  S1 Registry                     :s1, after f1, 14d
  S2 Driver run APIs              :s2, after s1, 14d
  S2b Mobile auth + push          :s2b, after s2, 10d
  S3 Parent live APIs             :s3, after s2b, 12d
  S3b Phone GPS ingest            :s3b, after s2, 12d
  S4 Deviation SOS privacy        :s4, after s3b, 14d
  S5 Calendar reports admin       :s5, after s3 s4, 10d
```

**Parallelism:** After foundation docs/entitlements, **R1 and S1 can run in parallel** (separate packages). Immobilize live (R5) should not block school. Prefer **one vertical to MOSTLY** before polishing the second if headcount is limited — commercial choice: rental sells hardware+ops packages; school sells passenger trust.

**Mobile apps:** Driver app starts against staging after **S2+S2b**; Parent app after **S3**; phone-only pilots need **S3b**.

**Default recommendation if sequential:** **Rental R1→R3 first** (clearer monetization with Field Ops), then School S1→S4, then R4/R5 and S5.

---

## 7. Implementation rules

1. **Feature doc first** per vertical (+ immobilize + school mobile) from [templates/FEATURE.md](templates/FEATURE.md); list **Event changes** explicitly.  
2. **Update** [events.md](events.md), `internal/eventbus`, alert type enums, notification templates together in the same PR as the producer.  
3. **Do not** rewrite position/trip history for attribution — join by time window.  
4. **Immobilize:** speed check is non-negotiable; add integration test that moving vehicle returns 409.  
5. **School parent APIs:** automated test that live/today JSON never contains other student ids/names.  
6. **Phone GPS** must enter via `ingestion.Pipeline` only — no direct `vehicle_current_state` hack that skips trips/geofences.  
7. **Workers:** new consumers in `cmd/worker` with `processed_events` idempotency; prefer vehicleId partition key.  
8. **School domain ≠ dispatch jobs** — separate packages; do not overload `jobs` for bus runs.  
9. **Web is not optional:** every rental/school/immobilize wave’s definition of done includes the matching **ostoul-web** admin screens (nav + list + FormSpec create/edit + entitlement gate + en/fr/ar). Do **not** mark a wave `done` on API-only. Native Driver/Parent apps stay in external repos; ostoul-web is admin/ops only.  
10. **i18n** en/fr/ar for admin + push/email copy templates.  
11. Register routes in [api/implemented.md](api/implemented.md) + OpenAPI when shipped; keep [school-mobile-apps.md](features/school-mobile-apps.md) in sync for external teams.  
12. **Mobile auth:** ship refresh tokens before asking app teams for production builds.

### Wave definition of done (api + web)

| Wave | API | ostoul-web (required same wave) |
|------|-----|----------------------------------|
| R1 | customers, rate plans, agreements, availability | Rental nav: Customers, Rate plans, Agreements, Availability |
| R2 | checkout, return, extend, damage | Agreement actions FormSpec (checkout/return/extend/damage) |
| R3 | limits + overdue workers | Overdue board + breach surfaces on agreement |
| R4 | usage charges / utilization | Utilization + charges on agreement |
| R5 / R0 | immobilize + stolen | Stolen cases + immobilize confirm modal |
| S1 | school registry | School nav: Students, Guardians, Routes, Assignments |
| S2–S5 | runs / mobile / safety | Admin run monitor, settings, invites, reports (S5 polish OK for some) |
| S6 | map routes/stops (D11) | Dedicated Routes map view; click-to-place stops; no lat/lng typing; reorder + passengers on selection |

---

## 8. Testing matrix

| Layer | Rental | School | Shared |
|-------|--------|--------|--------|
| Unit | status machines, charge math | stop order, attendance rules | immobilize policy |
| Isolation | all new IDs | all new IDs + guardian scope | — |
| Worker | overdue, limits | boarding, deviation, arrival | immobilize ack |
| API e2e | checkout→breach→return | driver board→parent live | approve immobilize |
| Ingest | — | phone positions → Pipeline | — |
| Safety | — | PII leak tests on parent APIs | moving-vehicle immobilize rejected |
| Contract | — | OpenAPI fixtures for mobile | — |
| Web | Playwright optional | Admin school flows | confirm modal |

---

## 9. Tracking checklist

| ID | Status | Feature doc | Notes |
|----|--------|-------------|-------|
| F-docs | done | vehicle-rental.md, school-transport.md, remote-immobilization.md, school-mobile-apps.md | Approved 2026-08-11 |
| F-entitlements | done | — | `rental`, `school_transport` (Pro+); `immobilize` (Enterprise) in `PlanEntitlements` |
| P-mobile | done | school-mobile-apps.md | Shipped with S2b (refresh + guardian magic-link + push store) |
| R0 Immobilize scaffold | done | remote-immobilization.md | Safety rules + API stub + web confirm modal; live Traccar = R5 |
| R1 Registry | done | vehicle-rental.md | API + ostoul-web Customers / Rate plans / Agreements / Availability |
| R2 Checkout/return/damage | done | vehicle-rental.md | Events + agreement action FormSpec (checkout/return/extend/damage) |
| R3 Limits + events | done | vehicle-rental.md | Workers + breaches + Overdue board; events `rental.overdue` / mileage / geofence / region |
| R4 Usage billing | done | vehicle-rental.md | Charge drafts + utilization report (CSV); web Utilization + charges on agreement |
| R5 Stolen + immobilize live | done | remote-immobilization.md | Stolen cases + live Traccar engineStop/engineResume; web Stolen + immobilize confirm |
| S1 Registry | done | school-transport.md | API + ostoul-web Students / Guardians / Routes / Assignments; settings API; seed linked |
| S2 Driver run APIs | done | school-mobile-apps.md | Materialize + admin runs + driver board/attendance/SOS; ostoul-web Today’s runs; seed `seed_srn_1` |
| S2b Mobile auth + push | done | school-mobile-apps.md | Refresh + guardian magic-link + push tokens; ostoul-web App invites; OpenAPI SchoolParent |
| S3 Parent live APIs | done | school-mobile-apps.md | Parent me/students/today/live/attendance/prefs; admin run board; poll live (D9); seed `seed_sat_1` |
| S3b Phone GPS ingest | done | school-mobile-apps.md | Pipeline adapter; virtual devices; ostoul-web Transport settings + run source badge |
| S4 Deviation + SOS + privacy | done | school-transport.md | Workers boarding/deviation/arrival; alerts + Safety board; settings corridor/arrival; privacy tests |
| S5 Calendar + reports + admin | done | school-transport.md | Calendar exceptions + materialize respect; attendance/on-time reports; invite URL/deep-link; per-vehicle `schoolPositionSource`; ostoul-web Calendar + Reports |
| S6 Map-based routes/stops | done | school-transport.md | D11: Routes map view; click-to-place stops; PATCH/DELETE stop APIs; no lat/lng typing |

Update: `planned` → `doing` → `done`.

---

## 10. Relationship to other plans

```text
ops-crud-commercial-expansion (O1–O11)  →  done; event-free ops package
o12-verticals-implementation-plan (this) →  full rental + school including events + mobile API prep
features/school-mobile-apps.md          →  driver/parent contract for external app repos
event/sensor roadmap                    →  cold-chain, video, fuel L3, route opt
go-live / trust                         →  billing/legal orthogonal; refresh tokens shared need
```

O12 in [ops-crud-commercial-expansion.md](ops-crud-commercial-expansion.md) remains the **optional registry stub** reference; **this document is the source of truth for full dual-vertical delivery**.

---

## 11. Open questions

Defaults in **§ Readiness (locked defaults D1–D11)** are binding for implementation unless revisited.

Still optional later:

1. Deep-link / universal-link domain ownership for Parent invite (ops/DNS).  
2. When to add SMS OTP after email magic-link.  
3. Real FCM/APNs push provider (store + no-op sender shipped; SMS delivery of share URLs optional).  
4. Immobilize two-person approval required vs optional per tenant.  

Shipped since S5 follow-up: parent SSE, `school_share_links`, GDPR student/guardian subjects, board/live goldens, phone GPS rate limits.