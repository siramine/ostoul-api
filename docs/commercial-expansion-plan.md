# Ostoul Commercial Expansion Plan

**Status:** Phase 1 largely implemented; Phase 2 in progress (device installation workflow MVP landed)  
**Repositories:** `ostoul-api` (Go 1.24), `ostoul-web` (React 19 + Vite)  
**Date:** 2026-08-04  
**Related:** [roadmap.md](roadmap.md) · [architecture.md](architecture.md) · [implementation-plan.md](implementation-plan.md) · ADRs · `docs/features/` · **[ops-crud-commercial-expansion.md](ops-crud-commercial-expansion.md)** (inventory / warranty / support / branches — **no event-engine impact**)

---

## 1. Executive summary

Ostoul already has a production-shaped multi-tenant core: Traccar ingest → transactional outbox → Kafka workers, `vehicle_current_state` presence/stale detection, jobs with ETA and POD, fuel logs (MAD), exports (CSV/JSON), SMTP/Twilio notifications, Stripe entitlements, GDPR workflows, audit logs, and ~35 authenticated web screens.

The next commercial phase should **extend these patterns**, not introduce new services. Highest leverage is closing the gap between raw operational data and **customer trust, onboarding speed, and measurable cost savings**.

**Recommended order of value:**

| Priority | Feature | Why first |
|----------|---------|-----------|
| Do now | Fleet Reliability Center (customer slice) | Turns existing presence/stale/device signals into sales-demo and support-deflecting trust |
| Do now | Secure tracking / ETA portal | High demo value; reuses jobs + ETA + map; greenfield but narrow |
| Do now | French i18n foundation | Morocco GTM prerequisite; architecture must land early |
| Do next | Guided onboarding | Cuts support cost; composes existing CRUD |
| Do next | Weekly executive report | Extends exports + SMTP; financial justification |
| Do next | Basic fuel-cost dashboard | Extends `fuel_logs` + distance analytics |
| Build after validation | Device installation workflow | Needs field-tech process validation |
| Build after validation | Fuel-card CSV import | Needs supplier sample files |
| Defer (60–90d) | Offline driver PWA, safety scoring, Morocco compliance workspace | Depend on foundations + legal/product input |

**Smallest first vertical slice (Section 21):** Customer Fleet Health board — one migration for optional device diagnostics, one service, a few APIs, one web screen, RBAC + entitlement + audit + metrics + tests.

**Hard constraints preserved:** multi-tenant row isolation, RBAC roles in `internal/auth/rbac.go`, plan entitlements independent of RBAC, Traccar limited to protocol/ingest/commands (ADR-0001), business logic in Ostoul, no public signup, no new infrastructure unless justified.

---

## 2. Repository findings

### 2.1 ostoul-api — architecture snapshot

| Layer | Location | Notes |
|-------|----------|-------|
| Binaries | `cmd/api`, `cmd/worker`, `cmd/ingest`, `cmd/ingest-http`, `cmd/migrate`, `cmd/prune-telemetry`, `cmd/dlq` | Keep this process split |
| HTTP | `internal/transport/http/v1/handler.go` | Go 1.22 `ServeMux`; `withAuth` / `withWrite` / `withAdmin` / `requireEntitlement` |
| Tenancy | `X-Org-Id` / `?org=` + membership | ADR-0003 |
| Events | `event_outbox` → `cmd/ingest` → Kafka `ostoul.events` | ADR-0005/0007 |
| Positions raw | `ostoul.positions.raw` via `cmd/ingest-http` | ADR-0013 |
| Live state | `vehicle_current_state` | ADR vehicle-current-state; `MarkStale` every 30s |
| Realtime | LISTEN/NOTIFY → `realtime.Hub` → SSE `/stream/*`, WS `/ws/fleet` | ADR-0012/0015 |
| Billing | `internal/billing` plans starter/professional/enterprise | ADR-0011 |
| Storage | `platform/storage` local or S3/MinIO | Photos, POD, GDPR, compliance |
| Observability | `platform/observ.NewRegistry`, `GET /metrics` | Per-process registries |

**Migrations:** `migrations/000001`–`000031` (goose). Latest relevant: Timescale positions + 90d retention (`000030`), NOTIFY diet (`000031`).

**Workers (`cmd/worker`):** trips, geofences, alerts, devices presence, notifications, analytics, vehicle-state, dispatch-eta. Plus API in-process: webhooks delivery, exports, GDPR, OTA ack, optional Traccar backfill.

**Empty / stub packages:** `internal/drivers`, `internal/maintenance`, `internal/integrations` are type stubs; real CRUD lives in `internal/catalog` (god-package risk).

### 2.2 ostoul-web — architecture snapshot

| Layer | Location | Notes |
|-------|----------|-------|
| Shell | `App.tsx` + `OstoulProvider` | Fat wiring; presentational `views/*` |
| Routing | `src/app/routing.ts` History API | No react-router |
| Nav | `src/data/nav.ts` `NAV_GROUPS` | RBAC filter in `src/lib/rbac.ts` |
| API | `src/lib/api/client.ts` | Imperative; no React Query |
| Forms | `FormSpec` + `FormModal` | Single-step modals only |
| Maps | MapLibre / `FleetMapCanvas`, `LocationMap` | Morocco defaults; RTL plugin ready |
| Design | `src/styles/tokens.css` | Cream/terracotta tokens — preserve when in-app |
| Auth gate | Unauthenticated → `LoginView` only | No public routes today |
| Tests | Vitest + happy-dom | routing, rbac, session only; no E2E |
| Missing deps | No i18n, PDF, PWA libraries | |

### 2.3 Feature-by-feature inventory

#### 1. Fleet Reliability Center

**Exists**
- `vehicle_current_state`: `presence`, `motion`, `ignition`, `last_position_at`, `last_online_at`, `stale_after`, `attributes` JSONB (`000015`, `000018`; `vehicles.CurrentState`)
- `vehicles/postgres.StateStore.MarkStale` + `Worker.RunStaleLoop`
- `devices`: `state`, `firmware`, `last_message_at`; states online/delayed/offline/unassigned/updating/failed
- Alerts: `offline`, `idle_timeout`, `overspeed`, `harsh_braking`
- `GET /api/v1/ops/exceptions` — late stops, offline-on-job, critical alerts, compliance, blocking WO, DVIR OOS
- Overview: `GET /overview/stats`, status-distribution, distance-trend
- Outbox backlog: `outbox.Store.PendingCount`
- Webhook audit: `traccar_webhook_audit` (`received_at`, `body` JSONB)
- Web: `ExceptionsView`, device Connectivity tab (`signal`, `battery` in UI types — **not backed by DB columns**), `DlqView` (admin)

