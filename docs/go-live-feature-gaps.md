# Ostoul go-live feature gaps

Tier-aware inventory of what is missing or weak for shipping **ostoul-api** + **ostoul-web**. Complements the execution checklist in [go-live-plan.md](go-live-plan.md) — this file is the **gap analysis**; that file is the **how-to-close** checklist.

**Related product expansion (not go-live blockers):** high-value **CRUD-only** package gaps (inventory, warranty, support tickets, branches) are tracked in [ops-crud-commercial-expansion.md](ops-crud-commercial-expansion.md) — intentionally **no** telemetry/event-bus work.

| Doc | Role |
|-----|------|
| [go-live-plan.md](go-live-plan.md) | Ordered engineering/ops checklist |
| **This file** | What is missing / weak, with evidence, severity, and blocking tiers |
| [deploy.md](deploy.md) | Single-VPS prod deploy runbook (config, paid services, cutover) |
| [roadmap.md](roadmap.md) Deferred | Long-term backlog (non-blocking unless marketed) |
| [README.md](README.md) | Doc index — start here for agents |

**Primary bar: Tier C — Public SaaS** (self-serve, internet-facing). Gaps are tagged A / B / C. Unless noted, “blocks go-live” means **blocks Tier C**.

| Tier | Audience | Bar |
|------|----------|-----|
| **A** | Private pilot, VPN / allowlist | Real secrets, no seed logins, TLS, backups, smoke path |
| **B** | Real customers, small fleet | A + full CI, CORS/WS allowlist, auth rate limits, monitoring, retention, prod tiles, runbook |
| **C** | Public SaaS | B + self-serve identity, payment lifecycle, hardened sessions, legal, load/SLO/on-call |

Related: [api/implemented.md](api/implemented.md) · [architecture](architecture.md) · [deploy.md](deploy.md) · [competitive-implementation-plan.md](competitive-implementation-plan.md) · [docs index](README.md) · web `README.md`

---

## Executive summary (Tier C)

Core fleet product (I0–I15) is **feature-complete for Fleet Control**. Public SaaS is **not** ready. Gaps fall into three bands:

1. **Must close for any internet deployment** — CI, seed passwords, secrets/deploy, Traccar/webhook exposure, WS origin, login abuse controls, backups.
2. **Must close for Tier C specifically** — signup + org create, password reset/verify, session posture (cookies or CSP), billing lifecycle (`past_due`, seats), legal/consent, Stripe live, load/SLO drills.
3. **Looks done but is incomplete or dishonest** — invite without email token. *(Help → customer docs URL; MFA badge hidden; billing status honest; onboarding `org_profile` remapped; GDPR erase tenant-scoped for Pilot-Trust A8; fleet error copy no longer mentions `make seed`.)*

OpenAPI remaining stubs for I0–I15: **none**. Risk is behavioral / ops / SaaS product surface, not missing CRUD handlers.

---

## Baseline (what is live today)

**API:** JWT login + SSO/SCIM, plan entitlements + Stripe Checkout/Portal (or admin plan patch), fleets/vehicles/devices/positions, Traccar → Kafka workers, alerts/rules, dispatch/POD/public tracking, geofences, OTA, webhooks/API keys/exports, GDPR request artifacts, onboarding CSV, reliability, fuel, installations, reports, RBAC, DLQ admin, `/metrics`. Inventory: [implemented.md](api/implemented.md).

**Web:** Login + SSO, overview/live map, jobs/POD/tracking, trips/alerts/catalog, admin screens, billing UI, SSO/SCIM UI, onboarding, i18n en/fr/ar + RTL. API-only (no mock fallbacks).

**Not this product:** marketplace booking, hosts, venues, guest checkout. Closest external surfaces: Jobs, public `/t/:token`, SaaS Billing.

---

## Severity legend

| Severity | Meaning |
|----------|---------|
| **Blocker** | Must close before calling that tier live |
| **Hardening** | Unsafe to skip on the public internet / expected for the tier |
| **Sold-feature** | Blocks only if that capability is marketed |
| **Embarrassing** | Ships as if complete; wrong or dead UX under real customers |
| **Deferred** | Roadmap backlog; non-blocking unless marketed |

