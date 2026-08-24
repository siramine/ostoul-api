# Ostoul Roadmap

Living backlog for **ostoul-api** + **ostoul-web**.

- **This file** owns **iteration status** (I0–I15 tags, deferred list, post-I15 track index). Update in place as work lands.
- **Forward product priority** (what to build next vs competitors) lives in **[competitive-implementation-plan.md](competitive-implementation-plan.md)** — not here alone.
- **Doc index (start here):** [README.md](README.md)

When executing a COMP-* item from the competitive plan: spec in `docs/features/`, ship code, update [api/implemented.md](api/implemented.md); add or edit a row here only if you are tracking a new named iteration or changing deferred scope.

Related: [architecture](architecture.md) · [events](events.md) · [features/](features/) · [openapi](openapi.yaml) · [implementation-plan](implementation-plan.md) · [go-live plan](go-live-plan.md) · [go-live feature gaps](go-live-feature-gaps.md) · **[competitive implementation plan](competitive-implementation-plan.md)** · [docs index](README.md) · **[ops CRUD expansion](ops-crud-commercial-expansion.md)** · **[incomplete-present closure](incomplete-present-closure-plan.md)** · **[UI enhancement](ui-enhancement-plan.md)** · **[mobile four apps](mobile-four-apps-implementation-plan.md)** · web `src/lib/api/client.ts`

## How to use

- Tags: `todo` | `doing` | `done` | `stub` (looks done in UI/API but no real side effect).
- Large work gets a `docs/features/<name>.md` before or with the PR.
- Do not claim an iteration complete until its **Exit** line is true.
- Reorder iterations only by editing this file intentionally.
- No week estimates — iterations are outcome-scoped.

## Baseline (today)

Core path runs: JWT login (+ SSO discover/start/callback, Enterprise `sso` gated), plan entitlements (`GET /billing/subscription`), Stripe Checkout/Portal when configured (or admin `PATCH /billing/plan`), GDPR export artifacts downloadable, Postgres fleets/vehicles/devices/positions, Traccar webhook → outbox → Kafka → trip/geofence/overspeed/presence/analytics/notifications workers, broad catalog CRUD, web ops screens on live API. Live map uses SSE positions (LISTEN/NOTIFY wake, I15) with poll fallback; History API deep links for vehicle/trip/alert/view. Device configure/reboot hit Traccar when token set. Geofence map draw/edit + enter/exit alerts. Outbound webhooks deliver HTTP + delivery log; API keys authenticate via `X-Api-Key`; exports render downloadable CSV/JSON; OTA campaign device lists and firmware ack lifecycle are real (Traccar custom + commandResult / timeout). In-app notification center + fan-out from overspeed/geofence/trip/alert events; audit log writes on mutating admin/fleet actions; typed alert rules (`overspeed`, `idle_timeout`, `harsh_braking`, `offline`); analytics daily rollups. RBAC on handlers (Viewer 403 on mutations); Redis removed from compose; DLQ list/replay/discard CLI + Admin API; `/metrics` + request trace ids; ADR-0008 keeps positions on Postgres; GDPR worker drives requests to completed/held with storage artifacts; Keycloak optional via compose profile `oidc` (ADR-0009); SCIM Users + JIT + JWT denylist (I13). Seed logins (password `password`): `dispatcher@…` / `viewer@…` / `admin@atlas-transport.ma`. Remaining scale stubs: SSE/WS poll-based (no true multiplex). **Forward work:** [competitive-implementation-plan.md](competitive-implementation-plan.md) (I9–I15 closed in [implementation-plan.md](implementation-plan.md)).

## Workstreams

| ID | Aspect |
|----|--------|
| A | Contracts & docs — OpenAPI ↔ handlers, feature registry, data-model docs |
| B | Auth & identity — login UI, session, OIDC/SSO, org_users ↔ users |
| C | Tenancy & RBAC — roles enforced, `X-Org-Id`, break-glass later |
| D | Fleet core — enrichment, fleets UI, driver assign, assets/classes |
| E | Devices & Traccar — real commands, online/offline consumers |
| F | Telemetry & realtime — SSE/WS, history query, Redis use-or-remove |
| G | Trips — distance, route/events/series, web playback |
| H | Alerts — rules DSL, enrichment, notification fan-out |
| I | Geofences — map draw/edit, enter/exit → alerts/webhooks |
| J | Integrations — webhook delivery, API-key auth, export download |
| K | Catalog depth — OTA push, maintenance, compliance, sites |
| L | Product domains — notifications, analytics, dispatch, billing |
| M | Platform — DLQ replay, observability, Timescale (later) |
| N | Quality — CI both repos, tests, lint, Traccar boundary check |
| O | Web shell — routing/deep links, filters/pagination, drop prototype residue |

## Iterations