**Missing**
- Dedicated reliability API/read model
- First-class battery, external power, GSM, satellites (only opaque `attributes`)
- Expected reporting interval per device/model
- Diagnostic timeline, likely-cause / recommended-action engine
- Separation of **tenant fleet health** vs **internal platform health**
- Customer-safe exposure of Kafka lag / outbox (must stay internal)

#### 2. Secure customer tracking / ETA portal

**Exists**
- Jobs, stops with `eta_at`, statuses, POD (`000020`; `dispatch` package; `ETAWorker`)
- Auth shareable deep links (authenticated only) — `docs/features/live-ops.md`
- Storage for POD photos/signatures
- Web: `JobDetailView` (stops, ETA, map, POD thumbs), `FleetMapJobOverlay`

**Missing**
- Public tokenized routes, unauth read model, revocation, precision/window config
- Portal branding, audit of public access
- Frontend public branch before `AuthenticatedApp`

#### 3. Scheduled executive reports

**Exists**
- `export_jobs` + `exports/worker.ExportWorker` + `Renderer` (CSV/JSON; resources: vehicles, drivers, devices, trips, alerts, audit, ota, compliance, overview)
- SMTP: `notifications.EmailSender` / `smtpmail.Sender`
- Analytics: `analytics_distance_day`, `analytics_position_day`
- Fuel: `fuel_logs.cost_mad`; maintenance costs; exceptions board

**Missing**
- Schedule entity, cron/ticker for calendar schedules, PDF, HTML email templates, executive template, FR/EN content, per-recipient config

#### 4. French localization

**Exists**
- Morocco-oriented data (MAD, map defaults, seed `@atlas-transport.ma`)
- Map RTL plugin: `ostoul-web/src/lib/map/rtl.ts`
- Roadmap Deferred: “i18n / full a11y audit”

**Missing**
- Any i18n framework, locale on user/tenant, FR catalogs, API Accept-Language / localized emails

#### 5. Guided onboarding

**Exists**
- CRUD for vehicles, drivers, devices, assign, alert rules, sites, geofences, users, billing
- `cmd/seed` as reference shape
- Web create forms (`createFormSpecs`), empty states (`EmptyState`, `PlaceholderView`)

**Missing**
- Checklist state machine, progress API, CSV import templates, dismissible steps, go-live readiness score

#### 6. Fuel cost analytics

**Exists**
- `fuel_logs` + variance columns (`000020`, `000022`); `POST/GET /fuel-logs`; event `fuel.logged`
- Trip fuel series; distance day analytics
- Web: `FuelLogsView` (liters, MAD, variance tip)

**Missing**
- L/100km, cost/km rollups, CSV fuel-card import, supplier mappings, idle fuel estimate, receipt download route (URL set without registered GET), `fuel.logged` not in notification accept set

#### 7. Device installation workflow

**Exists**
- `POST /devices/{id}/assign|configure|reboot`, `device_assignments` history (`000016`)
- Traccar mapping / commands
- Entity photos/files (`000019`)
- Web device actions in `buildEntityModel`

**Missing**
- Install session/checklist, photos as install evidence, pass/fail report, installer identity, test-position gate

#### 8. Offline driver PWA

**Exists**
- Driver role + `GET /drivers/me/jobs`, stop arrive/complete, POD, DVIR, fuel, shifts, messages
- `Idempotency-Key` on job-status and POD only (`claimHTTPIdempotency`)
- Web driver-reduced nav

**Missing**
- Service worker / encrypted local store / sync queue
- Idempotency on all driver mutations; batch sync API; conflict rules; push (FCM/APNs deferred on roadmap)

#### 9. Driver safety scoring

**Exists**
- `drivers.safety INT` (static); alert rules harsh_braking/overspeed/idle_timeout
- Trip harsh aggregates; web Safety tab display-only

**Missing**
- Scoring engine, history, coaching queue, disputes, confidence indicator

#### 10. Morocco compliance / retention

**Exists**
- GDPR requests + worker + artifacts (entitlement `gdpr`)
- `compliance_docs`, IFTA crossings (US-named)
- Timescale 90d + `cmd/prune-telemetry` env retention
- Audit log; web `ComplianceView` + GDPR list

**Missing**
- Per-tenant retention policy UI, notice templates, driver acknowledgement, location-access audit, privacy periods; **legal counsel required** — do not claim compliance

### 2.4 Partially overlapping / deferred roadmap items

From `docs/roadmap.md` Deferred: i18n, FCM/APNs, dedicated reporting hub, HOS/ELD, partner API versioning. This plan **pulls i18n and reporting forward** as product epics; push notifications remain a dependency for Phase 3 driver PWA.

---

## 3. Architecture gaps

| Gap | Impact | Recommendation |
|-----|--------|----------------|
| Optional device telemetry only in `attributes` JSONB; UI invents `signal`/`battery` | Reliability Center and install QA unreliable | Promote known keys into typed columns + keep `attributes` for unknowns |
| No public auth surface | Tracking portal blocked | Separate public handler group + hashed tokens; never reuse JWT org override |
| Exports are on-demand only; no PDF | Executive reports blocked | Add `report_schedules` + PDF renderer beside `ExportWorker` pattern |
| No i18n | FR GTM blocked | Introduce i18next (web) + message catalogs (API emails) early |
| Entitlements unevenly enforced | New features must not repeat this | Gate new commercial features; gradually enforce `analytics`/`dispatch` |
| Catalog god-package | Install/fuel/onboarding risk sprawl | New domains as packages (`reliability`, `trackinglinks`, `reports`, `onboarding`) — do not dump into catalog |
| Driver idempotency partial | Offline PWA unsafe | Extend idempotency before offline client |
| Dual plan source (`tenants.plan` vs `subscriptions`) | Billing confusion | Prefer `subscriptions` as source of truth (already mirrored) |
| Multi-instance SSE is per-process | Scale note only | Accept for MVP; LISTEN/NOTIFY already shared |
| No E2E tests | Portal/onboarding regression risk | Add Playwright for public portal + onboarding happy path |

**Do not:** add Redis, new microservices, freight marketplace, payroll, or public self-serve signup.

---

## 4. Prioritized feature matrix

Scoring: 1–5 (effort/risk/deps: higher = harder). **Priority score** = average of (Revenue, Demo, Retention, Reliability, Support↓) minus 0.4×(Effort+Risk+Deps)/3.

