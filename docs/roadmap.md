# Ostoul Roadmap

Living backlog for **ostoul-api** + **ostoul-web**. One source of truth; update statuses in place as work lands.

Related: [architecture](architecture.md) · [events](events.md) · [features](features/) · [openapi](openapi.yaml) · web `src/lib/api/client.ts`

## How to use

- Tags: `todo` | `doing` | `done` | `stub` (looks done in UI/API but no real side effect).
- Large work gets a `docs/features/<name>.md` before or with the PR.
- Do not claim an iteration complete until its **Exit** line is true.
- Reorder iterations only by editing this file intentionally.
- No week estimates — iterations are outcome-scoped.

## Baseline (today)

Core path runs: JWT login (+ SSO discover/start/callback), plan entitlements (`GET /billing/subscription`), Postgres fleets/vehicles/devices/positions, Traccar webhook → outbox → Kafka → trip/geofence/overspeed/presence/analytics/notifications workers, broad catalog CRUD, web ops screens on live API. Live map uses SSE positions with 8s poll fallback; History API deep links for vehicle/trip/alert/view. Device configure/reboot hit Traccar when token set. Geofence map draw/edit + enter/exit alerts. Outbound webhooks deliver HTTP + delivery log; API keys authenticate via `X-Api-Key`; exports render downloadable CSV/JSON; OTA campaign device lists are real (push still stub). In-app notification center + fan-out from overspeed/geofence/trip/alert events; audit log writes on mutating admin/fleet actions; typed alert rules (`overspeed`, `idle_timeout`, `harsh_braking`, `offline`); analytics daily distance rollups. RBAC on handlers (Viewer 403 on mutations); Redis removed from compose; DLQ list/replay/discard CLI + Admin API; `/metrics` + request trace ids; ADR-0008 keeps positions on Postgres; GDPR worker drives requests to completed/held; Keycloak optional via compose profile `oidc` (ADR-0009). Seed logins (password `password`): `dispatcher@…` / `viewer@…` / `admin@atlas-transport.ma`. Stubs: OTA push, webhook SSO SCIM protocol, no WS multiplex / alert stream.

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
```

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

**Goal:** schedule-service (gate fields), DVIR, CanAssign blockers; odometer→blocking WO worker.

### O6 — Fuel / hitch / shifts `done`

**Goal:** Fuel logs + variance tip; trailer hitch/unhitch (clears job asset); soft shift warnings.

## Deferred

Until an iteration above pulls them in:

- Full TimescaleDB migration
- Multi-cluster Kafka / schema registry
- Admin cross-tenant break-glass
- SMS/push provider matrix
- Generated clients under `api/`
- i18n / full a11y audit
- Partner public API versioning policy beyond `/api/v1`

## Tracking

| Workstream | Primary iterations |
|------------|-------------------|
| A | I0, I5 |
| B | I1, I8 |
| C | I1, I7 |
| D | I2, I4 |
| E | I4 |
| F | I2, I7 |
| G | I3 |
| H | I3, I6 |
| I | I4 |
| J | I0, I5 |
| K | I0, I5, I6, I8 |
| L | I3, I6, I8 |
| M | I7, I8 |
| N | I0, I1, I7 |
| O | I0, I2, I3 |

Update the iteration header tag (`todo` → `doing` → `done`) when starting/finishing. Keep item-level `stub` until side effects are real.
