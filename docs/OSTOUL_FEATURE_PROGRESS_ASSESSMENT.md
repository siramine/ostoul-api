# Ostoul Feature Progress Assessment

**Date:** 2026-08-07  
**Repositories:** `ostoul-api` (Go 1.24), `ostoul-web` (React 19 + Vite + MapLibre)  
**Method:** Static code review + unit/Vitest runs + cross-check with `docs/go-live-feature-gaps.md`, `docs/api/implemented.md`, `docs/commercial-expansion-plan.md`  
**Constraint:** Inspection only — no application code changes  

Related brief: [competitive-assessment.md](competitive-assessment.md)

---

## 18.1 Executive summary

| Score | Value |
| ----- | ----: |
| Overall competitive-readiness | **62 / 100** |
| Launch-readiness (internet / Tier B–C) | **35 / 100** |
| Enterprise-readiness | **48 / 100** |
| Reliability | **55 / 100** |
| Security | **38 / 100** |
| UX | **68 / 100** |
| Estimated P0 fleet-control scope complete | **~72%** |
| Estimated P0 commercial/security scope complete | **~35%** |

**Five strongest areas**

1. Live fleet map + realtime (SSE / optional WS, clustering, vehicle state)
2. Trip history and route playback
3. Dispatch, jobs, ETA, proof of delivery, public tracking links
4. Alert engine with geofences + email/SMS notification path
5. Multi-tenant admin surface (RBAC, SSO/SCIM, webhooks, API keys, OTA, install workflow)

**Ten largest blockers**

1. ~~Migration seed logins with password `password`~~ **(A1 closed: `000040` + bootstrap CLI)**
2. ~~Traccar webhook auth optional / on API mux; simulate in prod image~~ **(A2 closed)**
3. ~~JWT in `localStorage` + `?access_token=` on authenticated routes / streams~~ **(A6: query token SSE/WS only; localStorage remains Tier C)**
4. No self-serve signup / org create; no password reset / email verify *(password reset deferred for Admin-provisioned pilots)*
5. ~~Billing fail-open (nil → Enterprise); `past_due` still entitled; core routes mostly ungated~~ **(A7 closed)**
6. ~~GDPR erase shallow and not tenant-scoped on `users`~~ **(A8 closed)**
7. ~~Prod deploy / secrets / backups incomplete~~ **(prod compose + config guards + restore drill closed; A10 local load PASS; staging runbook + alert stubs + JWT rotate notes shipped; API/web CI green 2026-08-08; VPS evidence still open)**
8. ~~Product honesty gaps (MFA badge, always-green billing, dead onboarding `settings` step)~~ **(MFA hidden; billing status badge; org_profile remapped)**
9. ~~Unauthenticated `/metrics` on public API mux; WS `InsecureSkipVerify`~~ **(A3–A4 closed)**
10. ~~No login rate limit / lockout; Login ignores `users.status`~~ **(A5 closed)**

### Go / no-go

| Decision | Verdict |
| -------- | ------- |
| Paid **controlled pilots** (VPN/allowlist, Admin-provisioned tenants, fail-closed billing) | **GO** — after closing Tier A ops/safety items |
| Broad **commercial launch** / public SaaS at ~200 MAD/vehicle | **NO-GO** |

**Package pricing question:** Can Ostoul credibly charge ~200 MAD per vehicle per month today?

**Yes, for controlled pilots only.**

Core Fleet Control (map, trips, alerts, geofences, devices, dispatch/PoD, basic fuel, maintenance CRUD, FR/AR UI) is real and API-wired. The full marketed package (driver app product, driver scoring, hardened SaaS billing, hardware ops depth, trust/security posture) is not ready for broad paid internet launch.

---

## 18.2 Architecture summary

### Services and processes

| Process | Role |
| ------- | ---- |
| `cmd/api` | Product HTTP `/api/v1`; in-process realtime hub, webhook delivery, exports, GDPR, OTA ack, report scheduler |
| `cmd/ingest-http` | Traccar webhook + raw position Kafka consumer |
| `cmd/ingest` | Outbox → Kafka relay |
| `cmd/worker` | Trips, geofences, alerts, presence, notifications, analytics, vehicle state, ETA |
| `cmd/migrate`, `cmd/seed`, `cmd/simulate`, `cmd/prune-telemetry`, `cmd/dlq` | Ops utilities |

**Data stores:** Postgres (+ Timescale positions), Kafka, local/S3 object storage.

**External:** Traccar (ingest/commands), Stripe, OIDC/SSO, SMTP, Twilio, MapLibre/OpenFreeMap tiles (web).

### Auth and tenant model

- Login → bcrypt → JWT (24h access-only; denylist on logout/revoke-all)
- Auth: Bearer, `X-Api-Key`, or `?access_token=` on SSE/WS only
- Tenant from JWT; switch via `X-Org-Id` / `?org=` with membership check
- Roles: Admin, Dispatcher, Manager, Viewer, Driver — coarse `PermRead` / `PermWrite` / `PermAdmin`

### Data flows

```mermaid
flowchart LR
    Device --> Traccar
    Traccar -->|webhook| IngestHTTP
    IngestHTTP -->|positions.raw| Kafka
    IngestHTTP -->|Bridge| Postgres
    Postgres -->|outbox| Ingest
    Ingest -->|ostoul.events| Kafka
    Kafka --> Worker
    Worker -->|trips alerts geofences presence ETA| Postgres
    Postgres -->|LISTEN/NOTIFY| RealtimeHub
    RealtimeHub -->|SSE / WS| Web
    API --> Postgres
    API --> Web
    API -->|Stripe Twilio SMTP Traccar cmds| Ext[External providers]
```