| Feature | Rev | Demo | Retain | Reliab | Support↓ | Effort | Risk | Deps | Band |
|---------|-----|------|--------|--------|----------|--------|------|------|------|
| 1 Reliability Center | 5 | 5 | 5 | 5 | 5 | 3 | 2 | 2 | **Do now** |
| 2 Tracking portal | 5 | 5 | 4 | 2 | 3 | 3 | 3 | 2 | **Do now** |
| 3 Exec reports | 4 | 4 | 4 | 2 | 4 | 3 | 2 | 2 | **Do next** |
| 4 FR i18n foundation | 4 | 3 | 4 | 1 | 3 | 3 | 2 | 1 | **Do now** (foundation) |
| 5 Guided onboarding | 3 | 4 | 4 | 2 | 5 | 3 | 2 | 2 | **Do next** |
| 6 Fuel analytics | 5 | 4 | 4 | 2 | 3 | 3 | 2 | 2 | **Do next** (MVP dashboard now) |
| 7 Install workflow | 3 | 3 | 4 | 4 | 5 | 3 | 2 | 3 | **After validation** |
| 8 Offline driver PWA | 4 | 3 | 5 | 3 | 4 | 5 | 4 | 4 | **Defer → 60–90d** |
| 9 Safety scoring | 4 | 4 | 4 | 3 | 3 | 4 | 3 | 3 | **Defer → 90d** |
| 10 Compliance workspace | 3 | 2 | 5 | 2 | 3 | 4 | 4 | 3 | **Defer → 90d** (legal) |

**New entitlements (proposed):**

| Flag | Plans | Gates |
|------|-------|-------|
| `reliability` | professional+ | Fleet Reliability Center (full); starter gets basic offline count only |
| `tracking_links` | professional+ | Public tracking portal |
| `scheduled_reports` | professional+ | Report schedules (one-off exports stay on `exports`) |
| `fuel_analytics` | professional+ | Fuel dashboards/import |
| `onboarding` | all paid | Guided checklist (starter included — reduces churn) |
| `driver_safety` | enterprise | Safety scores |
| `compliance_workspace` | enterprise | Retention/notice controls (alongside `gdpr`) |
| `install_workflow` | professional+ | Installation sessions |

Starter keeps core fleet/dispatch; commercial differentiators sit on professional/enterprise.

---

## 5. Phase 1 implementation plan

### 5.1 Fleet Reliability Center

#### A. Current-state findings
- State: `internal/vehicles/state.go`, `internal/vehicles/postgres/state.go`, `cmd/worker` stale loop
- Devices: `internal/devices/devices.go`, presence worker
- Exceptions: `dispatch.ListExceptions`, `docs/features/ops-exception-board.md`
- Platform signals: `outbox.PendingCount`, `traccar_webhook_audit`, `GET /metrics`, admin DLQ
- Web: `ExceptionsView`, device Connectivity tab, overview stats
- Debt: UI `Device.signal`/`battery` without DB columns; internal lag must not leak to tenants

#### B. Proposed architecture
- **Package:** `internal/reliability` (service + postgres read model)
- **Customer API:** fleet/device health summaries derived from VCS + devices + alerts + jobs
- **Internal API:** platform health (outbox backlog, consumer lag gauges, webhook delay p95, notification failure rates) — **Admin-only, Ostoul operator role or feature-flagged internal**; never under tenant JWT without break-glass (out of scope)
- **Workers:** optional `reliability` ticker to materialize `device_health_snapshots` daily; realtime via existing SSE alert/position streams for UI refresh
- **Diagnostics:** parse known Traccar attribute keys into typed fields when present; unknown keys stay in JSONB
- **Likely-cause engine:** deterministic rules table in Go (not ML) — e.g. stale + last ignition off → “vehicle parked / device sleeping”; offline + no external power → “check power/SIM”
- **RBAC:** Viewer+ read; Admin write support-case hooks
- **Entitlement:** `reliability` for full center; basic “offline vehicles” remains on overview for all
- **Audit:** support-case creation, diagnostic export

#### C. Data model changes

**`device_diagnostic_fields`** (alter `devices` + `vehicle_current_state` — prefer columns on VCS for live, devices for static):

| Table | Change |
|-------|--------|
| `vehicle_current_state` | Add nullable: `ext_power bool`, `battery_pct real`, `gsm_signal real`, `satellites int`, `gps_accuracy_m real`, `diag_updated_at timestamptz` |
| `devices` | Add nullable: `expected_interval_sec int` (default from model), `last_config_at timestamptz` |
| `device_models` | Optional default `expected_interval_sec` |
| `device_diagnostic_events` | Timeline: `id`, `tenant_id`, `device_id`, `vehicle_id`, `at`, `kind`, `summary`, `attrs jsonb` — append-only; retain 30–90d |
| `reliability_recommendations` | Optional cache: `vehicle_id`, `code`, `title`, `severity`, `actions jsonb`, `computed_at` |

PK/tenant/FK as usual; index `(tenant_id, device_id, at DESC)` on events. Not a Timescale hypertable initially (volume ≪ positions).

Migration outline: `000032_reliability_diagnostics.sql`.

#### D. API design

| Method | Route | Role | Entitlement | Notes |
|--------|-------|------|-------------|-------|
| GET | `/api/v1/reliability/summary` | Viewer+ | `reliability`* | Counts: online/stale/offline, stale devices, delayed ingest (tenant-safe) |
| GET | `/api/v1/reliability/vehicles` | Viewer+ | `reliability` | Filter presence, stale, power; paginated |
| GET | `/api/v1/reliability/vehicles/{id}` | Viewer+ | `reliability` | Detail + recommendations |
| GET | `/api/v1/reliability/vehicles/{id}/timeline` | Viewer+ | `reliability` | Diagnostic events |
| POST | `/api/v1/reliability/vehicles/{id}/actions/{code}` | Admin/Dispatcher | `reliability` | e.g. reboot (wraps device reboot), create support note — audited |
| GET | `/api/v1/internal/platform-health` | Ostoul ops only | n/a | Outbox pending, lag — **not tenant-facing** |

\*Starter: summary limited to offline/stale counts without recommendations/timeline.

#### E. Event and worker design
- Prefer **sync enrichment** on `position.received` path (ingest already writes VCS) — extract diag fields in `telemetry.EnrichFromAttributes` extension
- Emit `device.diagnostic.changed` only when material fields change (debounce) → notifications worker optional
- Daily snapshot worker: DB ticker in API or worker process (like export poller) — **no Kafka required** for MVP
- Kafka lag: scrape from consumer metrics already labeled in `observ` — expose only on internal health

#### F. Frontend plan
- Route: `/reliability` · Nav: Operations group · Roles: Viewer+
- Components: reuse `DataTable`, `StatusPill`, `TrendChart`, `EmptyState`; compose exceptions deep-links
- States: loading skeleton; empty “all healthy”; 403; plan-required (OTA pattern in `buildOtaModel`)
- Realtime: refresh on SSE position/alert or 30s reconcile
- Mobile: table → card list
- i18n: all labels in catalogs

