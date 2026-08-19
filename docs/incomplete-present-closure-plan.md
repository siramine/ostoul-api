# Incomplete-but-present closure plan

**Status:** complete (W1–W12 done)  
**Created:** 2026-08-12  
**Updated:** 2026-08-13  
**Repos:** ostoul-api + ostoul-web  
**Related:** [README.md](README.md) (doc index) · [go-live-feature-gaps.md](go-live-feature-gaps.md) · [roadmap.md](roadmap.md) · [competitive-implementation-plan.md](competitive-implementation-plan.md) · [architecture.md](architecture.md) · [events.md](events.md)

## 1. Goal

Close every **incomplete-but-present** product surface listed below so Ostoul stops shipping half-wired auth, honesty-thin compliance, soft commercial gates, and scaffold safety/fuel/alert UX.

This is **not** VPS/official deployment, and **not** new vertical wedges (cold-chain, waste, construction, video, HOS/ELD).

### Explicitly out of this plan

| Excluded (per product decision) | Why |
|---------------------------------|-----|
| Rental billing (Stripe invoice items) | Separate commercial track |
| School mobile (SMS OTP, FCM/APNs for parent/driver apps) | Separate O12 follow-up |
| Sentry / error DSN wiring | Ops preference |
| Scale proof (A10 staging / 500-device sign-off) | Ops / validation track |

Also out: Timescale cutover, generated OpenAPI clients, break-glass admin, multi-cluster Kafka, route optimization, video/ADAS, cold-chain as a vertical.

---

## 2. Inventory (in scope)

| # | Area | Today | Done means |
|---|------|-------|------------|
| P1 | **Sessions** | API has `POST /auth/refresh` + rotatable refresh store; **web ignores refresh** and keeps access JWT in `localStorage` | Web stores/rotates refresh; silent re-auth; optional HttpOnly cookie session path; short-lived access tokens |
| P2 | **MFA** | `org_users.mfa` boolean; badge hidden | Real TOTP enroll/verify/challenge on login; recovery codes; badge only when enrolled |
| P3 | **Stream auth** | SSE prefers headers; WS prefers `Sec-WebSocket-Protocol`; **`?access_token=` still accepted** | Query token rejected in production (and default); web never sends it |
| P4 | **Driver scoring** | “Coming soon” UI; display field only | Event-based score pipeline + history + coaching queue; entitlement-gated; no fake numbers |
| P5 | **IFTA / compliance filing** | Crossings + export package; filing not automated | Quarter **workflow** (draft → package → mark submitted → archive); no fake EDI claim |
| P6 | **Device health signals** | **Closed (W6)** — VCS + Traccar attr map; Connectivity/Reliability from VCS only | Canonical Traccar attr map + Connectivity UI always from VCS; unknown → “—” |
| P7 | **Fuel probes L3** | Manual/CSV + analytics; `cap_fuel_probe` catalog flag only | Probe level ingest → tank % / drop events → theft/sudden-drop alerts |
| P8 | **Alerts engine** | Rules: overspeed, idle_timeout, harsh_braking, offline | Expand rule catalog + wire **Web Push** into notification fan-out (org users) |
| P9 | **Manager / driver PWA** | Responsive SPA only | Installable PWA, offline shell, idempotent driver mutations, Web Push |
| P10 | **Trialing UX** | `trialing` ≈ active | Explicit trial period, countdown UX, convert/dunning paths |
| P11 | **Observability traces** | **Closed (W11)** — OTLP/HTTP via `OSTOUL_OTEL_ENDPOINT`; off when unset | OpenTelemetry traces end-to-end (API → worker spans where practical) |
| P12 | **Entitlement softness** | Sold add-ons gated; core/dispatch uneven | **Closed (W12)** — audit matrix + enforce every sold entitlement + `fleet`/`alerts`/`trips`/`dispatch` (D12) |

---

## 3. Locked defaults (override only via explicit decision)