---

## 18.3 Feature scorecard

| Feature | Priority | Status | Score / 5 | Backend | Frontend | Tests | Tenant-safe | Production-ready | Key gap |
| ------- | -------- | ------ | --------: | ------: | -------: | ----: | ----------- | ---------------- | ------- |
| Live fleet map | P0 | MOSTLY_COMPLETE | 4 | 4 | 4 | 3 | Yes | No | WS origin skip; scale gate not signed off |
| Trip history / replay | P0 | MOSTLY_COMPLETE | 4 | 4 | 4 | 3 | Yes | Mostly | Manual trip correction absent |
| Alert engine | P0 | MOSTLY_COMPLETE | 4 | 4 | 4 | 3 | Yes | No | Limited rule types; no push; provider config |
| Device / connectivity health | P0 | MOSTLY_COMPLETE | 4 | 4 | 3 | 3 | Yes | Mostly | Device mapper stubs signal/battery |
| Driver management | P0 | MOSTLY_COMPLETE | 3 | 3 | 3 | 2 | Yes | Mostly | Scoring product missing |
| Driver scoring | P0 | SCAFFOLDED | 1 | 1 | 1 | 0 | N/A | No | Display field only |
| Maintenance / compliance | P0 | PARTIAL | 3 | 3 | 3 | 2 | Yes | No | IFTA filing not real; thin domain pkg |
| Fuel management | P0 | MOSTLY_COMPLETE | 3 | 4 | 3 | 3 | Yes | Mostly | Level 1–2 only; no probe theft |
| Reporting / analytics | P0 | MOSTLY_COMPLETE | 3 | 4 | 3 | 3 | Yes | Mostly | Ops reports; not BI hub |
| Manager mobile | P0 | PARTIAL | 2 | 3 | 2 | 1 | Yes | No | Responsive shell only; no PWA |
| Driver application | P0 | PARTIAL | 2 | 3 | 2 | 2 | Partial | No | Same SPA + role; no offline/push |
| Dispatch / jobs / PoD | P0 | MOSTLY_COMPLETE | 4 | 5 | 4 | 4 | Yes | Mostly | Strong core; enterprise polish left |
| Multi-tenant admin | P0 | PARTIAL | 3 | 3 | 3 | 3 | Mostly | No | No org create; MFA/billing gaps |
| APIs / webhooks / imports | P0 | MOSTLY_COMPLETE | 4 | 4 | 3 | 3 | Yes | No | No webhook HMAC |
| Cold-chain | P1 | MISSING | 0 | 0 | 0 | 0 | N/A | No | Absent |
| Remote immobilization | P1 | MISSING | 0 | 0 | 0 | 0 | N/A | No | Only configure/reboot |
| Route optimization | P2 | MISSING | 0 | 0 | 0 | 0 | N/A | No | Manual stop order only |
| Construction / heavy | P2 | MISSING | 0 | 0 | 0 | 0 | N/A | No | Generic assets only |
| School / passenger | P2 | MISSING | 0 | 0 | 0 | 0 | N/A | No | Absent |
| Vehicle rental | P2 | MISSING | 0 | 0 | 0 | 0 | N/A | No | Absent |
| Video telematics | P3 | MISSING | 0 | 0 | 0 | 0 | N/A | No | Absent |
| Waste / municipal | P2 | MISSING | 0 | 0 | 0 | 0 | N/A | No | Absent |
| Hardware catalogue / OTA | P1 | MOSTLY_COMPLETE | 3 | 4 | 3 | 3 | Yes | Mostly | Catalogue + OTA real |
| Install workflow | P1 | MOSTLY_COMPLETE | 3 | 4 | 3 | 3 | Yes | Mostly | Entitlement-gated MVP |
| Inventory / warranty / RMA | P1 | SCAFFOLDED | 1 | 1 | 0 | 0 | N/A | No | No warranty/support tickets |
| Authentication lifecycle | P0 | PARTIAL | 2 | 2 | 2 | 2 | Partial | No | No reset/MFA/refresh/rate limit |
| Billing / SaaS lifecycle | P0 | PARTIAL | 2 | 2 | 2 | 2 | Soft | No | Fail-open; past_due; seats |
| GDPR / privacy | P0 | PARTIAL | 3 | 3 | 3 | 2 | Tenant erase (A8) | No | A8 done; no legal UI / org offboarding |
| Observability | P0 | PARTIAL | 2 | 3 | 1 | 1 | N/A | No | Private metrics + API `/ready` (A3); traces still missing |

---

## 18.4 Detailed feature assessments

### Live fleet map

**Priority:** P0  
**Status:** MOSTLY_COMPLETE  
**Overall score:** 4/5

#### Customer outcome
Operators see live vehicle positions, status, filters, and detail within seconds.

#### Current implementation
Positions API + SSE streams + optional WS; `vehicle_current_state`; MapLibre clustering/heatmap; Morocco defaults.

#### Evidence
```text
ostoul-api/internal/transport/http/v1/handler.go  (positions, stream, ws routes)
ostoul-api/internal/transport/http/v1/phase4.go (WS Accept OriginPatterns; A4 closed)
ostoul-api/internal/realtime/
ostoul-web/src/views/MapView.tsx
ostoul-web/src/lib/api/positionsStream.ts
ostoul-web/src/lib/api/fleetSocket.ts
```