```mermaid
flowchart LR
  I0[I0 Truth] --> I1[I1 AuthShell]
  I1 --> I2[I2 LiveOps]
  I2 --> I3[I3 TripAlert]
  I3 --> I4[I4 DeviceInteg]
  I4 --> I5[I5 AdminReal]
  I5 --> I6[I6 AnalyticsNotify]
  I6 --> I7[I7 ScaleHard]
  I7 --> I8[I8 Commercial]
  I8 --> I9[I9 TruthFresh]
  I9 --> I10[I10 OpsPolish]
  I9 --> I11[I11 NotifyOut]
  I10 --> I12[I12 OTAReal]
  I11 --> I12
  I9 --> I13[I13 IdentityEnt]
  I13 --> I14[I14 CommercialFull]
  I12 --> I15[I15 ScaleRealtime]
  I14 --> I15
```

Post-I8 step-by-step plan: [implementation-plan.md](implementation-plan.md) (P0 commit baseline → I9–I15).
### I0 — Truth `done`

**Goal:** Docs and contracts match reality; stubs labeled; CI skeleton.

- **A** Sync `docs/openapi.yaml` ↔ handlers; refresh `docs/api/implemented.md`
- **A** Fix stale feature / data-model docs still describing memory/stub scopes
- **A/J/K** Inventory and tag `stub`: exports, SSO test/sync, OTA push, webhooks delivery, OIDC
- **O** Quarantine or delete unused web mock datasets (`catalog.ts` seed arrays, etc.)
- **N** CI: api `test` + lint + `check-boundaries`; web `tsc` + build

**Exit:** OpenAPI and `implemented.md` match registered routes; every stub tagged; CI green on both repos.

### I1 — AuthShell `done`

**Goal:** Real login; no hardcoded credentials in the web client.

- **B** Login page; remove auto-login with seed password
- **B** Session: token storage, `/auth/me` bootstrap, logout clears state
- **B** Link `org_users` ↔ auth `users` (single identity model)
- **C** Surface role from `/auth/me` in UI (gating deferred to I7)
- **N** Auth unit/integration smoke tests

**Exit:** Fresh browser requires credentials; seed user still works via form.

### I2 — LiveOps `done`

**Goal:** Shareable URLs and live ops without prototype badges.

- **O** URL routing / deep links (vehicle, trip, alert, view IDs)
- **O** Map group/time filters; live nav badges from API counts
- **O** List pagination / pageSize (stop fixed `page=1` only)
- **F** SSE or WS positions (+ poll fallback); wire map/overview
- **D** Vehicle field enrichment path (city/odo/fuel when API provides)

**Exit:** Deep link opens correct entity; positions update without full page refresh beyond stream/poll.

### I3 — TripAlert `done`

**Goal:** Trips and alerts are telemetry-backed, not synthetic UI.

- **G** APIs: `trips/{id}/route`, `/events`, `/series`; worker accumulates distance
- **G** Web trip playback from API breadcrumbs (remove hardcoded SVG route)
- **H** Alert enrichment (driver/city/vehicle join); honest timelines
- **L** Overview chart endpoints already in OpenAPI (`status-distribution`, `distance-trend`, `active-trips`, `recent-alerts`)
- **O** Drop remaining trip/alert prototype fillers in mappers

**Exit:** Trip detail replays GPS from API; overview charts use live endpoints.

Feature notes: [trip-alert](features/trip-alert.md).

### I4 — DeviceInteg `done`

**Goal:** Device control and geofences behave for real ingest.

- **E** Traccar configure/reboot when API token set; fail clearly when not
- **E** Consumers for `device.online` / `device.offline` ([events](events.md))
- **I** Geofence draw/edit on map; PATCH geometry
- **I** Enter/exit events → alerts (and webhook hooks for I5)
- **D** Driver ↔ vehicle assign end-to-end in UI + API

**Exit:** Reboot/configure hit Traccar (or explicit error); geofence polygon editable on map.

Feature notes: [device-integ](features/device-integ.md).

### I5 — AdminReal `done`

**Goal:** Integration surfaces stop being no-ops.

- **J** Outbound webhook delivery worker + `webhooks/{id}/deliveries`
- **J** API-key authentication path for machine clients
- **J** Export job storage + download URL; web download UX
- **K** OTA campaign device list API; push remains `stub` until device protocol ready — UI shows honest status
- **A** OpenAPI marks remaining stubs explicitly

**Exit:** Webhook delivery logged; export downloads a file; API key can call a protected route.

Feature notes: [admin-real](features/admin-real.md).

### I6 — AnalyticsNotify `done`

**Goal:** Derived insight and outbound notify paths.