| # | Topic | Default |
|---|--------|---------|
| D1 | Session model | Keep **JSON-body refresh** as primary (already D2 for mobile); web must use it. HttpOnly cookie session is **Phase B** behind `OSTOUL_SESSION_COOKIES=1`, not a rewrite of refresh store |
| D2 | Access TTL | Production default **≤1h**; refresh TTL unchanged (`OSTOUL_JWT_REFRESH_TTL`, default 30d) |
| D3 | MFA | **TOTP** first (RFC 6238). WebAuthn deferred. Enterprise+ or Admin-enforced policy later; MVP = user opt-in + Admin can require for tenant |
| D4 | Stream query JWT | **Reject** `?access_token=` when `OSTOUL_ENV=production`. Non-prod: warn header + metric; remove web fallbacks immediately |
| D5 | Driver scoring | Deterministic event rules (overspeed / harsh / idle) → daily score; **no ML**. Entitlement `driver_safety` (Enterprise) as already sketched in commercial expansion |
| D6 | IFTA | **Workflow + export**, not US electronic filing. Rename UX toward “jurisdiction mileage package” where copy still says IFTA; keep API path `/compliance/ifta/…` for compat or add alias |
| D7 | Fuel L3 | Traccar attribute → normalized `fuel_level_pct` on VCS; drop detection in worker; entitlement stays `fuel_analytics` (Pro+) |
| D8 | Push | **Web Push (VAPID)** for ostoul-web org users. Not school FCM/APNs (excluded). Email/SMS remain |
| D9 | PWA | Single ostoul-web app; role-aware offline queues for **Driver** job/DVIR mutations only in MVP |
| D10 | Trials | `trialing` status + `trial_ends_at` on `subscriptions`; starter entitlements during trial unless Checkout chose a plan |
| D11 | Traces | OpenTelemetry OTLP exporter; off unless `OSTOUL_OTEL_ENDPOINT` set |
| D12 | Entitlements | Enforce `dispatch`, `analytics`, and all sold add-ons. `fleet` / `alerts` / `trips` **also enforce** (all paid plans include them — consistency over “soft by design”) |

---

## 4. Architecture overview

```mermaid
flowchart TB
  subgraph Web["ostoul-web"]
    AUTH[Session: access + refresh]
    MFA[TOTP enroll / challenge]
    PWA[Service worker + offline queue]
    WP[Web Push subscription]
    SCORE[Driver safety UI]
    FUEL[Fuel probe charts]
    TRIAL[Trial banner / Billing]
  end

  subgraph API["ostoul-api"]
    REF[auth refresh + MFA]
    STR[stream/WS auth hard gate]
    SC[scoring service]
    IF[compliance filing workflow]
    AL[alerts worker + rule catalog]
    NT[notifications + webpush]
    FU[fuel probe normalize]
    BILL[subscriptions trialing]
    OTEL[OTel middleware]
  end

  subgraph Workers["cmd/worker"]
    SW[score daily rollup]
    FW[fuel drop / theft]
    AW[alert rules]
    NW[notify fan-out incl webpush]
  end

  AUTH --> REF
  MFA --> REF
  WP --> NT
  PWA --> API
  SCORE --> SC
  FUEL --> FU
  TRIAL --> BILL
  REF --> STR
  AW --> NW
  FW --> AW
  SW --> SC
  API --> OTEL
  Workers --> OTEL
```

---

## 5. Workstreams & sequencing

Do **not** start large event/sensor waves until auth/session honesty (W1–W3) is merged — they reduce XSS blast radius for everything else.