#### G–J. (Summarized)
- Security: no Kafka/DB/Traccar URLs in customer payloads; recommendations are opaque codes
- Observability: `reliability_stale_vehicles`, `reliability_diag_extract_total`, SLO: summary p95 < 300ms
- Tests: tenant isolation on summary; optional fields null-safe; MarkStale interaction
- Tickets: see Section 18

---

### 5.2 Secure customer tracking and ETA portal

#### A. Current-state findings
- `jobs`, `job_stops.eta_at`, `job_pods`, `ETAWorker`
- No public routes; web auth gate blocks all non-login paths
- Reuse `JobDetailView` presentational map/stops (extract)

#### B. Proposed architecture
- **Package:** `internal/trackinglinks`
- Tokens: 256-bit random, store **SHA-256 hash only**; raw token once in create response / link
- Public handlers under `/api/v1/public/track/{token}` — no JWT; rate-limited by IP+token
- Read model: job status, ETA range (compute ± buffer), stops (no internal IDs beyond opaque stop seq), approx location (snap/grid per precision), POD after completed if enabled
- Branding: tenant name + optional logo from storage
- Revocation: `revoked_at`; expiry: `expires_at`
- Realtime: optional short-lived SSE on public token (careful); MVP poll every 15–30s
- Entitlement: `tracking_links`
- RBAC create/revoke: Dispatcher/Admin/Manager
- Audit: create, revoke, every public view (sampled if high volume)

#### C. Data model

**`tracking_links`**
- `id`, `tenant_id`, `job_id`, `token_hash` (unique), `created_by`, `created_at`, `expires_at`, `revoked_at`, `visibility_hours`, `location_precision_m` (e.g. 50/200/500), `show_pod`, `show_vehicle_approx`, `label`
- FK job+tenant; index `(token_hash)`; index `(tenant_id, job_id)`

**`tracking_link_views`** (audit): `id`, `link_id`, `tenant_id`, `viewed_at`, `ip_hash`, `user_agent_hash`

#### D. API design

| Method | Route | Auth | Role | Entitlement |
|--------|-------|------|------|-------------|
| POST | `/api/v1/jobs/{id}/tracking-links` | JWT | Write | `tracking_links` |
| GET | `/api/v1/jobs/{id}/tracking-links` | JWT | Viewer+ | `tracking_links` |
| POST | `/api/v1/tracking-links/{id}/revoke` | JWT | Write | `tracking_links` |
| GET | `/api/v1/public/track/{token}` | Token | — | — |
| GET | `/api/v1/public/track/{token}/pod/{artifact}` | Token | — | signed short TTL |

Validation: job in tenant; one active link default (or max N); expiry ≤ visibility window; precision enum.

Errors: 404 for invalid/expired/revoked (**same message** — anti-enumeration); 429 rate limit.

Idempotency: optional `Idempotency-Key` on create.

#### E. Events
- Sync DB for create/revoke
- Optional `tracking_link.viewed` — **do not Kafka** high-volume views; write audit row sync with sampling

#### F. Frontend
- Auth: button on `JobDetailView` “Share tracking link” → modal (expiry, precision, POD)
- Public: `PublicTrackingPage` at `/t/:token` — branch in `AppContent` **before** auth (mirror `LoginView` pattern)
- Branded header (tenant name), status, ETA range, approximate map, stop list, delay banner, POD after complete
- No AppShell; no unrelated data

#### G. Security (critical)
- Hash tokens at rest; constant-time compare
- Grid-snap coordinates to precision
- Never return driver phone, other jobs, tenant internals
- POD via time-limited signed URL or token-scoped blob fetch
- Rate limit; CAPTCHA later if abused
- CSP on public page; escape HTML in customer names

---

### 5.3 Scheduled executive reports

#### A. Findings
- `export_jobs`, `ExportWorker`, SMTP `SendEmail`, analytics distance, fuel, exceptions, overview renderer

#### B. Architecture
- **Package:** `internal/reports`
- Tables: `report_schedules`, `report_runs`
- Scheduler: in-process ticker (5 min) claiming due schedules — same pattern as `ExportWorker` (avoid new service)
- Generate: HTML body (templates EN/FR) + PDF artifact to storage; attach or link
- Data assembly: reuse analytics queries + exceptions + fuel aggregates + maintenance due
- Entitlement: `scheduled_reports` (manual export stays `exports`)

#### C. Data model

**`report_schedules`:** `id`, `tenant_id`, `name`, `cadence` (`daily`|`weekly`), `timezone`, `day_of_week`, `hour_local`, `locale` (`en`|`fr`), `recipients jsonb`, `include_pdf`, `branding jsonb`, `active`, `created_by`, `created_at`, `last_run_at`, `next_run_at`

**`report_runs`:** `id`, `schedule_id`, `tenant_id`, `status`, `period_start/end`, `artifact_key`, `error`, `started_at`, `finished_at`

#### D. API
- CRUD `/api/v1/report-schedules` (Admin)
- `POST .../run` force
- `GET /api/v1/report-runs`, download artifact
- Preview `POST /api/v1/report-schedules/preview`

#### E. Workers
- `ReportScheduler.Run` poll due `next_run_at`
- Failure → retry 3× then mark failed; notify Admin via in-app notification
- No Kafka required

#### F. Frontend
- `/reports` under Administration (or Operations)
- Schedule form (timezone-aware); run history; plan gate

---

### 5.4 French localization foundation

#### A. Findings
- Hardcoded EN everywhere; `lang="en"`; map RTL ready; MAD already used

#### B. Architecture
- **Web:** `i18next` + `react-i18next`; namespaces by domain (`nav`, `auth`, `jobs`, …)
- Locale from `localStorage` + `PATCH /auth/me` preference (`locale`)
- Formatting: `Intl` with `fr-MA` / `en-MA` for dates, numbers, MAD (`MAD` currency code)
- Distance: km; fuel: L; prepare `dir` attribute for future `ar`
- **API emails/notifications:** template keys + locale parameter; store FR/EN strings in `internal/i18n` embed FS
- Do **not** translate DB enums over the wire — translate at UI

#### C. Data
- `users.locale` or prefs JSON (`en`|`fr`); `tenants.default_locale`

#### D–F
- Priority surfaces Phase 1: nav, auth, dashboard, map, vehicles, jobs, alerts, trips, maintenance, reports, emails, notifications, tracking portal, driver flows
- Arabic/RTL: structure namespaces and `document.dir` now; ship AR later

---

### 5.5 Guided customer onboarding

#### A. Findings
- CRUD + forms exist; no checklist state