#### End-to-end workflow
UI ↔ API ↔ DB ↔ LISTEN/NOTIFY ↔ SSE/WS connected. Traccar ingest path required for live GPS.

#### What works
Real positions, status distinctions via current state, clustering, filters, follow mode, SSE with poll fallback.

#### What is partial
WS behind feature flag; origin verification disabled; scale acceptance (`make load-acceptance`) not verified in this assessment run.

#### What is missing
Proven SLOs at marketed device counts; hardened multi-tab fan-out limits.

#### Defects and risks
Cross-origin WS accepted; query-string tokens on streams.

#### Tests
Integration fleet/ingest tests exist; not run here (build tag / env). Unit realtime hub tests present.

#### Production-readiness requirements
WS origin allowlist; restrict query JWT to streams; staging load gate; private network or CORS policy.

#### Recommended priority
Commercial blocker for internet deploy; not a feature-completeness blocker for pilots.

#### Estimated effort
Backend S · Frontend XS · QA M · Infra S

---

### Trip history and route replay

**Priority:** P0  
**Status:** MOSTLY_COMPLETE  
**Overall score:** 4/5

#### Customer outcome
Replay yesterday’s trips with route, speed, and events.

#### Current implementation
Trip worker from `position.received`; playback APIs route/series/events; web play/seek UI.

#### Evidence
```text
ostoul-api/internal/trips/worker/
ostoul-api/internal/trips/postgres/
ostoul-web/src/views/TripDetailView.tsx
ostoul-web/src/components/.../TripRouteMap (TripRouteMap.tsx)
```

#### What works
Detection, distance/duration, polyline replay, harsh events surface.

#### What is partial / missing
Manual trip correction + audit; advanced GPS-jump product tooling.

#### Estimated effort
Remaining polish M backend · S frontend · S QA

---

### Alert engine

**Priority:** P0  
**Status:** MOSTLY_COMPLETE  
**Overall score:** 4/5

#### Customer outcome
Configurable rules fire, notify, and are manageable in UI.

#### Current implementation
Rules CRUD; worker: overspeed, idle, harsh braking, geofence enter/exit, offline; in-app + email/SMS prefs; webhooks enqueue.

#### Evidence
```text
ostoul-api/internal/alerts/worker/worker.go
ostoul-api/internal/geofences/
ostoul-api/internal/notifications/
ostoul-web/src/views/AlertsView.tsx
```

#### What is missing
Temperature/SOS/tow/battery rules; FCM/APNs; guaranteed provider config in prod.

#### Estimated effort
Channel hardening S–M · New rule types M–L each

---

### Device and connectivity health

**Priority:** P0  
**Status:** MOSTLY_COMPLETE  
**Overall score:** 4/5

#### Customer outcome
Know why a vehicle is offline and device health trends.

#### Current implementation
Devices CRUD; presence worker; Reliability Center APIs + web; diagnostics migration.

#### Evidence
```text
ostoul-api/internal/reliability/
ostoul-api/internal/devices/worker/
ostoul-web/src/views/ReliabilityView.tsx
ostoul-web/src/lib/api/mappers.ts:282-283  (signal/battery hardcoded 0)
```

#### Defects
Device detail connectivity tab misleading (hardcoded zeros); diagnostics/messages tabs still “not available.”

#### Estimated effort
Mapper/UI honesty XS–S · Full diagnostics M

---

### Driver management and scoring

**Priority:** P0  
**Status:** MOSTLY_COMPLETE (profiles) / SCAFFOLDED (scoring)  
**Overall score:** 3/5 profiles · 1/5 scoring

#### Current implementation
Drivers CRUD, assign, messages, shifts, photos via catalog; web Safety tab shows `safetyScore` number only.

#### Evidence
```text
ostoul-api/internal/catalog/ (drivers persistence)
ostoul-web/src/app/OstoulProvider.tsx  (safetyScore mapping)
docs/commercial-expansion-plan.md  (scoring deferred)
```

#### Missing
Event-based scoring pipeline, coaching workflows, score history reports.

#### Estimated effort
Scoring product L–XL

---

### Maintenance and compliance

**Priority:** P0  
**Status:** PARTIAL  
**Overall score:** 3/5

#### Current implementation
Work orders, maintenance lists, DVIR, compliance docs upload/download, IFTA crossings list.

#### Gaps
IFTA “file quarter” is client filter + CSV export, not filing; domain packages `maintenance` thin (logic in catalog).

#### Estimated effort
Honest IFTA UX XS · Real filing XL (external) · Domain cleanup M

---

### Fuel management

**Priority:** P0  
**Status:** MOSTLY_COMPLETE (manual + CSV + analytics)  
**Overall score:** 3/5

#### Current implementation
Fuel logs, receipts, analytics, supplier mappings, CSV import dry-run/confirm, variance columns.

#### Missing
CAN/OBD live fuel depth as product; physical probe theft algorithms.

#### Estimated effort
Probe/telemetry vertical L–XL

---

### Reporting and analytics

**Priority:** P0  
**Status:** MOSTLY_COMPLETE  
**Overall score:** 3/5

#### Current implementation
Overview dashboards; async exports; scheduled HTML report runs; i18n report strings en/fr/ar.

#### Missing
Dedicated BI hub; some competitive report types (driver score, temperature).

#### Estimated effort
New report types M each · BI hub XL

---

### Manager mobile experience

**Priority:** P0  
**Status:** PARTIAL  
**Overall score:** 2/5