```mermaid
gantt
  title Incomplete-present closure
  dateFormat  YYYY-MM-DD
  section Foundation
  W1 Sessions web+cookies     :w1, 2026-08-13, 8d
  W2 MFA TOTP                 :w2, after w1, 7d
  W3 Stream auth hard gate    :w3, 2026-08-13, 3d
  W12 Entitlement audit       :w12, 2026-08-13, 5d
  section Product honesty
  W5 Compliance filing WF     :w5, after w3, 6d
  W10 Trialing UX             :w10, after w12, 5d
  W6 Device signal map        :w6, 2026-08-18, 5d
  section Event depth
  W8 Alerts + Web Push        :w8, after w1, 10d
  W4 Driver scoring           :w4, after w8, 10d
  W7 Fuel probe L3            :w7, after w6, 12d
  section Clients / platform
  W9 Manager/Driver PWA       :w9, after w8, 12d
  W11 OTel traces             :w11, 2026-08-20, 7d
```

**Parallelism:** W3 + W12 can start immediately. W6 independent. W8 unblocks W4 and W9. W7 after W6. W2 after W1 (login challenge depends on session). W5/W10 after soft commercial gates are clear.

Suggested milestone tags: `IPC-W1` … `IPC-W12` (Incomplete Present Closure).

---

## 6. Wave specs (step-by-step)

### W1 — Sessions (web refresh + cookie option)

**Problem:** API refresh exists; web never calls it → long-lived access JWT in `localStorage` is the real session.

#### Steps

1. **Feature doc** `docs/features/session-refresh-web.md` (approve before code).
2. **API audit:** confirm login/SSO/accept-invite/reset return `refreshToken` + `refreshExpiresIn` for org users; document any gaps.
3. **Web storage:**
   - Persist `ostoul_refresh` (httpOnly cookie path later; for JSON path use `sessionStorage` or memory + `localStorage` refresh **only if** access is ≤1h — prefer memory access + `localStorage` refresh with rotation).
   - Locked default: **access in memory**, **refresh in `localStorage`** until cookie phase; rotate refresh on every `/auth/refresh`.
4. **Client interceptor** (`ostoul-web` `src/lib/api/client.ts`):
   - On 401 (except login/refresh): single-flight `POST /auth/refresh`; retry original; on refresh fail → logout.
5. **Logout:** call existing revoke + clear refresh locally; `POST /auth/revoke-all` remains Admin/user tool.
6. **Phase B cookies** (same wave or fast follow):
   - API sets `Set-Cookie` refresh (Secure, HttpOnly, SameSite=Lax) when `OSTOUL_SESSION_COOKIES=1`.
   - `POST /auth/refresh` accepts cookie **or** body.
   - CSRF: same-site + custom header `X-Ostoul-Requested-With` on mutating routes when cookies on.
7. **Tests:** API refresh rotation already covered — add web unit tests for interceptor; API cookie mode integration test.
8. **OpenAPI / `implemented.md`:** document cookie mode.
9. **Exit:** Fresh login → access expires → UI recovers without re-login; refresh revoked on logout; prod default access TTL ≤1h.

---

### W2 — MFA (TOTP)

**Problem:** MFA is a lying boolean.

#### Steps

1. **Feature doc** `docs/features/mfa-totp.md` + ADR if crypto/storage choices need record.
2. **Migration:** `user_mfa` (`user_id`, `secret_encrypted`, `enabled_at`, `backup_codes_hash[]`) — do **not** reuse `org_users.mfa` as source of truth; keep column as derived/cache or drop from API.
3. **Encrypt secrets** with existing platform crypto (`OSTOUL_TOKEN_ENCRYPTION_KEY` or equivalent); fail closed in production if unset.
4. **API:**
   - `POST /auth/mfa/totp/setup` → otpauth URI + QR payload
   - `POST /auth/mfa/totp/confirm` → enables + returns backup codes once
   - `POST /auth/mfa/totp/disable` (password or backup)
   - Login flow: if MFA enabled → `mfa_required` intermediate token (short TTL) → `POST /auth/mfa/totp/verify` → full access+refresh