#### B. Architecture
- **Package:** `internal/onboarding`
- Checklist definition in code (versioned); progress in DB
- Steps: org profile → import vehicles → drivers → devices → assign → verify positions → alert rules → sites/geofences → invite users → reports → go-live
- Blocked explanations: e.g. “verify positions” blocked until `vehicle_current_state.last_position_at` within 15m for ≥1 vehicle
- CSV templates: static files in `docs/templates/` or `GET /onboarding/templates/{entity}`
- Entitlement: `onboarding` (all plans)
- Audit: step complete, dismiss, import

#### C. Data

**`onboarding_states`:** `tenant_id` PK, `version`, `steps jsonb` (status, dismissed, completed_at, meta), `updated_at`

#### D. API
- `GET /api/v1/onboarding`
- `POST /api/v1/onboarding/steps/{id}/complete`
- `POST /api/v1/onboarding/steps/{id}/dismiss` (optional steps only)
- `POST /api/v1/onboarding/import/{entity}` (CSV)
- `GET /api/v1/onboarding/templates/{entity}`

#### F. Frontend
- `/onboarding` full-page wizard + checklist widget on overview until complete
- Sequential forms (multiple `openForm` or dedicated wizard — **do not overload FormSpec**)
- Admin can dismiss optional steps

---

## 6. Phase 2 implementation plan

### 6.1 Fuel cost and efficiency analytics

#### A. Findings
- `fuel_logs`, variance tip, distance day, trips fuel; receipt download gap

#### B. Architecture
- **Package:** `internal/fuelanalytics` (or extend `dispatch` carefully — prefer new package)
- Aggregations: L/100km, cost/km, by vehicle/driver/class; weekly/monthly trends; idle fuel estimate (idle time × rate config)
- CSV import: supplier mapping table; staging + validation warnings
- **No theft detection** in v1
- Entitlement: `fuel_analytics`
- Fix: register `GET /fuel-logs/{id}/receipt`

#### C. Data
- `fuel_supplier_mappings`: tenant_id, supplier_name, column_map jsonb
- `fuel_imports`: id, tenant_id, status, file_key, stats, errors
- `fuel_efficiency_day`: tenant_id, day, vehicle_id, liters, distance_km, cost_mad (materialized by worker from logs + trips)
- Optional `tenant_fuel_settings`: idle_l_per_hour, expected_l_per_100km by class

#### D–F
- APIs: summary, by-vehicle, trends, import upload, export
- UI: `/fuel` analytics tab beside `FuelLogsView`; charts reuse `TrendChart`
- Worker: nightly rollup from `fuel_logs` + `analytics_distance_day` / trip distances — DB ticker OK

### 6.2 Device installation and provisioning workflow

#### A. Findings
- Assign/configure/reboot + `device_assignments` + photos

#### B. Architecture
- **Package:** `internal/installations`
- Mobile-friendly web flow (not native app yet)
- Session state machine: draft → in_progress → passed/failed
- Steps: IMEI → vehicle → assign → wait comms → GPS fix → ext power → ignition → photos → notes → result
- Generate PDF/HTML install report to storage
- Entitlement: `install_workflow`
- Preserve assignment history (already)

#### C. Data

**`installation_sessions`:** id, tenant_id, device_id, vehicle_id, installer_user_id, status, started_at, finished_at, location lat/lng, notes, report_key, checklist jsonb (step results)

Photos via existing file/entity photo APIs with `entity_type=installation`.

#### D–F
- API CRUD + `POST .../complete`
- UI: `/install` or device action “Start installation”; large touch targets
- Confirm signals via reliability/VCS fields

---

## 7. Phase 3 implementation plan

### 7.1 Offline-capable driver PWA

#### A. Findings
- Driver APIs partial; idempotency only on status/POD; no SW

#### B. Architecture
- Separate Vite entry or route shell `DriverApp` + `vite-plugin-pwa`
- Encrypted IndexedDB (tenant-scoped key from session derivation); clear on logout
- Outbox queue client-side → `POST /api/v1/drivers/me/sync` batch with idempotency keys
- Conflict: server wins for job assignment changes; client wins for POD bytes if server empty
- Low-bandwidth: smaller images, deferred map tiles
- Push: depends on FCM/APNs (roadmap deferred) — ship without push first, poll/badge
- Navigation handoff: `geo:` / Google Maps URL

#### C–E
- Extend idempotency to arrive/complete/skip/DVIR/fuel/messages
- Sync API with ordered operations; `processed_events`-like server table `driver_sync_keys (tenant_id, driver_id, key)` unique

#### F–G
- Tenant isolation on shared devices: hard logout + encrypted store wipe
- Session expiry UX: freeze queue, re-auth, flush

### 7.2 Driver safety scoring

#### A. Findings
- Static `drivers.safety`; alerts exist for harsh/overspeed/idle

#### B. Architecture
- Worker aggregates weekly from alerts + trips distance
- Vehicle-normalized and distance-normalized scores
- Tables: `driver_safety_scores`, `driver_safety_events`, `coaching_items`, disputes
- Confidence from sample distance/events count
- Entitlement: `driver_safety`
- Do not overwrite `drivers.safety` blindly — write score table and mirror latest to `drivers.safety` for backward compat

### 7.3 Morocco compliance and retention controls

#### A. Findings
- GDPR + prune + Timescale 90d + compliance docs

#### B. Architecture
- Compliance workspace UI extending `ComplianceView`
- Per-tenant `retention_policies` (telemetry days, audit days) clamped to legal min/max **after counsel**
- Automatic deletion job extending `prune-telemetry` to tenant overrides
- Notice templates (EN/FR) + driver acknowledgement records
- Location access audit (who viewed historical track)
- Privacy/personal-use periods: feature-flagged, hardware-dependent — **validate with customers**
- **Product copy:** “supports your compliance program” — never “CNDP certified” / “Law 09-08 compliant”

---

## 8. Database and migration plan

| Order | Migration | Purpose |
|-------|-----------|---------|
| 000032 | Reliability diag columns + `device_diagnostic_events` | Slice 1 |
| 000033 | `tracking_links` + `tracking_link_views` | Portal |
| 000034 | `users.locale` / tenant default_locale | i18n |
| 000035 | `onboarding_states` | Onboarding |
| 000036 | `report_schedules` + `report_runs` | Reports |
| 000037 | Fuel analytics tables | Fuel |
| 000038 | `installation_sessions` | Install |
| 000039 | Driver sync keys + PWA support | Offline |
| 000040 | Safety score tables | Safety |
| 000041 | Retention policies + acknowledgements | Compliance |

**Rules:** incremental goose; forward-only preferred; destructive retention changes behind explicit jobs; Timescale policy changes coordinated with `prune-telemetry`; always include `tenant_id` and indexes for tenant-scoped lists.

**Rollback:** pair expand/contract; avoid dropping columns in same release as code deploy.