Responsive sidebar collapse; dense ops UIs remain desktop-first. No dedicated mobile app / PWA.

#### Estimated effort
Mobile UX pass M–L · PWA XL

---

### Driver application

**Priority:** P0  
**Status:** PARTIAL  
**Overall score:** 2/5

Same SPA with Driver role: my jobs, PoD, DVIR, messages, map. No offline sync, push, or separate app.

#### Estimated effort
Hardened driver web M · Offline PWA XL

---

### Dispatch, jobs, and proof of delivery

**Priority:** P0  
**Status:** MOSTLY_COMPLETE  
**Overall score:** 4/5

#### Current implementation
Jobs/stops/assign with blockers, timeline, exceptions, ETA worker, PoD + signature, public tracking links.

#### Evidence
```text
ostoul-api/internal/dispatch/
ostoul-api/test/integration/dispatch_flow_test.go
ostoul-web/src/views/JobsView.tsx
ostoul-web/src/views/JobDetailView.tsx
ostoul-web/src/views/PublicTrackingPage.tsx
```

#### Gaps
Route optimization absent; public track i18n/robots polish; RoleDriver has broad `PermWrite`.

#### Estimated effort
Polish S–M · Optimization XL

---

### Multi-tenant enterprise administration

**Priority:** P0  
**Status:** PARTIAL  
**Overall score:** 3/5

Org users, API keys, flags, audit, SSO/SCIM, billing UI, feature entitlements. **No** public signup or `POST` tenant create. MFA is a boolean badge only.

#### Estimated effort
Org bootstrap + invite lifecycle M · Real MFA L · Billing enforcement M

---

### APIs, webhooks, and imports

**Priority:** P0  
**Status:** MOSTLY_COMPLETE  
**Overall score:** 4/5

API keys, outbound webhooks + deliveries, onboarding CSV, fuel imports, idempotency on some writes. Missing webhook HMAC signatures and stronger retry/backoff.

#### Estimated effort
HMAC + backoff S–M

---

### Vertical capabilities (10.1–10.8)

| Vertical | Status | Score | Notes |
| -------- | ------ | ----: | ----- |
| Cold-chain | MISSING | 0 | No temperature pipeline |
| Remote immobilization | MISSING | 0 | Configure/reboot only via Traccar |
| Route optimization | MISSING | 0 | Manual stop reorder only |
| Construction | MISSING | 0 | Generic assets/hitch only |
| School / passenger | MISSING | 0 | Absent |
| Vehicle rental | MISSING | 0 | Absent |
| Video telematics | MISSING | 0 | Absent |
| Waste / municipal | MISSING | 0 | Absent |

These are **P1–P3** competitive expanders, not blockers for a core GPS+dispatch pilot — unless marketed.

---

### Hardware and field operations (11.x)

| Area | Status | Score | Notes |
| ---- | ------ | ----: | ----- |
| Hardware catalogue / firmware / OTA | MOSTLY_COMPLETE | 3 | Real campaigns |
| Installation workflow | MOSTLY_COMPLETE | 3 | Sessions + checklist + photos |
| Inventory / SIM warehouse | SCAFFOLDED / MISSING | 1 | Not a full ops system |
| Support tickets | MISSING | 0 | Help → engineering roadmap |
| Warranty / RMA | MISSING | 0 | Absent |

---

## 18.5 Frontend/backend disconnects

| Item | Frontend state | Backend state | User impact | Priority | Evidence |
| ---- | -------------- | ------------- | ----------- | -------- | -------- |
| Device signal/battery | Always 0 in mapper | Reliability APIs have richer diagnostics | Misleading device detail | P1 | `ostoul-web/src/lib/api/mappers.ts:282-283` |
| MFA badge | Shown writable | No challenge flow | False security claim | P0 | `org_users.mfa`; Users UI |
| Billing status | Always-green badge | Status exists in API | Hides past_due | P0 | `BillingView.tsx` / go-live gaps |
| Onboarding org_profile | Navigates to `settings` | No settings view | Dead end → overview/placeholder | P1 | `OnboardingView.tsx` STEP_VIEWS |
| IFTA file quarter | Looks like filing | Filter + export only | Compliance overclaim | P1 | `forms/specs.ts`; App handler |
| Driver safety score | Number displayed | No scoring engine | Fake differentiation | P1 | OstoulProvider safetyScore |
| Help button | Opens GitHub roadmap | N/A | Unprofessional support | P2 | App.tsx |
| Immobilization UI | Absent | Absent | OK if not sold | — | — |
| Cold-chain UI | Absent | Absent | OK if not sold | — | — |
| Mock fleet data | None (API-only) | Real | Good honesty | — | web README |

OpenAPI I0–I15 stubs for core fleet: **none** remaining per `docs/api/implemented.md` / go-live gaps. Risk is behavioral honesty and ops, not missing CRUD handlers.

---

## 18.6 Tenant-isolation findings

| Severity | Resource | Endpoint / worker | Scenario | Evidence | Required fix | Regression test |
| -------- | -------- | ----------------- | -------- | -------- | ------------ | --------------- |
| Critical | `users` (global) | GDPR erase | **Closed (A8):** tenant-scoped resolve; membership wipe; login wiped only when no other memberships | `internal/gdpr/postgres/store.go` eraseUser | — | Tests in erase_tenant_test.go |
| High | Core fleet routes | Many `/vehicles` etc. | Canceled/past_due tenants may retain access if status not checked + entitlements unused | billing Require + commercial.go | Enforce entitlements + unpaid states on core routes | Billing gate integration test |
| Medium | Driver role | `withWrite` | Driver shares PermWrite with Dispatcher | `internal/auth/rbac.go` | Narrow driver mutations | RBAC matrix test |
| Medium | Streams | `?access_token=` | Token leakage / log Referer | `handler.go` require | Restrict query auth | Auth regression |
| Low–Med | Typical Gets | Vehicle/job by id | Generally filtered by `tenant_id` | repos + `tenant_isolation_test.go` | Keep pattern | Existing isolation suite |