5. **Tenant policy (MVP):** `tenants.mfa_required` bool (Admin); enforce on password login (SSO may skip if IdP MFA trusted — document).
6. **Web:** Settings → Security enroll UI; login challenge screen; Users list badge **only if** `mfaEnabled`.
7. **Audit:** `auth.mfa_enable`, `auth.mfa_disable`, `auth.mfa_challenge_ok/fail`.
8. **Rate limit** verify endpoint.
9. **Exit:** Enrolled user cannot complete password login without TOTP; badge honest; backup codes work once.

---

### W3 — Stream / WS query-token hard gate

**Problem:** JWT in query strings leaks via logs, history, Referer.

#### Steps

1. **API:** When `OSTOUL_ENV=production` (or `OSTOUL_ALLOW_QUERY_ACCESS_TOKEN=false` default outside development), reject streams/WS that only present `?access_token=`.
2. **Metrics:** `auth_query_token_rejected_total`, `auth_query_token_accepted_total` (non-prod).
3. **Web:** Remove WS query fallback in `fleetSocket.ts`; SSE already header-based — verify alerts/positions/school parent streams used by **web** (school native apps out of scope; parent EventSource may still need query — **gate:** allow query **only** for `aud=school_parent` public EventSource until school follow-up, or document temporary exception).
4. **Locked decision for school parent SSE:** keep `?access_token=` **only** on `/school/parent/.../stream` until school mobile plan owns cookie/EventSource fix; all **org** fleet streams deny query in prod.
5. **Exit:** Org fleet SSE/WS work with headers/protocol only; production rejects org query JWT; tests cover both.

---

### W4 — Driver scoring (real engine)

**Problem:** Safety score is scaffold / coming-soon.

#### Steps

1. **Feature doc** `docs/features/driver-safety-scoring.md`.
2. **Entitlement:** add `driver_safety` to Enterprise in `PlanEntitlements` (commercial expansion already proposed).
3. **Migration:**
   - `driver_score_daily` (`tenant_id`, `driver_id`, `date`, `score`, `components` JSONB)
   - `driver_coaching_items` (`id`, `tenant_id`, `driver_id`, `alert_id?`, `status`, `notes`, …)
4. **Worker:** consume alert events / trip harsh signals → update rolling components; nightly normalize 0–100.
5. **API:** `GET /drivers/{id}/safety`, `GET /drivers/{id}/safety/history`, `GET|PATCH /coaching/…`.
6. **Web:** replace coming-soon with history chart + coaching queue; hide entirely without entitlement.
7. **Events:** document `driver.score.updated`, `driver.coaching.created` in `events.md`.
8. **Exit:** Seeded harsh/overspeed events move score; no static fake `safetyScore` from catalog; Viewer read / Manager write coaching.

---

### W5 — Compliance filing workflow (IFTA honesty → real process)

**Problem:** Export exists; “filing” does not.

#### Steps

1. **Feature doc** `docs/features/compliance-filing-workflow.md`.
2. **Product copy:** CTAs = “Create quarter package” / “Mark submitted”; never “File with authority” unless a real integration exists.
3. **Migration:** `compliance_filings` (`id`, `tenant_id`, `period_start`, `period_end`, `status` draft|packaged|submitted|archived, `export_artifact_id`, `submitted_at`, `external_ref`, `notes`).
4. **API:**
   - `POST /compliance/filings` (period)
   - `POST /compliance/filings/{id}/package` → reuse export worker → artifact
   - `POST /compliance/filings/{id}/submit` → status + optional `externalRef` (manual authority confirmation)
   - `GET /compliance/filings`
5. **Web:** Compliance view status machine; list filings; download package.
6. **Entitlement:** reuse compliance surface (Viewer+ read; Write for mutations). No new entitlement required unless you want `compliance_workspace` (Enterprise) — **default:** Professional+ same as current compliance pages.
7. **Exit:** Operator can prove a quarter package was generated and marked submitted with audit trail; no EDI claim.

---

### W6 — Device health signal / battery completeness

**Problem:** Columns and Reliability MVP exist; mapper coverage and UI honesty still uneven.