---

## 9. API plan

All under `/api/v1` unless noted.

### New groups
| Prefix | Auth | Notes |
|--------|------|-------|
| `/reliability/*` | JWT | Entitlement `reliability` |
| `/jobs/{id}/tracking-links` | JWT | |
| `/public/track/{token}` | Token | Rate limited; no `X-Org-Id` override |
| `/report-schedules`, `/report-runs` | JWT Admin | `scheduled_reports` |
| `/onboarding/*` | JWT Admin | |
| `/fuel/analytics/*`, `/fuel/imports` | JWT | `fuel_analytics` |
| `/installations/*` | JWT Write | `install_workflow` |
| `/drivers/me/sync` | JWT Driver | Idempotent |
| `/drivers/safety/*` | JWT Manager+ | `driver_safety` |
| `/compliance/retention/*`, `/compliance/notices/*` | JWT Admin | `compliance_workspace` + `gdpr` |
| `/internal/platform-health` | Ops auth | Never tenant JWT |

### Cross-cutting
- Mutating → `Handler.recordAudit`
- Entitlements via `requireEntitlement`
- Pagination: existing `pkg/paging`
- Errors: `pkg/apperr`
- Update `docs/api/implemented.md` + OpenAPI per feature

### Entitlement map update
Extend `billing.PlanEntitlements` in `internal/billing/billing.go` and web `BillingView` list.

---

## 10. Event and worker plan

| Event / job | Producer | Consumer | Kafka? | Notes |
|-------------|----------|----------|--------|-------|
| Diag field extract | ingest/VCS write | inline | No | On position upsert |
| `device.diagnostic.changed` | reliability | notifications (opt) | Optional | Debounced |
| Tracking link CRUD | API | — | No | |
| Report due | `ReportScheduler` | self | No | Ticker claim |
| Fuel day rollup | ticker | self | No | |
| Install complete | API | — | No | |
| Driver sync | API | — | No | Idempotent keys |
| Safety weekly | worker ticker | self | Maybe reuse alerts topic | Prefer ticker over new consumer |
| Retention purge | prune cmd / worker | self | No | |

**Avoid Kafka** for schedules, reports, onboarding, tracking views.

**Reuse Kafka** when reacting to high-volume `position.received` / `alert.created` (diag extract inline; safety from alerts table batch).

**DLQ:** only if a new Kafka consumer is added; prefer not to.

**Metrics:** follow `observ.Registry` patterns in `cmd/worker` / `cmd/api`.

---

## 11. Frontend plan

| Feature | Route | Nav | Roles | Key components |
|---------|-------|-----|-------|----------------|
| Reliability | `/reliability` | Operations | Viewer+ | New `ReliabilityView`; reuse pills/charts |
| Tracking create | Job detail modal | — | Write | FormSpec or custom modal |
| Tracking public | `/t/:token` | — | Public | `PublicTrackingPage` pre-auth |
| Reports | `/reports` | Admin | Admin | Schedules + history |
| i18n | global | settings locale | all | i18next provider |
| Onboarding | `/onboarding` | Overview CTA | Admin | Wizard shell |
| Fuel analytics | `/fuelLogs` tab or `/fuel` | Fleet | Viewer+ | Charts + import |
| Install | `/install/:sessionId` | Devices | Write | Mobile checklist |
| Driver PWA | `/driver-app` or subdomain | Driver | Driver | Separate shell |
| Safety | Driver entity + `/safety` | Drivers | Manager+ | Score + coaching |
| Compliance+ | Compliance tabs | Admin | Admin | Retention + notices |

**Patterns to preserve:** view/wire split; FormSpec for simple CRUD; OTA entitlement toast pattern; History routing; tokens.css in-app; LoginView-like layout for public/PWA.

**New deps (web):** `i18next`, `react-i18next`; PDF generation preferably **server-side** (API) to avoid heavy client deps; `vite-plugin-pwa` in Phase 3.

---

## 12. Security and privacy review

| Topic | Requirement |
|-------|-------------|
| Tenant isolation | All new tables `tenant_id`; tests like `test/integration/tenant_isolation_test.go` |
| Tracking tokens | 32+ bytes entropy; SHA-256 at rest; uniform 404; revoke; expiry |
| Rate limiting | Public track + CSV import + sync |
| IDOR | Job/link IDs always scoped by tenant; public token is sole accessor |
| Files | POD/install/report via auth or token-scoped signed URLs |
| PII | Public page: customer name + stop addresses only as configured; no driver phone |
| Historical location | Compliance phase: audit access; restrict Viewer role later |
| CSV upload | Size limit, MIME sniff, parse in sandbox, no formula injection in exports (`'` prefix) |
| HTML/PDF | Escape user content in report templates |
| Offline store | Encrypt; wipe on logout; no cross-tenant residue |
| Secrets | No raw tokens in audit logs |
| Internal health | Never on tenant APIs |

---

## 13. Observability and SLO plan

### Customer vs internal (Reliability Center)

| Class | Examples | Audience |
|-------|----------|----------|
| Customer fleet health | % online, stale count, last fix age, recommendations | Tenant UI |
| Ostoul platform health | Outbox `PendingCount`, Kafka lag, webhook p95 delay, NOTIFY lag | Internal dashboards / `/internal/platform-health` |
| Forbidden to tenants | Broker addresses, SQL, Traccar URLs, DLQ payloads, raw webhook bodies | — |

### Metrics (examples)
- `ostoul_reliability_stale_vehicles{tenant_id}` (careful cardinality — prefer aggregate gauges)
- `ostoul_tracking_public_requests_total{result}`
- `ostoul_report_runs_total{status}`
- `ostoul_onboarding_step_completed_total`
- `ostoul_fuel_import_rows_total`
- Existing HTTP metrics via `observ.HTTPMiddleware`

### SLOs
- Reliability summary p95 < 300ms
- Public track p95 < 200ms
- Report run success > 99% weekly
- Position-to-VCS diag extract lag < 5s under 200 vehicles @ 5s

### Alerts / runbooks
- Outbox pending > threshold (existing ingest path)
- Report scheduler stuck (`next_run_at` overdue)
- Public 5xx rate
- Document runbooks under `docs/runbooks/` (new)

---

## 14. Testing strategy

| Layer | Approach |
|-------|----------|
| Unit | Rule engines (recommendations, score, ETA range, precision snap); i18n keys present |
| DB | Migration up; repository tenant scope |
| API integration | New cases beside `test/integration/*` — isolation, RBAC, entitlements |
| Worker | Scheduler claim/retry; fuel rollup idempotency |
| Frontend | Vitest for mappers/rbac; component tests for public page |
| E2E | Playwright: create link → open `/t/:token` → see status; onboarding happy path |
| Load | Public track 100 RPS; reliability summary with 200 vehicles |
| Failure injection | Revoked token; expired; SMTP down on report |
| Migrations | CI migrate up on empty DB |