- **L** Analytics consumer on `position.received` / trip aggregates
- **L** Notification fan-out for alert / trip / geofence events (email or in-app first)
- **L** Web notification center (replace topbar stub count)
- **K** Audit log writes on mutating admin/fleet actions
- **H** Alert rules beyond single overspeed heuristic (basic DSL or typed rules)

**Exit:** Creating an overspeed alert can notify; audit shows recent mutations.

Feature notes: [analytics-notify](features/analytics-notify.md).

### I7 — ScaleHard `done`

**Goal:** Production hardening without new product surface area.

- **C** RBAC enforcement on handlers; UI hides unauthorized actions
- **F/M** Redis: use (sessions/cache) or remove from compose + config
- **M** DLQ replay/discard tooling (`event_dlq`)
- **M** Metrics + traces on api/ingest/worker
- **M** ADR: Timescale vs Postgres for position history
- **N** Expand integration tests for ingest → worker path

**Exit:** Unauthorized role gets 403; Redis decision shipped; DLQ has operator path.

Feature notes: [scale-hard](features/scale-hard.md).

### I8 — Commercial `done`

**Goal:** SaaS commercial and enterprise identity edges.

- **L** Billing/subscriptions skeleton (plans, tenant entitlement checks)
- **L** Dispatch jobs domain — see **O1–O6** below (jobs shipped as ops stream)
- **B** OIDC production-ready **or** Keycloak in compose (ADR)
- **B/K** SSO connection flows that affect login (not CRUD-only)
- **K** GDPR export/erase worker behind requests table

**Exit:** Tenant can be gated by plan flag; GDPR request reaches a terminal state via worker.

Feature notes: [commercial](features/commercial.md) · [jwt-oidc-auth](features/jwt-oidc-auth.md) · ADR-[0009](adr/0009-keycloak-oidc-compose.md).

### O0 — Ops contracts `done`

**Goal:** Specs, events, migration skeleton for daily logistics.

- Feature docs: dispatch-jobs, job-stops-eta, proof-of-delivery, ops-exception-board, dvir-checklists, dispatch-gates, fuel-logs
- Events catalog + `000020_dispatch_jobs.sql`

**Exit:** Migration applies; OpenAPI Dispatch tag present.

### O1 — Dispatch jobs MVP `done`

**Goal:** Create/assign/progress jobs; Driver My Jobs (default landing + narrowed nav).

### O2 — Stops & ETA `done`

**Goal:** Multi-stop plans; ETA worker; late notifications; auto-arrive **suggest** (default).

### O3 — Proof of delivery `done`

**Goal:** Multipart POD (photo/signature/geo); delivery stops require evidence; web pad + gallery.

### O4 — Exceptions & messaging `done`

**Goal:** `/ops/exceptions` work queue; Inbox + job-linked driver messages (`read_at`).

### O5 — Gates & DVIR `done`

**Goal:** schedule-service (gate fields), DVIR, CanAssign blockers; soft odometer-due warn at assign.

### O6 — Fuel / hitch / shifts `done`

**Goal:** Fuel logs + variance tip; trailer hitch/unhitch (clears job asset); soft shift warnings.

### P0 — Commit I8 baseline `done`

**Goal:** Commit untracked commercial/SSO/GDPR work; migrate `000023`; smoke Exit of I8.