#### Steps

1. **Inventory Traccar attribute keys** actually seen (Teltonika, etc.) → expand `attributeFloat` / `attributeBool` aliases in `internal/vehicles/postgres/state.go`.
2. **Device Connectivity / list:** read `gsm_signal`, `battery_pct`, `ext_power` from VCS/reliability API only — never invent client-side.
3. **Null honesty:** UI shows “—” + last `diag_updated_at`; install “refresh signals” already exists — ensure list path uses same source.
4. **Tests:** golden attribute maps per popular model in catalogue notes.
5. **Optional:** diagnostic event when battery drops below threshold (feeds W8).
6. **Exit:** With attrs present, Reliability + device detail show real values; without attrs, no fabricated %.

---

### W7 — Fuel probes (Level 3)

**Problem:** Fuel is manual/CSV; probe capability is catalog-only.

#### Steps

1. **Feature doc** `docs/features/fuel-probes.md` (event/sensor track — allowed here).
2. **Normalize** probe attributes → `vehicle_current_state.fuel_level_pct` (+ `fuel_level_updated_at`) migration.
3. **Ingest path:** extend position apply (same place as battery/gsm).
4. **Worker:** sudden drop detection (configurable % in window) → alert type `fuel_sudden_drop` / event `fuel.probe.drop`.
5. **API:** `GET /fuel/probe/series?vehicleId=&from=&to=` (bucket from positions or dedicated samples table if volume requires).
6. **Web:** Fuel analytics panel “Tank level”; theft tip when drop alert fires.
7. **Gate:** device model `cap_fuel_probe` + entitlement `fuel_analytics`.
8. **Exit:** Simulated/probe attr drop creates alert + series point; vehicles without probe unchanged.

---

### W8 — Alerts engine depth + Web Push fan-out

**Problem:** Limited rules; push channel absent for org web users.

#### Steps

1. **Feature doc** `docs/features/alert-rules-webpush.md`.
2. **Rule catalog expansion (MVP set):**
   - Existing: overspeed, idle_timeout, harsh_braking, offline
   - Add: `geofence_enter` / `geofence_exit` as **configurable rules** (today partly event-driven — unify), `battery_low`, `fuel_sudden_drop` (from W7), `ext_power_lost`
3. **API:** CRUD already exists for rules — extend allowed `ruleType` validation + web form options.
4. **Web Push:**
   - Migration `web_push_subscriptions` (`user_id`, `tenant_id`, endpoint, keys, user_agent)
   - `POST /auth/me/web-push` register / `DELETE` unregister
   - VAPID keys via env; no-op sender if unset (same pattern as SMS)
5. **Notifications worker:** channel `webpush` alongside email/sms/in_app; honor prefs on `/auth/me`.
6. **Tests:** rule type matrix; webpush send mocked.
7. **Exit:** New rule types create alerts; enabled webpush user receives push on overspeed in supporting browsers; unset VAPID → in_app/email only.

---

### W9 — Manager / Driver PWA (offline)

**Problem:** Mobile = responsive desktop app.

#### Steps

1. **Feature doc** `docs/features/ops-pwa.md`.
2. **Vite PWA** (or equivalent): service worker, manifest, icons; `npm` build emits SW.
3. **Offline shell:** cache app shell + last localization pack; show offline banner.
4. **Driver mutation queue:** DVIR / job status updates with **idempotency keys** (extend API if needed — commercial expansion already flagged this).
5. **Background sync** best-effort; conflict policy: server wins + toast.
6. **Web Push permission** prompt in-app (ties to W8).
7. **Do not** build separate native apps in this wave.
8. **Exit:** Install on Android Chrome; Driver can complete a queued status change offline and sync when online; Manager install works read-mostly.

---

### W10 — Trialing product UX

**Problem:** `trialing` is silently active.

#### Steps