**Cross-tenant exposure on erase is a release blocker for Tier C.** Typical row isolation on fleet entities is otherwise solid and tested.

---

## 18.7 Security findings

| Severity | Finding | Impact | Evidence | Recommendation |
| -------- | ------- | ------ | -------- | -------------- |
| Critical | Traccar webhook auth skipped if secret empty | Spoofed positions / ingest abuse | `internal/traccar/webhook.go`; API mux mount | **Closed (A2):** secret required; ingest-http only |
| Critical | Seed passwords `password` in migrations | Mitigated by `000040` purge + `cmd/bootstrap`; local only via `make seed` | `migrations/000004_seed.sql` + `000040_purge_dev_seed_logins.sql` | Closed for Pilot-Trust A1 |
| Critical | JWT in localStorage + query param | XSS → full account takeover | web `client.ts`; `handler.go:447` | HttpOnly cookies or strict CSP; stream-only query auth |
| High | `/metrics` unauthenticated on API | Info leak / attack surface | handler routes | Private scrape network |
| High | ~~WS `InsecureSkipVerify: true`~~ | Mitigated by allowlist + `OriginPatterns` | `phase4.go` | Closed for Pilot-Trust A4 |
| High | No login rate limit / lockout | Credential stuffing | Login path; only PublicTrackLimiter | Rate limit + lockout |
| High | Login ignores `users.status` | Erased/disabled users may login | `auth.go:223-247` | Reject non-active |
| High | Billing nil → fake Enterprise | Unpaid/full access | `commercial.go` | Fail closed in prod |
| High | `past_due` still entitled | Non-paying access | `billing/postgres/service.go:79-83` | Gate unpaid |
| Medium | MFA cosmetic | False compliance claim | org_users.mfa | Implement or remove UI |
| Medium | Webhook deliveries unsigned | Forged consumer events | webhooks worker | HMAC signatures |
| Medium | SSO client_secret plaintext | Secret disclosure if DB leaked | sso_connections | Encrypt at rest |
| Medium | Coarse Driver PermWrite | Privilege creep | rbac.go | Narrow scopes |
| Low | Health always OK | Bad deploy gates | API health handler | Add `/ready` with DB |

---

## 18.8 Reliability findings

| Area | Finding | Impact |
| ---- | ------- | ------ |
| Position ingest | Solid path Traccar → Bridge/Kafka → workers; DLQ tooling exists | Good for pilots |
| Trip / alert / geofence workers | Real consumers in `cmd/worker` | Depends on Kafka topology in prod |
| Notifications | SMTP/Twilio optional — silent no-op if unset | Alerts “work” in-app only without email config |
| Device commands | Configure/reboot return accepted when Traccar configured; else 503; weak audit | Ops confusion |
| Health | API liveness without DB readiness | False healthy deploys |
| Billing | Fail-open | Commercial reliability failure |
| Public track limiter | In-process memory | Broken under multi-replica |
| Report scheduler | 5-min ticker in API process | Single-node assumption |
| Silent failures | Entitlement UI empty states OK; dishonest green billing/MFA not silent but worse | Trust |

---

## 18.9 Performance findings

| Finding | Evidence / note | Scale | Priority |
| ------- | --------------- | ----- | -------- |
| Browser map historically bottleneck vs API CPU | README / competitive brief (~1,500 devices) | ≥500–1,500 | P0 validate |
| Clustering + position flush batching implemented | web FleetMapCanvas / provider | Helps 100–500 | Keep |
| `make load-acceptance` / seed-heavy exists | Makefile | Must run on staging | P0 for Tier C |
| Integration tests not executed in this run | `-short` excluded by build tags | Verification gap | Documented |
| Unit tests passed | auth, trips, alerts worker, dispatch, pkg/geo | — | OK |
| Web typecheck + 23 Vitest tests passed | rbac, session, routing, positions bootstrap | — | Thin coverage; no E2E |

**This assessment did not measure live 500/1,500-device runs.** Treat scale as **UNKNOWN-measured / PARTIAL-mitigated**.

---

## 18.10 Missing operational capabilities

| Capability | Status |
| ---------- | ------ |
| Installer workflow | MVP present (entitlement) |
| Hardware / SIM inventory | Weak / missing |
| Warranty / replacement | Missing |
| Customer onboarding | CSV + checklist; org_profile broken |
| Support tickets / SLA tooling | Missing (Help → roadmap) |
| Incident / on-call / SLO alerts | Not wired per go-live plan |
| Monitoring | Prometheus text; public metrics risk; no Sentry |
| Backups / restore drills | **Runnable** via `make backup-restore-drill`; record in deploy §9 |
| Disaster recovery | Incomplete |
| French / Arabic product UI | Strong catalogs + RTL |
| French / Arabic support materials | Weak (Help not customer docs) |
| Legal (Terms/Privacy/cookies) | Missing on web |
| Prod compose / secret hardening | Deploy runbook exists; gaps remain |

---