---

## Priority Tier C blocker list

Ordered for engineering focus (not a full execution sequence — see go-live-plan §14).

| # | Gap | Area |
|---|-----|------|
| 1 | Migration seed users with password `password` | Ops / safety |
| 2 | ~~API CI red (Timescale integration, boundaries, lint)~~ **(green 2026-08-08)** | Ops |
| 3 | ~~No prod deploy path / weak prod config~~ **(prod compose + JWT/sslmode/AUTO_MIGRATE guards closed)** | Ops |
| 4 | ~~No org/tenant create + no self-serve signup~~ **(D1 closed)** | Identity / SaaS |
| 5 | ~~No password reset, email verify, change-password~~ **(D2 closed)** | Identity |
| 6 | JWT in `localStorage` — **CSP + 401→login closed (D3 interim)**; **access TTL configurable / shorter default outside dev**; HttpOnly cookies + refresh rotation deferred | Session / XSS |
| 7 | ~~Public track / login limiter in-process only~~ **(Postgres shared limiter, 000042)** | Abuse |
| 8 | ~~WS `InsecureSkipVerify`; no CORS; `/metrics` public~~ **(A3–A5 closed)** | Security |
| 9 | ~~Traccar webhook on API / skippable secret; simulate in prod image~~ **(A2 closed)** | Ingest |
| 10 | ~~Billing: `past_due` still entitled; nil billing → Enterprise~~ **(A7 closed)** | Commercial |
| 11 | ~~No seats/device limits, no trial/dunning webhooks~~ **(D5: plan caps + payment_succeeded/failed)** | Commercial |
| 12 | ~~Web: ErrorBoundary, nginx headers, Dockerfile Vite args~~ **(closed)**; ~~legal/privacy/cookies~~ **(D6 closed)** | Web / legal |
| 13 | ~~GDPR erase without tenant scope~~ **(A8)**; ~~org offboarding / deeper erase~~ **(tenant: + `/orgs/offboard`)** | Compliance |
| 14 | ~~Load gate (A10) local PASS~~; ~~JWT-rotate procedure documented (deploy §10.1)~~; ~~Prometheus alert stubs~~; SLO scrape/chaos + A10 staging still open; ~~restore drill runnable (A9)~~ | Validation |
| 15 | ~~Invite email token still missing~~ **(accept-invite + SMTP invite)**; MFA/onboarding/billing honesty largely closed | Product honesty |

---

## 1. Ops / ship safety (all tiers)

| Gap | Evidence | Severity | Blocks | Close via |
|-----|----------|----------|--------|-----------|
| API CI: integration uses `postgres:16-alpine` vs Timescale migrations; lint red historically | `.github/workflows/ci.yml`; go-live §2 | **Closed (2026-08-08):** Timescale image + migrations path fix + lint green on master | — | go-live §2 |
| Seeds in schema migrations (`password` bcrypt) | Historic Ups in `000004`/`000011`/`000020`; **purged by `000040`**; local via `make seed` | Closed (A1) | A,B,C | go-live §3 |
| First Admin bootstrap = migration seeds (no CLI/flag path documented as implemented) | **`cmd/bootstrap` / `make bootstrap`** | Closed (A1) | A,B,C | Phase 10 bootstrap |
| Prod compose missing; compose = dev secrets (`docs/deploy.md` runbook exists) | [deploy.md](deploy.md); **`deploy/docker/docker-compose.prod.yml`** + `.env.production.example` | Closed | A,B,C | go-live §5 |
| Prod config: JWT/`sslmode`/`AUTO_MIGRATE` still weak beyond webhook secret | **Closed:** short JWT, `sslmode=disable`, `AUTO_MIGRATE=true` rejected in production (break-glass flags) | Closed | A,B,C | go-live §4 |
| `ostoul-simulate` in API prod Dockerfile | **`Dockerfile.api` `prod` target omits it; `dev` + compose profile `sim` keep it** | Closed (A2) | A,B,C | go-live §5.2 |
| Kafka UI / Traccar `DATABASE_REGISTER_UNKNOWN` / Keycloak `start-dev` | **prod compose:** no kafka-ui/sim/keycloak; Traccar `REGISTER_UNKNOWN=false` | Closed (prod path) | A,B,C | Prod compose |
| Process topology documented; prod compose / topic-init still to wire | [deploy.md](deploy.md) §2.3; **`docker-compose.prod.yml`** with kafka-init + migrate | Closed | A,B,C | Ship prod compose |
| Backups + restore drill + prune cron + S3 for POD/GDPR | **`make backup-restore-drill`**; cron + S3 still ops | Partial (A9 drill) | A,B,C | §7 |
| Stripe/OIDC/S3 vars incomplete in `.env.example`; Stripe URL **defaults** `localhost:5173` | Dev defaults OK; **prod + Stripe configured rejects localhost URLs** | **Closed (prod guard)** | — | Live keys still ops |