1. **Feature doc** `docs/features/billing-trials.md`.
2. **Schema:** `subscriptions.trial_ends_at` (timestamptz nullable); status `trialing` set via admin `PATCH /billing/plan` or Stripe `customer.subscription.*`.
3. **API:** `GET /billing/subscription` returns `trialEndsAt`, `trialDaysLeft`.
4. **Behavior:**
   - While `trialing` and before end → entitlements of selected plan (or Professional default — **locked:** plan selected at checkout / admin).
   - At end without convert → status `canceled` or `expired` + `subscription_inactive` gate (same as today).
5. **Web:** Billing + topbar trial banner; CTA Checkout / contact.
6. **Stripe:** map `trialing` from subscription status webhook (if not already).
7. **Exit:** Trial tenant sees countdown; after end without pay, core APIs 403 `subscription_inactive`; billing routes still reachable.

---

### W11 — OpenTelemetry traces

**Problem:** Metrics without distributed traces.

#### Steps

1. **ADR** short note or extend observability feature doc `docs/features/otel-tracing.md`.
2. **API + worker + ingest-http:** OTel SDK; W3C `traceparent` propagation.
3. **Spans:** HTTP server, DB (`pgx` interceptor if low-cost), Kafka publish/consume (where practical).
4. **Export:** OTLP HTTP/gRPC to `OSTOUL_OTEL_ENDPOINT`; disabled when unset.
5. **Do not** require Jaeger in default compose — document optional profile.
6. **Exit:** One login → DB query visible in collector when endpoint configured; zero behavior change when unset.

---

### W12 — Entitlement enforcement audit

**Problem:** Soft gates undermine packaging.

#### Steps

1. **Generate matrix:** entitlement → routes/handlers (script or doc table in `docs/api/entitlement-matrix.md`).
2. **Enforce** `requireEntitlement` on every matching handler for:  
   `dispatch`, `analytics`, `exports`, `api_keys`, `sso`, `ota`, `gdpr`, `reliability`, `tracking_links`, `scheduled_reports`, `fuel_analytics`, `onboarding`, `install_workflow`, `hardware_stock`, `warranty`, `support`, `branches`, `custom_roles`, `maintenance_depth`, `driver_compliance`, `dispatch_ops`, `hardware_catalog`, `org_branding`, `saved_views`, `data_governance`, `rental`, `school_transport`, `immobilize`, plus new `driver_safety`.
3. **Also enforce** `fleet`, `alerts`, `trips` on their route groups (D12).
4. **Web:** nav/actions already entitlement-aware — align empty states with new 403s.
5. **Tests:** table-driven starter vs pro denial for each sold flag.
6. **Exit:** Matrix committed; CI test fails if a registered gated path lacks check (lightweight lint or test helper).

---

## 7. Cross-cutting engineering rules

1. Feature doc (`docs/features/…`) **approved** before implementation PR for each wave (W3 may be a short ADR-style note).
2. Every new mutation: **audit** + tenant isolation tests.
3. Events: update [events.md](events.md) in the same PR as first producer.
4. Entitlements: update `internal/billing/billing.go` + web entitlement maps together.
5. OpenAPI + [api/implemented.md](api/implemented.md) in the same PR as handlers.
6. Web: en/fr/ar strings for user-visible copy.
7. No Redis, no new microservice, no school FCM in this plan.
8. Prefer additive migrations; no destructive drops without restore note.

---

## 8. Definition of done (program)

All must be true:

- [x] W1–W12 Exit criteria met on master (or release branch)
- [x] No coming-soon driver safety when `driver_safety` entitled; hidden otherwise
- [x] MFA badge only for enrolled users
- [x] Production org streams reject `?access_token=`
- [x] Web survives access-token expiry via refresh
- [x] Compliance filing statuses exist end-to-end
- [x] Fuel probe drop → alert path demoable on seed/sim
- [x] Web Push optional path documented; works when VAPID set
- [x] PWA installable; Driver offline queue happy path
- [x] Trial banner + expiry behavior demoable
- [x] OTel optional path documented
- [x] Entitlement matrix + enforcement tests green
- [x] Assessment / go-live gaps updated to close corresponding rows