## 18.11 Competitive package readiness

Target package (~200 MAD/vehicle/month style offering):

| Package capability | Ready | Status | Gap | Release blocker |
| ------------------ | ----- | ------ | --- | --------------- |
| Tracker + SIM + installation | Partial | Install MVP; no full inventory/warranty | Field ops | Soft for pilot |
| Real-time tracking | Yes | MOSTLY_COMPLETE | WS/security | Ops hardening |
| Trip history | Yes | MOSTLY_COMPLETE | — | No |
| Alerts | Yes | MOSTLY_COMPLETE | Provider config | Soft |
| Geofences | Yes | COMPLETE-ish | — | No |
| Driver scoring | No | SCAFFOLDED | Engine | If marketed |
| Basic fuel | Yes | MOSTLY_COMPLETE | — | No |
| Maintenance | Partial | PARTIAL | Work-order depth | Soft |
| Compliance reminders | Partial | PARTIAL | IFTA honesty | Soft |
| Dispatch / jobs | Yes | MOSTLY_COMPLETE | — | No |
| Driver application | Partial | Role SPA only | Offline/push | Soft for pilot |
| Proof of delivery | Yes | MOSTLY_COMPLETE | — | No |
| Reports | Yes | MOSTLY_COMPLETE | — | No |
| Mobile manager | Partial | Responsive only | Native/PWA | Soft |
| Device-health monitoring | Yes | MOSTLY_COMPLETE | Mapper stubs | Soft |
| French support | Partial | UI strong | Support process | Soft |
| Arabic support | Partial | UI strong | Support process | Soft |
| Hardware warranty | No | MISSING | Process | If marketed |
| Technical support | No | MISSING | Tickets/SLA | Soft for pilot |
| SaaS billing trust | No | PARTIAL | Enforcement | Yes for public charge |

> Can Ostoul credibly charge approximately 200 MAD per vehicle per month for the current product?

**Yes, for controlled pilots only.**

Rationale: the operational telematics + dispatch core delivers customer value comparable to mid-market Moroccan GPS platforms for tracking, history, alerts, and jobs. Broad internet SaaS charging fails on trust (security, seeds, billing enforcement), identity lifecycle, and package claims (scoring, warranty, driver app product).

---

## 18.12 Prioritized remediation backlog

### Phase A: Trust and reliability

| ID | Phase | Priority | Item | Current status | Outcome | Dependencies | Effort | Acceptance criteria |
| -- | ----- | -------- | ---- | -------------- | ------- | ------------ | ------ | ------------------- |
| A1 | A | P0 | Remove/disable prod seed passwords | **Done:** mig `000040` + `cmd/bootstrap` + `make seed` local-only | No default `password` logins | Migrate strategy | S | Security smoke: seed login dead after migrate; bootstrap creates Admin |
| A2 | A | P0 | Require Traccar webhook secret; remove from public API | **Done:** always-401; ingest-http only; non-dev config guard; prod image omits simulate | Spoof-ingest blocked | Deploy topology | S | Webhook without secret → 401; only ingest-http public |
| A3 | A | P0 | Private metrics + API `/ready` | **Done:** metrics on `OSTOUL_METRICS_ADDR`; `/ready` DB ping | Safe scrapes + deploy gates | Network | S | Metrics not world-readable; ready checks DB |
| A4 | A | P0 | WS origin allowlist + CORS policy | **Done:** `OriginPatterns`; CORS middleware; no `InsecureSkipVerify` | Safe realtime | Config | S | Disallowed origin rejected |
| A5 | A | P0 | Login rate limit + status checks | **Done:** `AuthLoginLimiter` + reject non-active status | Abuse resistance | Redis optional | S–M | 429 after N fails; disabled users blocked |
| A6 | A | P0 | Restrict `access_token` query auth | **Done:** SSE `/stream/*` + `/ws/fleet` only | Reduce token leakage | Web stream clients | S | Only SSE/WS accept query token |
| A7 | A | P0 | Billing fail-closed + past_due gate | **Done:** nil billing → 503 in prod; `past_due`/canceled/suspended blocked on core APIs; billing routes exempt; honest Billing UI | Paid access only | Stripe webhooks | M | Nil billing denied in prod; past_due blocked |
| A8 | A | P0 | Tenant-scoped GDPR erase | **Done:** resolve via membership; erase org_users/membership/notifications/audit for one tenant; wipe login only when no remaining memberships; tests | Safe erase | Legal policy | M | Erase cannot affect other tenants |
| A9 | A | P0 | Backups + restore drill | **Done:** `make backup-restore-drill`; local compose smoke recorded in deploy §9 (2026-08-08 PASS); re-run on staging VPS before cutover | Recoverability | S3/ops | M | Documented successful restore |
| A10 | A | P0 | Staging load gate | **Done (local 2026-08-08):** `make load-acceptance` 900s PASS at 100.0/s, 0 errors/dlq. **Staging OPEN:** `make staging-a10` runbook; mark Done only after real staging PASS | Proven scale | Staging env | M | `load-acceptance` green at marketed N |

### Phase B: Financial value

| ID | Phase | Priority | Item | Current status | Outcome | Dependencies | Effort | Acceptance criteria |
| -- | ----- | -------- | ---- | -------------- | ------- | ------------ | ------ | ------------------- |
| B1 | B | P1 | Honest fuel + maintenance UX | Mostly works | Trust in cost features | — | S | No overclaim toasts |
| B2 | B | P1 | Driver scoring v1 | Scaffold | Differentiator | Trip/harsh events | L | Score from events; history report |
| B3 | B | P1 | Scheduled report polish | Exists | CFO-ready emails | SMTP | S | Weekly fleet cost email reliable |
| B4 | B | P2 | Idling / cost rollups | Partial analytics | Savings narrative | Trips | M | Dashboard cost tiles accurate |