---

## 2. Auth / identity / session (Tier C core)

| Gap | Evidence | Severity | Blocks | Close via |
|-----|----------|----------|--------|-----------|
| ~~No self-serve signup / register~~ | `POST /auth/signup` + `LoginView` signup | **Closed (D1)** | — | — |
| ~~No `POST` org/tenant create~~ | Signup creates tenant + Admin (`bootstrap.PublicSignup`) | **Closed (D1)** | — | Ops `make bootstrap` retained |
| ~~No password reset / forgot-password~~ | `POST /auth/forgot-password` + `/auth/reset-password` + `/auth/reset` UI | **Closed (D2)** | — | SMTP required for mail |
| ~~No email verification~~ | `email_verified_at` + verify token; login rejects unverified | **Closed (D2)** | — | Auto-verify when SMTP unset (dev) |
| ~~No authenticated change-password~~ | `POST /auth/change-password` + App Settings | **Closed (D2)** | — | — |
| **`Login` rejects non-`active` `users.status`** | `internal/auth/auth.go` `Login` | **Closed (A5)** | — | — |
| ~~Invite empty password / no token~~ | `auth_tokens` invite + email on create; `/auth/accept-invite` | **Closed (gap #15)** | — | SMTP for mail |
| MFA boolean writable / display-only; no TOTP/WebAuthn challenge | **Closed (IPC W2)** — TOTP enroll/verify + recovery codes; badge only when enrolled; WebAuthn deferred | **Closed** | — | — |
| Access token only; configurable TTL via `OSTOUL_JWT_TTL` (default **24h** development / **1h** otherwise); **no refresh tokens** | **Closed (IPC W1)** — refresh rotation + web interceptor; Phase B cookies behind `OSTOUL_SESSION_COOKIES` | **Closed** (refresh); cookie Phase B optional | — | — |
| No HttpOnly cookie session — **CSP + 401→login accepted** | `nginx.conf` CSP; `onUnauthorized` → login shell | **Closed (D3 interim)** | — | HttpOnly cookies still optional hardening |
| JWT accepted from **`?access_token=` on SSE/WS paths only** | `allowsQueryAccessToken` + env gate in `handler.go` | **Closed (A6 + IPC W3)** | Org query JWT rejected in production; non-prod `OSTOUL_ALLOW_QUERY_ACCESS_TOKEN` (default off outside development); school parent `/live/stream` temporary exception |
| Web: JWT in `localStorage` (residual XSS) | **Partial (IPC W1):** access in memory; refresh in `localStorage` until cookie Phase B | Hardening | C | Enable `OSTOUL_SESSION_COOKIES` when topology allows |
| Web/SSE/WS also put token in query string | **Closed (IPC W3):** web SSE header-only; WS `Sec-WebSocket-Protocol` only (no query fallback) | **Closed** | — | — |
| ~~Login/SSO + public track in-process only~~ | Postgres `rate_limit_hits` shared limiter (`000042`) | **Closed (gap #7)** | — | — |
| ~~Web 401 does not force login shell~~ | `onUnauthorized` in `OstoulProvider` | **Closed (D3)** | — | — |
| ~~Avatar click = instant logout (no account menu)~~ | Topbar account menu (settings / org profile / change password / sign out) | **Closed** | — | — |

| SSO return only handled on `/`; no deep-link restore | `LoginView.tsx` + `lib/auth/returnUrl` allowlist + sessionStorage restore | **Closed** | — | — |
| Cross-tenant break-glass | roadmap Deferred | Deferred | — | Out |

---

## 3. Security / multi-tenant exposure

| Gap | Evidence | Severity | Blocks | Close via |
|-----|----------|----------|--------|-----------|
| WS origin allowlist (`OriginPatterns`; no `InsecureSkipVerify`) | `phase4.go` + `OSTOUL_WS_ALLOWED_ORIGINS` | **Closed (A4)** | — | — |
| CORS allowlist middleware | `httpx.CORS` + `OSTOUL_CORS_ALLOWED_ORIGINS` | **Closed (A4)** | — | — |
| **`GET /metrics` on private `OSTOUL_METRICS_ADDR` only** | `cmd/api` ServeMetrics | **Closed (A3)** | — | — |
| Traccar webhook on API; auth skipped if secret empty | **Closed (A2):** ingest-http only; secret always required (401); non-dev rejects empty/`dev-webhook-secret` | Closed (A2) | A,B,C | Require secret; do not expose on public API |
| `RoleDriver` has `PermWrite` (same mutation class as Dispatcher for `withWrite`) | `PermDriverWrite` for driver-safe routes; Drivers no longer get `PermWrite` | **Closed** | — | — |
| API key scopes free-form; empty → read; `admin` → full admin | Allowlist `read`/`write`/`admin` in `ValidateAPIKeyScopes` | **Closed** | — | — |
| Outbound webhooks: no HMAC signature; failed retries re-queue without backoff | HMAC `X-Ostoul-Signature`; `next_attempt_at` backoff; `lastError` on deliveries (`000043`) | **Closed** | — | — |
| SSO `client_secret` stored plaintext in DB | AES-GCM `enc:v1:` via `OSTOUL_SECRETS_KEY` | **Closed** | — | — |
| API `/health` liveness; `/ready` Postgres ping | `handler.health` / `handler.ready` | **Closed (A3)** | — | — |
| Audit gaps: no audit on login/logout, billing mutations, device configure/reboot | `auth.login`/`logout`, `billing.*`, `device.configure`/`reboot` | **Closed** | — | — |
| i18n `escapeValue: false`; `dangerouslySetInnerHTML` in icons | React escapes JSX (escapeValue false intentional); Icon strips caller `dangerouslySetInnerHTML` / children — catalog paths only | **Closed** (hardening) | — | Full JSX icon tree optional |
| Untrusted `window.location` to SSO/Stripe URLs without domain allowlist | `redirectHosts.ts` allowlists in LoginView / BillingView | **Closed** | — | — |

---

## 4. Billing / SaaS commercial lifecycle

| Gap | Evidence | Severity | Blocks | Close via |
|-----|----------|----------|--------|-----------|
| `Require` blocks `canceled` / `suspended` / **`past_due`**; core routes gated via `requireActiveSubscription` | `billing/postgres/service.go`; `handler.require` | **Closed (A7)** | — | — |
| Core entitlements soft on plan features (fleet/alerts/trips/dispatch) | **Closed (IPC W12)** — `with*Ent` / `requireDispatch` enforce core flags; sold add-ons already gated; matrix in [entitlement-matrix.md](api/entitlement-matrix.md); starter vs pro denial + gate coverage tests | **Closed** | — | — |
| Billing nil / unset → **503 in production**; Enterprise fake only in non-prod | `commercial.go` | **Closed (A7)** | — | — |
| `PATCH /billing/plan` always available to Admin (Stripe bypass) | Stripe live → break-glass only (`OSTOUL_ALLOW_BILLING_PLAN_PATCH` + `X-Ostoul-Break-Glass: billing-plan`) + audit | **Closed** | — | — |
| No seat / device / user limits | `billing.PlanLimits` + createVehicle/Device/OrgUser quotas | **Closed (D5)** | — | — |
| No trial / `trialing` product logic | **Closed (IPC W10)** — `trial_ends_at` + countdown + expire→`subscription_inactive`; Billing/shell banners | **Closed** | — | — |
| ~~Stripe webhook ignores payment_failed~~ | `invoice.payment_failed` → `past_due`; `invoice.payment_succeeded` → `active` | **Closed (D5)** | — | — |
| Web Billing: status badge **always green**; checkout `?success|cancel` ignored | Status-aware + return handling | **Closed** (earlier honesty) | — | — |
| ~~Entitlements shown as raw API strings~~ | `BillingView` + `lib/billing/labels` (en/fr/ar) | **Closed** | — | — |
| Stripe live keys + prod portal URLs | env; **prod rejects localhost Stripe URLs** when Stripe configured | **Closed (config guard)** | Live keys still ops | go-live §9 |

---

## 5. Compliance / data

| Gap | Evidence | Severity | Blocks | Close via |
|-----|----------|----------|--------|-----------|
| GDPR **erase** shallow… | **Closed (A8)** + deeper tenant erase (`tenant:` subject) | **Closed (gap #13 deep)** | — | Positions rows retained (attrs scrubbed); trips deleted on tenant erase |
| ~~No whole-org / account deletion~~ | `POST /api/v1/orgs/offboard` → GDPR `tenant:{id}` | **Closed (gap #13)** | — | — |
| Export of unknown subject can still “complete” | Fail-closed in `buildExport` (user/driver/tenant only) | **Closed** | — | — |
| ~~No consent / terms acceptance **records**~~ | `consent_acceptances` + signup `acceptTerms` (terms+privacy versions) + web checkbox (en/fr/ar) | **Closed** | — | — |
| ~~Web: no Terms, Privacy, cookie links~~ | `/legal/terms`, `/legal/privacy`, footers on login + `/t/:token` | **Closed (D6)** | — | — |
| Google Fonts CDN in `index.html` (third-party without consent/CSP) | Self-hosted `@fontsource` Inter + Source Serif 4; CDN removed | **Closed** | — | — |
| Retention: per-tenant days + legal hold; Timescale global drop removed (`000111`); prune skips hold | mig `000057`/`000111`; `cmd/prune-telemetry` | **Closed** (TSO S6) | — | [soft-delete-retention.md](features/soft-delete-retention.md), [telemetry-storage-optimization.md](features/telemetry-storage-optimization.md) |

---

## 6. Web product honesty / UX gaps

| Gap | Evidence | Severity | Blocks | Close via |
|-----|----------|----------|--------|-----------|
| No ErrorBoundary → white screen on render errors | `ErrorBoundary` in `main.tsx` | **Closed** | — | — |
| nginx: no CSP / HSTS / frame / referrer headers | `nginx.conf` security headers (+ HSTS at TLS edge) | **Closed** | — | — |
| Dockerfile: **no Vite build args** → forever default map/`/api/v1` | Dockerfile `ARG VITE_*` + vite prod fail-closed | **Closed** | — | — |
| `VITE_API_BASE_URL` localhost fallback (SCIM) | Prod build fail-closed; SCIM base from env/origin; placeholders use `api.example.com` | **Closed** | — | — |
| Onboarding **`org_profile` → org profile editor** (was remapped to `users`) | `OnboardingView` + `App.openOrgProfile` | **Closed** | — | — |
| ~~No org profile PATCH UI (`listOrgs` only)~~ | `PATCH /orgs` + org profile form (account menu + onboarding) | **Closed** | — | — |
| Help button opens **internal GitHub roadmap** | `App.tsx` → `VITE_HELP_URL` (default ostoul-web README) | **Closed** | — | — |
| Prod error copy still mentions `make seed` | `OstoulProvider.tsx` + i18n | **Closed** (customer-safe copy) | — | — |
| ~~Public track: no `robots`/noindex, English POD labels, silent errors, endless 20s poll~~ | `robots.txt` + noindex meta; POD i18n; error surfacing; poll backoff | **Closed** | — | — |
| No favicon / `public/` assets | `public/favicon.svg` + index link | **Closed** | — | — |
| ~~Nav groups + many toasts/forms still English-first~~ | nav sections + toast map + form field keys (en/fr/ar) | **Closed** | — | — |
| IFTA “Filing submission is not automated yet” while Compliance nav looks complete | **Closed (IPC W5 honesty + workflow)** — quarter package → mark submitted; no EDI claim | **Closed** | — | — |
| Prototype `Ostoul.dc.html` / `support.js`; no `.dockerignore` | Moved to `_quarantine/`; `.dockerignore` added | **Closed** | — | — |
| No Sentry / analytics consent | `main.tsx` + `lib/monitoring.ts` (`VITE_SENTRY_DSN`); no-op when unset | **Partial (Sentry optional closed)**; CMP still open | B,C | Wire DSN in prod; consent/CMP if marketed |
| ESLint / a11y not in CI | `npm run lint` in web CI (eslint flat config) | **Closed** (lint); a11y still open | — | Optional a11y plugin |
| package version still `0.1.0` | `package.json` → **0.2.0** | **Closed** (version bump); release tagging still ops | — | Tag when shipping |

---

## 7. Integrations / realtime / notifications

| Gap | Evidence | Severity | Blocks | Close via |
|-----|----------|----------|--------|-----------|
| SMTP required for reset/verify/alerts/reports | `OSTOUL_EMAIL_*` | Blocker | **C** (self-serve); Sold-feature else | Configure before launch |
| SMS optional via Twilio | `OSTOUL_SMS_*` | Sold-feature | if SMS sold | Configure or hide |
| FCM/APNs push | roadmap Deferred | Deferred | — | Out unless marketed |
| Map tiles OpenFreeMap default | Prod Vite/Docker require `VITE_MAP_STYLE_URL` or `VITE_ALLOW_DEFAULT_MAP_TILES=true` break-glass | **Partial (prod fail-closed closed)**; OpenFreeMap still OK with flag | B,C | Set commercial/self-hosted URL in prod |
| Traccar admin default creds / UI must be private | go-live §6.3 | Blocker | A,B,C | §6.3 |
| Device configure/reboot `accepted: true` without audit; noop if Traccar token unset | Audit on success; **503 unavailable** when Traccar Commands unset (no silent `accepted:true`) | **Closed** | — | — |
| Single-node Kafka OK for A only | compose | Hardening | C | Managed/multi-broker |

---

## 8. Observability / validation (from go-live-plan, under-documented before)

| Gap | Evidence | Severity | Blocks | Close via |
|-----|----------|----------|--------|-----------|
| Prometheus alert set not wired (lag, DLQ, 5xx, disk, cert, `/ready`) | go-live §8; **stubs:** `deploy/prometheus/alerts.yml` + deploy §13.1 | Partial (stubs); wire+chaos still open | B,C | §8 |
| Distributed traces missing | **Closed (IPC W11)** — OTLP/HTTP via `OSTOUL_OTEL_ENDPOINT`; optional compose `--profile otel`; off when unset | **Closed** (optional path) | — | Set endpoint in prod if desired |
| Web error monitoring missing | `VITE_SENTRY_DSN` → `@sentry/react` (no-op when unset) | **Partial (optional Sentry closed)** | B,C | Set DSN on prod build |
| Load / scale-500 gate on staging | go-live §11.2; [scale-500](features/scale-500.md); `make staging-a10` | **Closed (local A10 PASS 2026-08-08)**; **staging OPEN** until real PASS | **C** (and B if ≥~100 devices) | `load-acceptance` green on staging |
| Failure drills: Kafka stop, worker restart, DB restore, **JWT secret rotate** | go-live §11.3; JWT procedure in [deploy.md](deploy.md) §10.1 | Partial (JWT rotate **documented**; execute on staging still open) | B,C | Documented drills + staged execution |
| Security smoke: seed login dead, metrics not public, webhook without secret rejected | go-live §11.4; `make smoke-security` | **Closed (local 2026-08-08)**; TLS/HSTS **FAIL-or-PASS** on https bases (VPS gate) | A,B,C | Checklist sign-off |
| JWT/webhook rotation calendar | go-live §13; deploy §10.1 | Hardening | C | Day-2 runbook |

---

## 9. Explicitly non-blocking (Deferred / expansion)

Do **not** block Core Fleet Control Tier C unless marketing claims them.

| Item | Source |
|------|--------|
| FCM/APNs push | roadmap Deferred |
| Multi-cluster Kafka / schema registry | roadmap Deferred |
| Generated OpenAPI clients under `api/` | roadmap Deferred |
| Full a11y audit | roadmap Deferred |
| Partner API versioning beyond `/api/v1` | roadmap Deferred |
| HOS/ELD, route optimization, dedicated reporting hub | roadmap Deferred |
| Offline driver PWA, driver safety scoring | **Closed as IPC W9 / W4** (see [incomplete-present-closure-plan](incomplete-present-closure-plan.md)); Morocco legal workspace still expansion |
| Admin cross-tenant break-glass | roadmap Deferred |

---

## Tier cut lines

### Tier A — Private pilot

Close §1 ops blockers; TLS; backups; smoke (login + live position); WS allowlist or private network; require Traccar webhook secret; accept Admin-provisioned users + JWT localStorage; Stripe optional (`PATCH /billing/plan`); **fail closed if billing nil in prod**.

### Tier B — Limited production

Everything in A, plus: CI green; login/SSO rate limits; CORS + WS allowlist; private `/metrics`; ErrorBoundary + nginx headers + Vite build args; monitoring alerts; retention/prune; prod map tiles; invite token email **or** documented Admin-only provisioning; fix onboarding `settings` dead end; incident runbook; no localhost in customer config.

### Tier C — Public SaaS (primary)

Everything in B, plus:

- Self-serve signup **and** tenant/org create (or publish invite-only and drop “public SaaS” claim)
- Password reset + email verification + SMTP
- Session posture: HttpOnly cookies **or** strict CSP + XSS review; stop query-string JWT on general API; 401 → login shell
- MFA if marketed; otherwise remove misleading badge
- Billing: live Stripe, `past_due`/dunning, seats if sold, honest Billing UI (core route entitlements closed in IPC W12)
- Legal: Terms, Privacy, cookie/consent; GDPR erase quality + org offboarding
- Load gate at marketed scale; SLOs + on-call; multi-broker/managed Kafka; shared rate limiter
- Remove Help→roadmap, seed copy, always-green billing, dead onboarding step

---

## Out of scope misreads

Ostoul is **fleet telematics / dispatch**. No hosts, venues, or guest booking. Analogues: **Jobs**, **public tracking** `/t/:token`, **SaaS Billing** (plan Checkout/Portal).

---

## Snapshot (2026-08-08)

| Band | Status |
|------|--------|
| Fleet Control product (I0–I15) | Done |
| Ops / safety for any deploy | **Ready for controlled pilot** (**A1–A10** local + **API/web CI green** 2026-08-08). **VPS-only remaining:** TLS/HSTS smoke PASS, staging `smoke-*` against public origin, staging A10 PASS, on-call contacts, Prometheus scrape wired (alert stubs shipped). |
| Tier B hardening | **Partial** (A3–A9 + web ErrorBoundary/nginx/Vite args + JWT rotate notes + alert stubs + stream header auth + map tile prod guard; still open: live monitoring scrape, staging A10) |
| Tier C SaaS product | **Foundation closed in code (D1–D6 + gaps 7/11/13/15)**; **COMP-05a** (product polish) open without VPS; **COMP-05b** (staging TLS/smokes, live Stripe, SLO/on-call) — see [features/commercial-saas-signoff.md](features/commercial-saas-signoff.md) |
| Deferred roadmap | Non-blocking unless marketed |

Remediation order: follow [go-live-plan.md](go-live-plan.md) §14, with this file as the acceptance inventory for “is the gap actually closed?”