### Critical acceptance cases
1. Stale vehicle appears on reliability list within one stale loop (30s) + API read
2. Tracking link cannot read another tenant’s job even with guessed UUID
3. Expired token → identical 404 to invalid token
4. Report runs at timezone boundary correctly
5. FR locale switches nav + MAD formatting
6. Onboarding “verify positions” blocked until live fix
7. Fuel L/100km matches liters / distance within tolerance
8. Install pass requires GPS fix + communication
9. Driver sync duplicate idempotency key does not double-complete stop
10. Retention job deletes only beyond policy and only within tenant

---

## 15. 30-day roadmap

### Deliverables
1. **Fleet Reliability Center MVP** — summary + vehicle list + basic recommendations (optional diag columns)
2. **Secure tracking links MVP** — create/revoke + public page (status, ETA, approx location, stops)
3. **French i18n foundation** — framework + nav/auth/overview/jobs/map + `fr-MA` formatting
4. **Guided onboarding MVP** — checklist progress + core steps (no CSV yet or vehicles/drivers CSV only)
5. **Weekly executive report MVP** — one weekly schedule, HTML email, PDF optional-stretch
6. **Basic fuel-cost dashboard** — cost/km and L/100km from existing logs + distance (no CSV import yet)

### Parallel workstreams
| Stream | Owner focus |
|--------|-------------|
| A | Reliability + diag extract |
| B | Tracking links + public web |
| C | i18n plumbing + FR strings for A/B surfaces |
| D | Onboarding + reports + fuel dashboard (sequential D after APIs) |

### Critical path
Reliability diag columns → Reliability API → Web screen; Tracking tables → Public API → Public page; i18n early so FR ships with portal/reports.

### Dependencies
- Entitlement flags shipped in billing
- SMTP configured for reports
- Product decisions: precision defaults, starter vs pro reliability

### Major risks
- Device attribute inconsistency → design optional signals
- Public token abuse → rate limits from day one
- App.tsx size → extract public/onboarding routes without mega-PR conflict

### Definition of done
- Feature docs under `docs/features/`
- OpenAPI + `implemented.md` updated
- Integration tests for isolation
- Demo script: reliability board + share link + FR toggle + onboarding checklist + weekly report email

---

## 16. 60-day roadmap

### Deliverables
- Device diagnostic timeline + richer recommendations
- Installation workflow MVP
- Fuel-card CSV import + supplier mappings
- Report scheduling UX (daily/weekly, recipients, FR templates)
- Broader FR coverage (alerts, trips, maintenance, emails)
- Offline driver **foundations**: full idempotency, sync API stub, PWA shell without full offline

### Parallel streams
Install + fuel import; report polish; i18n expansion; driver API hardening

### Critical path
Idempotency completeness **before** offline client; install depends on reliability signals (power/GPS)

### Risks
- Supplier CSV variance → mapping UI mandatory
- Field tech UX needs customer validation
- PDF quality / email client quirks

### Definition of done
- Install session pass/fail with report artifact
- Fuel import dry-run warnings
- Driver mutations all idempotent with tests

---

## 17. 90-day roadmap

### Deliverables
- Offline driver PWA (jobs, stops, POD, DVIR, messages queue)
- Driver safety score + coaching queue MVP
- Compliance/retention workspace (policies, notices, acknowledgements, location access audit)
- Advanced fuel analytics (trends, idle cost, data-quality warnings)

### Dependencies
- Legal review (Morocco retention/notices)
- Push optional; navigation handoff required
- Customer validation of safety scoring weights

### Critical path
Legal templates → retention automation; sync API → PWA offline; alert history → safety scores

### Risks
- Offline conflict edge cases
- Over-claiming legal compliance
- Score disputes / fairness

### Definition of done
- PWA installs; offline complete stop + sync
- Safety score visible with confidence
- Retention job respects tenant policy; counsel-reviewed copy

---

## 18. Ticket backlog

Effort: XS <1d · S 1–2d · M 3–5d · L 1–2w. No XL.

### Do now

| ID | Title | Repo | Size | Risk | Depends |
|----|-------|------|------|------|---------|
| R1 | Migration diag columns + diagnostic_events | api | S | L | — |
| R2 | Extract known attrs into VCS on position write | api | M | M | R1 |
| R3 | `reliability` service summary + list APIs | api | M | L | R1 |
| R4 | Recommendation rules engine v1 | api | S | L | R3 |
| R5 | Entitlement `reliability` + audit hooks | api | S | L | R3 |
| R6 | `ReliabilityView` + nav + client | web | M | L | R3 |
| R7 | Reliability isolation/RBAC tests | api | S | L | R3 |
| T1 | Migration `tracking_links` | api | S | L | — |
| T2 | Tracking link CRUD + revoke APIs | api | M | M | T1 |
| T3 | Public track GET + rate limit + precision snap | api | M | H | T2 |
| T4 | Job detail “Share link” UI | web | S | L | T2 |
| T5 | `PublicTrackingPage` + App gate | web | M | M | T3 |
| T6 | Tracking security tests (enum/IDOR/expiry) | api | S | L | T3 |
| I1 | Add i18next + locale switch + user locale API | both | M | L | — |
| I2 | FR catalogs: nav, auth, overview, map, jobs | web | M | L | I1 |
| I3 | Email template locale EN/FR skeleton | api | S | L | I1 |
| O1 | `onboarding_states` + GET/complete/dismiss | api | M | L | — |
| O2 | Onboarding wizard UI + overview CTA | web | M | L | O1 |
| O3 | CSV template download + vehicle/driver import | both | M | M | O1 |
| P1 | `report_schedules/runs` + scheduler ticker | api | M | M | — |
| P2 | Executive HTML report assembler EN/FR | api | M | M | P1, I3 |
| P3 | PDF artifact (storage) + email send | api | M | M | P2 |
| P4 | Reports admin UI | web | M | L | P1 |
| F1 | Fuel efficiency day rollup + summary API | api | M | L | — |
| F2 | Fuel analytics dashboard UI | web | S | L | F1 |
| B1 | Extend `PlanEntitlements` for new flags | api | S | L | — |

### Do next / after validation

| ID | Title | Repo | Size | Risk |
|----|-------|------|------|------|
| R8 | Diagnostic timeline API + UI (**done** — `docs/features/diagnostic-timeline.md`) | both | M | L |
| R9 | Internal platform-health endpoint (ops) | api | S | M |
| F3 | Fuel-card CSV import + mappings | both | L→split M+M | M |
| N1 | Installation sessions API | api | M | L |
| N2 | Install mobile UI + report | web | M | M |
| P5 | Daily cadence + per-recipient prefs | both | S | L |
| I4 | FR: alerts, trips, maintenance, portal, driver | web | M | L |