### Phase C: Operational differentiation

| ID | Phase | Priority | Item | Current status | Outcome | Dependencies | Effort | Acceptance criteria |
| -- | ----- | -------- | ---- | -------------- | ------- | ------------ | ------ | ------------------- |
| C1 | C | P1 | Driver mobile hardening | Role SPA | Field execution | Auth | M | Driver-only UX; stable PoD offline-tolerant |
| C2 | C | P1 | Public tracking polish | Exists | Customer ETA trust | — | S | noindex, i18n, backoff |
| C3 | C | P2 | Route optimization | Missing | Planning edge | Solver vendor | XL | Optimize stops with measurable ETA gain |
| C4 | C | P1 | Fix onboarding settings dead end | **Done:** `org_profile` → `users` (built view) | Faster onboard | Org profile API | S | org_profile opens real editor |

### Phase D: Enterprise readiness

| ID | Phase | Priority | Item | Current status | Outcome | Dependencies | Effort | Acceptance criteria |
| -- | ----- | -------- | ---- | -------------- | ------- | ------------ | ------ | ------------------- |
| D1 | D | P0 | Signup + org create **or** invite-only positioning | Missing | Honest GTM | Email | M–L | Documented path provisions tenant |
| D2 | D | P0 | Password reset + verify | **Deferred for pilots:** Admin-provisioned via bootstrap/invite (go-live §10); Tier C still needs tokenized reset | Self-serve identity | SMTP | M | Tokenized reset works E2E |
| D3 | D | P0 | Session posture (cookies/CSP) | localStorage JWT; query token SSE/WS-only (A6) | XSS resilience | Web+API | L | XSS cannot exfiltrate session easily |
| D4 | D | P1 | Real MFA or remove badge | **Done (honesty):** MFA column/badge hidden until real challenge | Honest security | — | XS or L | No false MFA claim |
| D5 | D | P1 | Webhook HMAC + seats/quotas | Missing | Enterprise API trust | Billing | M | Signed deliveries; device caps enforced |
| D6 | D | P0 | Legal pages + consent | Missing | Tier C legal | Copy | S | Terms/Privacy on login + track |
| D7 | D | P1 | Narrow Driver RBAC | Broad write | Least privilege | Handlers | M | Driver cannot hit admin mutations |

---

## 18.13 Quick wins

| Win | Effort | Value |
| --- | ------ | ----- |
| Remap onboarding `org_profile` away from dead `settings` | XS | **Done** |
| Remove or hide MFA badge until real | XS | **Done** |
| Billing badge reflects real status; handle checkout return query | S | **Done** |
| Hardcode-fix device signal/battery mapper (or hide fields) | XS | **Done** (null + hide) |
| Restrict Help to customer docs URL | XS | **Done** (`VITE_HELP_URL`, default ostoul-web README) |
| Require webhook secret in non-dev | S | **Done (A2)** |
| Fail closed when billing nil if `ENV=production` | S | **Done (A7)** |
| Reject login for non-active `users.status` | XS | **Done (A5)** |
| ErrorBoundary on web root | S | **Done** |
| i18n remaining English toasts (batch) | M | FR/AR polish |

---

## 18.14 Recommended next implementation milestone

**Milestone name:** Pilot-Trust Gate (Tier A → B) — **local exit complete**; **staging VPS phase in progress**

**Goal:** Make Ostoul safe to sell as a **controlled paid pilot** without claiming public SaaS.

**Scope (ordered)**

1. ~~Prod secrets / no seed logins / webhook secret required / simulate stripped from prod image~~ **(A1 + A2 closed)**  
1b. ~~JWT ≥32 / `sslmode=disable` reject / `AUTO_MIGRATE=false` + `.env.production.example` + `docker-compose.prod.yml`~~ **(closed)**  
2. ~~Metrics private, WS origin allowlist, login rate limit, status-aware login~~ **(A3–A5 closed)**  
3. ~~Billing fail-closed + `past_due` blocked + honest Billing UI~~ **(A7 closed)**  
4. ~~Query-token restriction + ErrorBoundary + nginx security headers + Vite prod build args~~ **(A6 + web hardening closed)**  
5. ~~Onboarding dead-end + MFA badge honesty + device mapper honesty~~ **(closed: org_profile→users; MFA badge hidden; signal/battery null until API reports)**  
6. ~~Backup/restore drill notes + staging smoke checklist~~ **(A9: `make backup-restore-drill`; record result in deploy §9)**  
7. ~~Optional password reset~~ **(skipped for Admin-provisioned pilots; documented in go-live §10)**  
8. ~~Tenant-scoped GDPR erase~~ **(A8 closed)**  
9. ~~Load gate A10~~ **(local compose PASS 2026-08-08; see [scale-500](features/scale-500.md))**  
10. ~~Security + pilot smoke scripts~~ **(`make smoke-security` / `make smoke-pilot`)**  
11. ~~Honesty: Help URL + prod-safe fleet error copy; CI Timescale image~~ **(closed)**  
12. ~~Staging deploy runbook exact commands + Caddy HSTS + JWT rotate notes + Prometheus alert stubs + `make staging-a10`~~ **(docs/scripts closed 2026-08-08; VPS evidence still open)**  