Detail: [implementation-plan.md](implementation-plan.md#p0--commit--baseline-done).

**Exit:** I8 code committed on both repos; GDPR worker reaches terminal state in smoke.

### I9 — TruthFresh `done`

**Goal:** OpenAPI / `implemented.md` / architecture docs match handlers; stubs retagged honestly.

Detail: [implementation-plan.md](implementation-plan.md#i9--truthfresh-done).

**Exit:** Contracts and prose agree with code; every remaining stub tagged.

### I10 — OpsPolish `done`

**Goal:** Web holes on existing APIs — job deep links, webhook deliveries, DVIR templates, alert notes, `canAssign`, map fit.

Detail: [implementation-plan.md](implementation-plan.md#i10--opspolish-done).

**Exit:** `/jobs/:id` works; deliveries + DVIR templates + persisted alert notes in UI.

### I11 — NotifyOut `done`

**Goal:** Email (and SMS when configured) leave noop/`recorded`; wire `notifications.Sender`.

Detail: [implementation-plan.md](implementation-plan.md#i11--notifyout-done).

**Exit:** Overspeed can email a subscribed user when SMTP set; SMS sends or fails explicitly.

### I12 — OTAReal `done`

**Goal:** OTA device rows progress from real Traccar command feedback; remove push stub labels.

Detail: [implementation-plan.md](implementation-plan.md#i12--otareal-done).

**Exit:** Campaign start updates device status from command ack path; OpenAPI OTA not stub.

### I13 — IdentityEnt `done`

**Goal:** JIT SSO provision, SCIM Users, runtime feature flags, token denylist.

Detail: [implementation-plan.md](implementation-plan.md#i13--identityent-done).

**Exit:** SCIM-created user appears in org; flag gates a handler; logout denylists JWT.

### I14 — CommercialFull `done`

**Goal:** Billing provider (or admin plan path) + downloadable GDPR export artifacts.

Detail: [implementation-plan.md](implementation-plan.md#i14--commercialfull-done).

**Exit:** Plan change path works; GDPR `completed` yields downloadable file.

### I15 — ScaleRealtime `done`

**Goal:** Optional scale items from Deferred — true SSE/WS fan-out, Traccar backfill (Timescale / push / clients / break-glass remain Deferred).

Detail: [implementation-plan.md](implementation-plan.md#i15--scalerealtime-done).

**Exit:** LISTEN/NOTIFY wakes SSE/WS within ~1s; optional Traccar position backfill behind env.

## Go-live

Product iterations **I0–I15** are complete. Engineering/ops cutover (CI, seed purge, secrets, deploy, security, backups, smoke) is tracked in **[go-live-plan.md](go-live-plan.md)** — not as a product iteration. Tier-aware missing/weak inventory (primary bar: Tier **C — Public SaaS**) is in **[go-live-feature-gaps.md](go-live-feature-gaps.md)**.

## Post-I15 product tracks

| Track | Doc | Event engine? |
|-------|-----|---------------|
| Go-live / public SaaS trust | [go-live-plan.md](go-live-plan.md), [go-live-feature-gaps.md](go-live-feature-gaps.md) | No |
| **Competitive platform (forward)** | **[competitive-implementation-plan.md](competitive-implementation-plan.md)** | Mixed |
| **Ops / enterprise CRUD** (inventory, warranty, support, branches, maintenance depth) | **[ops-crud-commercial-expansion.md](ops-crud-commercial-expansion.md)** | **No — hard rule** |
| Sensor / scoring / verticals (immobilize, route opt, video) | [competitive-implementation-plan.md](competitive-implementation-plan.md) § deferrals | Yes / external |
| **O13 next verticals** (cold-chain, construction, waste, field-service) | **[o13-verticals-implementation-plan.md](o13-verticals-implementation-plan.md)** | **Yes** (events allowed) |
| **Web UX** (sidebar IA, phone nav, Overview/Jobs truth, driver chrome) | **[ui-enhancement-plan.md](ui-enhancement-plan.md)** | No |

## Next program (incomplete-but-present)

Close honesty / depth gaps that are already half-shipped (sessions web wiring, MFA, stream query JWT, driver scoring, compliance filing workflow, device signal map, fuel probes, alert rules + Web Push, ops PWA, trials, OTel, entitlement enforcement).

**Plan:** [incomplete-present-closure-plan.md](incomplete-present-closure-plan.md) (W1–W12).  
**Excluded from that plan:** rental Stripe charges, school mobile SMS/FCM, Sentry DSN, scale proof / VPS.

## Deferred

Until a later iteration pulls them in:

- Multi-cluster Kafka / schema registry
- Admin cross-tenant break-glass via silent tenant JWT impersonation (rejected — use [platform-control](features/platform-control.md) Phase 7 support sessions + scoped proxies)
- FCM/APNs push providers (**school / native**; org **Web Push** is in incomplete-present W8)
- Generated OpenAPI clients under `api/`

Scale path for 500@5s is documented in [scale-500](features/scale-500.md) (ADR-0013/0014/0015).
- Push provider matrix (FCM/APNs) — SMS in **I11**; native push still open
- Generated clients under `api/`
- i18n / full a11y audit → started in [UI enhancement U4–U5](ui-enhancement-plan.md) (not a full a11y certification)
- Partner public API versioning policy beyond `/api/v1`
- HOS/ELD, route optimization, dedicated reporting hub (new epics — not in I9–I15)
- Cold-chain / construction / waste / field-service → [O13 verticals plan](o13-verticals-implementation-plan.md); video/ADAS still deferred; driver scoring + fuel probes → [incomplete-present closure](incomplete-present-closure-plan.md)

## Tracking

| Workstream | Primary iterations |
|------------|-------------------|
| A | I0, I5, I9 |
| B | I1, I8, I13 |
| C | I1, I7, I13 |
| D | I2, I4 |
| E | I4, I12 |
| F | I2, I7, I15 |
| G | I3 |
| H | I3, I6, I10, I11 |
| I | I4 |
| J | I0, I5, I10 |
| K | I0, I5, I6, I8, I12, I13, I14 |
| L | I3, I6, I8, I11, I14 |
| M | I7, I8, I15 |
| N | I0, I1, I7, I9 |
| O | I0, I2, I3, I10 |

Update the iteration header tag (`todo` → `doing` → `done`) when starting/finishing. Keep item-level `stub` until side effects are real.