---

## 9. Suggested PR slicing

| PR slice | Waves | Notes |
|---------|-------|-------|
| `ipc/w3-stream-auth` | W3 | Small, merge first |
| `ipc/w12-entitlements` | W12 | Can parallel W3 |
| `ipc/w1-sessions` | W1 | Web + API cookie flag |
| `ipc/w2-mfa` | W2 | After W1 |
| `ipc/w5-filings` | W5 | CRUD + export link |
| `ipc/w10-trials` | W10 | Billing only |
| `ipc/w6-device-signals` | W6 | Mapper + UI |
| `ipc/w8-alerts-webpush` | W8 | Rules + VAPID |
| `ipc/w4-scoring` | W4 | Needs alert events |
| `ipc/w7-fuel-probes` | W7 | Sensor path |
| `ipc/w9-pwa` | W9 | After webpush |
| `ipc/w11-otel` | W11 | Independent anytime after W1 |

---

## 10. Open questions

1. **Cookie SameSite / custom domain:** if API and web are on different sites, cookie session needs shared parent domain or proxy — confirm deploy topology before enabling Phase B.
2. **MFA + SSO:** skip TOTP when IdP asserts `amr`/`acr`, or always require Ostoul MFA for Admin?
3. **IFTA naming:** keep `/compliance/ifta` paths for Morocco mileage packages, or rename to `/compliance/jurisdictions` with redirect?
4. **Scoring weights:** product defaults for overspeed vs harsh vs idle (lock in feature doc).
5. **PWA offline scope:** Driver-only queue vs also Dispatcher job create — **locked Driver-only (Q5 / D9)** in [ops-pwa.md](features/ops-pwa.md).

Resolve in feature docs before coding the affected wave.

---

## 11. Tracking

| Wave | Status | Feature doc | Notes |
|------|--------|-------------|-------|
| W1 Sessions | done | session-refresh-web.md | Web memory access + localStorage refresh + 401 interceptor; Phase B cookies behind OSTOUL_SESSION_COOKIES |
| W2 MFA TOTP | done | mfa-totp.md | user_mfa + tenant mfa_required; setup/confirm/disable/verify; web enroll + challenge; badge from enrollment |
| W3 Stream auth | done | (short note OK) | Org query JWT hard gate + metrics; school parent exception |
| W4 Driver scoring | done | driver-safety-scoring.md | Daily event-count score + coaching; Enterprise `driver_safety` |
| W5 Compliance filings | done | compliance-filing-workflow.md | draft→package→submit→archive; export_jobs ifta artifact; no EDI |
| W6 Device signals | done | fleet-reliability.md | Traccar attr aliases + VCS on devices/reliability; Connectivity null → — |
| W7 Fuel probes | done | fuel-probes.md | VCS fuel_level_pct + worker fuel_sudden_drop / fuel.probe.drop + GET /fuel/probe/series |
| W8 Alerts + Web Push | done | alert-rules-webpush.md | Rule catalog + VAPID webpush fan-out; geofence rule-gated; fuel_sudden_drop eval in W7 |
| W9 Ops PWA | done | ops-pwa.md | vite-plugin-pwa + IndexedDB Driver queue (job status/DVIR) + offline banner; Web Push via PWA SW |
| W10 Trials | done | billing-trials.md | trial_ends_at + countdown API; expire→subscription_inactive; Billing + shell banner CTAs |
| W11 OTel | done | [otel-tracing.md](features/otel-tracing.md) | OTLP/HTTP; api/worker/ingest-http; optional compose profile `otel` |
| W12 Entitlements | done | entitlement-matrix.md | Enforce core fleet/alerts/trips/dispatch + sold add-ons; denial + registration lint tests |

Update status in place: `planned` → `doing` → `done`.