**Still VPS-only (do not mark Done without evidence):**

| Item | Status |
|------|--------|
| `make compose-prod-config` / bootstrap usage | **PASS locally** (2026-08-08) |
| Bring-up on real VPS (`docs/deploy.md` §8) | **Blocked** — needs host + secrets |
| `smoke-security` / `smoke-pilot` on `https://…` | **Blocked** — TLS/HSTS gate |
| A10 staging PASS | **OPEN** — runbook ready (`make staging-a10`) |
| Prometheus scrape + chaos alert fire | **OPEN** — stubs in `deploy/prometheus/alerts.yml` |
| CI lint green on pushed HEAD | **PASS** (2026-08-08) — ostoul-api run success (test/lint/integration/boundaries); ostoul-web build success |
| On-call contacts filled | **OPEN** |

**Out of scope for this milestone:** route optimization, cold-chain, immobilization, driver scoring engine, vertical packs, public self-serve signup.

**Exit criteria**

- ~~Security smoke checklist in go-live plan §11.4 passes on staging~~ **(local PASS 2026-08-08; TLS/HSTS SKIP until VPS edge; https bases now FAIL without HSTS)**  
- ~~Pilot tenant can complete map → trip → alert → job path~~ **(bootstrap Admin API path PASS; empty fleet until devices provisioned; atlas seed path has full data)**  
- ~~Subscription inactive states cannot use core APIs~~ **(A7)**  
- Written go/no-go for first paid pilot customer — **see below**  

### Go / no-go — first paid pilot (2026-08-08)

**GO for a controlled, Admin-provisioned paid pilot (Tier A / small Tier B &lt;100 devices)** when:

- Deploy uses prod compose + real secrets; no `make seed` on the customer DB; first Admin via `make bootstrap`
- Security smoke (`make smoke-security` without `OSTOUL_SMOKE_ALLOW_SEED`) + pilot smoke (`make smoke-pilot` with bootstrap creds) pass on the staging/prod URL
- TLS + HSTS at the edge (Caddy) are configured — **still VPS-only; not verified on local http**
- Customer is told: invite-only (no self-serve signup), no password reset self-serve, JWT in localStorage, no immobilization/cold-chain/route-opt marketing claims

**NO-GO for public SaaS (Tier C)** until signup/verify/reset, session posture, legal pages, deeper GDPR/org offboarding, Stripe dunning, and monitoring/SLO close.

**CONDITIONAL for marketing ≥100 devices / 500@5s:** local A10 **PASS** (100.0/s, 0 errors). Re-run `make load-acceptance` / `make staging-a10` on the staging VPS before promising that capacity in a contract.

**Then:** Tier C SaaS milestone (signup, reset/verify, session posture, legal, GDPR depth, Stripe dunning, load/SLO on staging VPS).

---

## Cross-cutting scores (0–5)

| Dimension | Score | Note |
| --------- | ----: | ---- |
| Backend completeness (fleet core) | 4 | Strong I0–I15 |
| Frontend completeness (fleet core) | 4 | Broad API-wired UI |
| Data-model completeness | 4 | 39 migrations; Timescale |
| Tenant isolation | 4 | Good filters; GDPR erase tenant-scoped (A8) |
| Authorization | 3 | Works; coarse Driver write |
| Test coverage | 3 | Good unit/integration presence; thin web E2E |
| Reliability | 3 | Solid workers; ops gaps |
| Observability | 2 | Metrics exist; exposure + no traces |
| Mobile usability | 2 | Responsive only |
| Integration readiness | 3 | Traccar/Stripe/SSO real; HMAC/etc. gaps |
| Customer usability | 3 | Strong ops UX; honesty gaps |
| Documentation | 4 | Excellent internal docs |

---

## Commands and checks executed

| Command | Result |
| ------- | ------ |
| `go test ./internal/auth/... ./internal/trips/... ./internal/alerts/... ./internal/dispatch/... ./pkg/...` | **PASS** |
| `go test ./test/integration/ -short` | **FAIL setup** — build constraints exclude all files without integration tags/env |
| `npm run typecheck` (ostoul-web) | **PASS** |
| `npm test` (ostoul-web) | **PASS** — 4 files / 23 tests |
| Full compose / load-acceptance / e2e browser | **load-acceptance PASS** (2026-08-08, 900s, 100.0/s); browser e2e not run |

---

## 21. Final decision answers

1. **Compete with Moroccan fleet platforms on core tracking + dispatch?** Yes, for feature depth of map/trips/alerts/jobs.  
2. **Charge ~200 MAD/vehicle broadly today?** Not yet.  
3. **Charge ~200 MAD/vehicle in controlled pilots?** **Yes** for Admin-provisioned Tier A / small fleets after Pilot-Trust Gate (A1–A10 local). Re-run load gate on staging VPS before contracting ≥100 devices.  
4. **Public SaaS Tier C?** No-go until identity, session, billing, legal, and ops gates close.  
5. **Largest product differentiator already in code?** Dispatch + PoD + tracking links + reliability center + FR/AR — not bare GPS.  
6. **Largest false differentiator?** MFA badge, safety score number, IFTA filing appearance, always-green billing.  
7. **Must not market yet:** immobilization, cold-chain, route optimization, warranty program, native driver app, public self-serve.  

---

*End of assessment. Implementation should follow [go-live-plan.md](go-live-plan.md) with gap inventory in [go-live-feature-gaps.md](go-live-feature-gaps.md).*