### Build after / 60–90d

| ID | Title | Repo | Size | Risk |
|----|-------|------|------|------|
| D1 | Idempotency on all driver mutations | api | M | M |
| D2 | `POST /drivers/me/sync` + sync keys | api | M | H |
| D3 | PWA shell + encrypted outbox | web | L→ M+M | H |
| D4 | Offline POD/DVIR sync E2E | both | M | H |
| S1 | Safety weekly scorer + tables | api | M | M |
| S2 | Coaching queue + dispute APIs/UI | both | M | M |
| C1 | Retention policies + prune integration | api | M | H |
| C2 | Notice templates + acknowledgements | both | M | H |
| C3 | Location access audit | both | M | M |

Each ticket’s acceptance criteria and tests are implied by Sections 5–7 and 14; expand into tracker issues verbatim from those sections when scheduling.

### Scoring note for major tickets
R3/T3/P2/O2 score highest on demo+retention vs effort; D3/C1 score high risk → later.

---

## 19. Risks and mitigations

| Risk | Mitigation |
|------|------------|
| Tracker vendors omit battery/GSM/power | Optional fields; recommendations degrade gracefully |
| Public link leaks PII | Precision snap; minimal fields; audit; short expiry defaults |
| Email/PDF deliverability | HTML-only MVP; PDF secondary; monitor bounces |
| i18n half-coverage | Foundation + priority surfaces; CI key lint later |
| Catalog package bloat | New packages per epic |
| Offline sync data loss | Idempotency + clear sync state UX before PWA |
| Legal overclaim (MA) | Counsel review; soft product copy |
| Entitlement sprawl | Document matrix in `billing.go` + BillingView |
| App.tsx merge conflicts | Extract route gates early |
| 200 vehicles @ 5s | Diag extract O(1) per position; no N+1 in summary (aggregate SQL) |

---

## 20. Decisions requiring product input

1. **Starter vs Professional:** How much Reliability Center on Starter?
2. **Tracking default precision** (50 vs 200 m) and default expiry (48h?)
3. **POD on public page** default on/off after completion?
4. **Report recipients:** any email vs must be org users?
5. **Onboarding:** which steps mandatory vs dismissible?
6. **Fuel idle burn rate** defaults for Morocco fleet mix?
7. **Install:** is a separate Installer role needed, or Dispatcher sufficient?
8. **Safety score weights** and whether drivers see scores?
9. **Retention defaults** (days) pending Moroccan counsel?
10. **Public portal branding:** tenant logo upload required for MVP?
11. **Driver PWA:** same origin path vs `driver.` subdomain?
12. **Support case** from reliability: in-app only vs email to Ostoul support?

**Assumptions (explicit):**
- Traccar remains ingest-only (ADR-0001)
- No public signup
- MAD is primary currency display
- French is co-equal with English for GTM; Arabic later
- In-process schedulers acceptable at current scale
- Customer validation required before theft detection or personal-use privacy periods

---

## 21. Recommended first implementation slice

### Slice name: Customer Fleet Health (Reliability MVP)

**Why:** Maximum trust and demo value on data Ostoul already computes (`presence`, `stale`, `last_position_at`, device `state`/`firmware`/`last_message_at`), with one migration enabling future diagnostics. Narrower than tracking portal security surface; unlocks install + support deflection.

### Scope (end-to-end)

| Layer | Work |
|-------|------|
| Migration | `000032_reliability_diagnostics.sql` — nullable diag columns on `vehicle_current_state` + `device_diagnostic_events` table (timeline can be write-light in slice: only presence transitions) |
| Backend package | `internal/reliability` with `Service.Summary` / `ListVehicles` |
| APIs | `GET /api/v1/reliability/summary`, `GET /api/v1/reliability/vehicles` |
| RBAC | `withAuth` Viewer+ |
| Entitlement | `reliability` on Professional+; Starter returns 403 with plan message **or** reduced summary if product chooses (decide in §20) |
| Audit | None required for GET; if action reboot wrapper later, audit |
| Metrics | `ostoul_reliability_summary_requests_total`, stale count gauge refresh |
| Frontend | `ReliabilityView` at `/reliability` under Operations; plan-required empty state |
| Tests | Unit query filters; integration tenant isolation + entitlement; web rbac nav item |

### Acceptance criteria
1. Given vehicles online/stale/offline in `vehicle_current_state`, summary counts match DB for the caller’s tenant only.
2. Stale vehicles (`presence=stale`) appear in filtered list with `last_position_at` and device `last_message_at` when assigned.
3. Missing diag columns (null battery/GSM) do not error; UI shows “—” .
4. Other tenant’s vehicles never appear (integration test).
5. Without entitlement, API 403 and UI shows plan-required state (mirror OTA).
6. No Kafka, outbox depth, or Traccar hostnames in JSON responses.

### Out of slice (immediately after)
- Recommendation engine v1, timeline UI, tracking portal, i18n FR strings for this screen (can hardcode EN then wrap in I2)

### Estimated size
- **M** backend + **S** frontend + **S** tests ≈ one engineer week, or two engineers in 3–4 days.

---

## Appendix A — Key path index

| Concern | Path |
|---------|------|
| Route registration | `internal/transport/http/v1/handler.go` |
| RBAC | `internal/auth/rbac.go` |
| Entitlements | `internal/billing/billing.go` |
| Audit | `internal/transport/http/v1/audit.go` |
| VCS / MarkStale | `internal/vehicles/postgres/state.go` |
| Outbox pending | `internal/outbox/outbox.go` `PendingCount` |
| Exports | `internal/exports/worker/worker.go` |
| Notifications SMTP | `internal/notifications/smtpmail` |
| Jobs / ETA | `internal/dispatch`, `dispatch/worker` |
| Fuel | `internal/transport/http/v1/dispatch.go` `createFuelLog` |
| Web nav | `ostoul-web/src/data/nav.ts` |
| Web auth gate | `ostoul-web/src/App.tsx` |
| Web entitlements pattern | `ostoul-web/src/app/viewModels.tsx` `buildOtaModel` |
| Exceptions UI | `ostoul-web/src/views/ExceptionsView.tsx` |

## Appendix B — Alignment with existing roadmap

This plan **supersedes Deferred items** for i18n and dedicated reporting by promoting them into Phases 1–2. It does not reopen I0–I15 completed work. New feature docs should follow `docs/templates/FEATURE.md` and be linked from `docs/roadmap.md` as iteration **I16+ Commercial Expansion** when execution starts.
