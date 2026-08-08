# Ostoul go-live feature gaps

Tier-aware inventory of what is missing or weak for shipping **ostoul-api** + **ostoul-web**. Complements the execution checklist in [go-live-plan.md](go-live-plan.md) — this file is the **gap analysis**; that file is the **how-to-close** checklist.

| Doc | Role |
|-----|------|
| [go-live-plan.md](go-live-plan.md) | Ordered engineering/ops checklist |
| **This file** | What is missing / weak, with evidence, severity, and blocking tiers |
| [deploy.md](deploy.md) | Single-VPS prod deploy runbook (config, paid services, cutover) |
| [roadmap.md](roadmap.md) Deferred | Long-term backlog (non-blocking unless marketed) |

**Primary bar: Tier C — Public SaaS** (self-serve, internet-facing). Gaps are tagged A / B / C. Unless noted, “blocks go-live” means **blocks Tier C**.

| Tier | Audience | Bar |
|------|----------|-----|
| **A** | Private pilot, VPN / allowlist | Real secrets, no seed logins, TLS, backups, smoke path |
| **B** | Real customers, small fleet | A + full CI, CORS/WS allowlist, auth rate limits, monitoring, retention, prod tiles, runbook |
| **C** | Public SaaS | B + self-serve identity, payment lifecycle, hardened sessions, legal, load/SLO/on-call |

Related: [api/implemented.md](api/implemented.md) · [architecture](architecture.md) · [deploy.md](deploy.md) · [commercial-expansion-plan.md](commercial-expansion-plan.md) · web `README.md`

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
| 4 | No org/tenant create + no self-serve signup | Identity / SaaS |
| 5 | No password reset, email verify, change-password | Identity |
| 6 | JWT in `localStorage` (+ SSE/WS query token only) | Session / XSS |
| 7 | Public track limiter is in-process only (multi-replica) | Abuse |
| 8 | ~~WS `InsecureSkipVerify`; no CORS; `/metrics` public~~ **(A3–A5 closed)** | Security |
| 9 | ~~Traccar webhook on API / skippable secret; simulate in prod image~~ **(A2 closed)** | Ingest |
| 10 | ~~Billing: `past_due` still entitled; nil billing → Enterprise~~ **(A7 closed)** | Commercial |
| 11 | No seats/device limits, no trial/dunning webhooks | Commercial |
| 12 | ~~Web: ErrorBoundary, nginx headers, Dockerfile Vite args~~ **(closed)**; legal/privacy/cookies still open | Web / legal |
| 13 | ~~GDPR erase without tenant scope~~ **(A8 closed)**; no org deletion; deep erase still Tier C | Compliance |
| 14 | ~~Load gate (A10) local PASS~~; ~~JWT-rotate procedure documented (deploy §10.1)~~; ~~Prometheus alert stubs~~; SLO scrape/chaos + A10 staging still open; ~~restore drill runnable (A9)~~ | Validation |
| 15 | Invite email token still missing; MFA/onboarding/billing honesty largely closed | Product honesty |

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
| Stripe/OIDC/S3 vars incomplete in `.env.example`; Stripe URL **defaults** `localhost:5173` | `config.go` Stripe URL defaults | Blocker | C (Hardening B) | `.env.production.example` |

---

## 2. Auth / identity / session (Tier C core)

| Gap | Evidence | Severity | Blocks | Close via |
|-----|----------|----------|--------|-----------|
| No self-serve signup / register (API or web) | No routes; `LoginView.tsx` only | Blocker | **C** | Signup + tenant provisioning |
| **No `POST` org/tenant create** — only `GET /orgs`; tenants from SQL/seed | handler routes; no create-tenant | Blocker | **C** | Tenant bootstrap API or controlled CLI |
| No password reset / forgot-password | No handlers or UI — **Tier A pilots: Admin-provisioned** (`make bootstrap` / invite); Tier C still needs tokenized email reset | Blocker | **C** | Tokenized email reset |
| No email verification | — | Blocker | **C** | Verify-before-activate |
| No authenticated change-password | — | Hardening | B,C | Account settings API + UI |
| **`Login` rejects non-`active` `users.status`** | `internal/auth/auth.go` `Login` | **Closed (A5)** | — | — |
| Invite = DB row with empty password / `status=invited`; **no invite token, no email** | catalog user create mutations | Blocker | B,C | Invite token lifecycle + accept UI |
| MFA boolean writable / display-only; no TOTP/WebAuthn challenge | Badge **hidden** in Users list until real MFA | Closed (honesty) | **C** if marketed | Real MFA or keep badge hidden |
| Access token only; TTL **24h**; no refresh tokens | `cmd/api/main.go` `NewJWTManager(..., 24*time.Hour)` | Hardening | C | Refresh rotation or shorter TTL + refresh |
| No HttpOnly cookie session / CSRF on API — Bearer / API key only | `handler.require` | Blocker | **C** (with localStorage) | Cookie session **or** strict CSP + XSS review |
| JWT accepted from **`?access_token=` on SSE/WS only** | `allowsQueryAccessToken` in `handler.go` | **Closed (A6)** | — | — |
| Web: JWT (+ email/tenant) in `localStorage` | `ostoul-web/src/lib/api/client.ts` | Blocker | **C** | Same as cookie/CSP work |
| Web/SSE/WS also put token in query string | `fleetSocket.ts`, `positionsStream.ts`, `alertsStream.ts` | Hardening | B,C | Header/cookie auth for streams (EventSource limitation) |
| Login/SSO rate limit (in-process; multi-replica still open) | `AuthLoginLimiter` on login/SSO discover/start/callback | **Closed for Pilot-Trust A5** (shared limiter → Tier C) | C | Redis/shared limiter |
| Public track limiter is **in-process memory** (broken under multi-replica) | `ratelimit.Limiter` | Hardening | C | Redis/shared limiter |
| Web 401 clears token but **does not force login shell** (poll toasts “API refresh failed”) | `client.ts` ~86; `OstoulProvider` poll path | Embarrassing / Hardening | B,C | Set `authStatus: 'unauthenticated'` on 401 |
| Avatar click = instant logout (no account menu) | `App.tsx` `onAvatarClick` → logout | Embarrassing | C | Account menu |
| SSO return only handled on `/`; no deep-link restore | `LoginView.tsx` | Hardening | B,C | Return URL allowlist |
| Cross-tenant break-glass | roadmap Deferred | Deferred | — | Out |

---

## 3. Security / multi-tenant exposure

| Gap | Evidence | Severity | Blocks | Close via |
|-----|----------|----------|--------|-----------|
| WS origin allowlist (`OriginPatterns`; no `InsecureSkipVerify`) | `phase4.go` + `OSTOUL_WS_ALLOWED_ORIGINS` | **Closed (A4)** | — | — |
| CORS allowlist middleware | `httpx.CORS` + `OSTOUL_CORS_ALLOWED_ORIGINS` | **Closed (A4)** | — | — |
| **`GET /metrics` on private `OSTOUL_METRICS_ADDR` only** | `cmd/api` ServeMetrics | **Closed (A3)** | — | — |
| Traccar webhook on API; auth skipped if secret empty | **Closed (A2):** ingest-http only; secret always required (401); non-dev rejects empty/`dev-webhook-secret` | Closed (A2) | A,B,C | Require secret; do not expose on public API |
| `RoleDriver` has `PermWrite` (same mutation class as Dispatcher for `withWrite`) | `internal/auth/rbac.go` ~53–56 | Hardening | B,C | Narrow driver permissions |
| API key scopes free-form; empty → read; `admin` → full admin | `apikey.go` | Hardening | B,C | Scope allowlist |
| Outbound webhooks: no HMAC signature; failed retries re-queue without backoff | `internal/webhooks/worker/worker.go` | Hardening | B,C | Sign + exponential backoff + tenant notify |
| SSO `client_secret` stored plaintext in DB | `sso_connections` | Hardening | B,C | Encrypt at rest |
| API `/health` liveness; `/ready` Postgres ping | `handler.health` / `handler.ready` | **Closed (A3)** | — | — |
| Audit gaps: no audit on login/logout, billing mutations, device configure/reboot | device handlers ~configure/reboot | Hardening | B,C | Expand audit coverage |
| i18n `escapeValue: false`; `dangerouslySetInnerHTML` in icons | `ostoul-web/src/i18n/index.ts`; `icons.tsx` | Hardening | C | Escape / CSP |
| Untrusted `window.location` to SSO/Stripe URLs without domain allowlist | `LoginView.tsx`; `BillingView.tsx` | Hardening | C | Allowlist IdP/Stripe hosts |

---

## 4. Billing / SaaS commercial lifecycle

| Gap | Evidence | Severity | Blocks | Close via |
|-----|----------|----------|--------|-----------|
| `Require` blocks `canceled` / `suspended` / **`past_due`**; core routes gated via `requireActiveSubscription` | `billing/postgres/service.go`; `handler.require` | **Closed (A7)** | — | — |
| Core entitlements still soft on plan features (fleet/alerts/… flags unused for plan tiers on every route) — status gate is global | handlers + `requireEntitlement` for add-ons | Hardening | C | Enforce plan entitlements on premium routes |
| Billing nil / unset → **503 in production**; Enterprise fake only in non-prod | `commercial.go` | **Closed (A7)** | — | — |
| `PATCH /billing/plan` always available to Admin (Stripe bypass) | `patchBillingPlan` | Hardening | C | Disable when Stripe live, or audit + break-glass only |
| No seat / device / user limits | no max_* checks | Blocker | **C** if priced by seats | Enforce quotas |
| No trial / `trialing` product logic | — | Sold-feature | C if trials sold | Trial fields + gating |
| Stripe webhook ignores `invoice.payment_failed` / dunning (unknown types → success) | Stripe webhook switch | Blocker | **C** if charging | Handle payment_failed → past_due |
| Web Billing: status badge **always green**; checkout `?success|cancel` ignored | `BillingView.tsx` | Embarrassing | B,C | Status-aware UI + return handling |
| Entitlements shown as raw API strings | `BillingView.tsx` | Embarrassing | C | Human labels |
| Stripe live keys + prod portal URLs | env | Blocker | **C** if charging | go-live §9 |

---

## 5. Compliance / data

| Gap | Evidence | Severity | Blocks | Close via |
|-----|----------|----------|--------|-----------|
| GDPR **erase** shallow: user update **without `tenant_id`**; does not clear audit/notifications/denylist/trips/positions | **Closed (A8):** tenant-scoped resolve; membership-only wipe; login wiped only when no remaining memberships; clears tenant notifications + audit actor | Closed (A8) for Pilot-Trust; trips/positions deep erase still Tier C | **C** (full erase) | Tenant-scoped full erase |
| No whole-org / account deletion | — | Blocker | **C** | Tenant offboarding |
| Export of unknown subject can still “complete” | `gdpr/postgres/store_test.go` | Hardening | C | Fail closed |
| No consent / terms acceptance records | no consent tables/handlers | Blocker | **C** | Terms + privacy accept at signup |
| Web: **no Terms, Privacy, cookie banner** on login or `/t/:token` | `LoginView.tsx`; `PublicTrackingPage.tsx` | Blocker | **C** | Legal pages + CMP |
| Google Fonts CDN in `index.html` (third-party without consent/CSP) | `ostoul-web/index.html` | Hardening | C | Self-host fonts |
| Retention: 90d hypertable + prune CLI; **no per-tenant retention / legal hold** | mig `000030`; `cmd/prune-telemetry` | Hardening | C | Policy + hold |

---

## 6. Web product honesty / UX gaps

| Gap | Evidence | Severity | Blocks | Close via |
|-----|----------|----------|--------|-----------|
| No ErrorBoundary → white screen on render errors | `ErrorBoundary` in `main.tsx` | **Closed** | — | — |
| nginx: no CSP / HSTS / frame / referrer headers | `nginx.conf` security headers (+ HSTS at TLS edge) | **Closed** | — | — |
| Dockerfile: **no Vite build args** → forever default map/`/api/v1` | Dockerfile `ARG VITE_*` + vite prod fail-closed | **Closed** | — | — |
| `VITE_API_BASE_URL` localhost fallback (SCIM) | prod build requires env; SCIM copy still needs polish | Hardening | B,C | Fail build in production mode |
| Onboarding **`org_profile` → `users`** (built view; was dead `settings`) | `OnboardingView.tsx` `STEP_VIEWS` | **Closed** | — | — |
| No org profile PATCH UI (`listOrgs` only) | client | Embarrassing | C | Profile editor |
| Help button opens **internal GitHub roadmap** | `App.tsx` → `VITE_HELP_URL` (default ostoul-web README) | **Closed** | — | — |
| Prod error copy still mentions `make seed` | `OstoulProvider.tsx` + i18n | **Closed** (customer-safe copy) | — | — |
| Public track: no `robots`/noindex, English POD labels, silent errors, endless 20s poll | `PublicTrackingPage.tsx`; no `public/robots.txt` | Hardening | B,C | noindex + i18n + backoff |
| No favicon / `public/` assets | repo root | Hardening | C | Brand assets |
| Nav groups + many toasts/forms still English-first | `nav.ts`; `App.tsx` toasts; `forms/specs.ts` | Hardening | C | Finish i18n |
| IFTA “Filing submission is not automated yet” while Compliance nav looks complete | `forms/specs.ts` | Embarrassing / Sold-feature | C if IFTA sold | Honest empty or automate |
| Prototype `Ostoul.dc.html` / `support.js`; no `.dockerignore` | web root | Hardening | B,C | Quarantine |
| No Sentry / analytics consent | `main.tsx` | Hardening | B,C | Error monitoring + CMP |
| ESLint / a11y not in CI | web CI | Hardening | C | Lint gate |
| package version still `0.1.0` | `package.json` | Hardening | C | Release tag |

---

## 7. Integrations / realtime / notifications

| Gap | Evidence | Severity | Blocks | Close via |
|-----|----------|----------|--------|-----------|
| SMTP required for reset/verify/alerts/reports | `OSTOUL_EMAIL_*` | Blocker | **C** (self-serve); Sold-feature else | Configure before launch |
| SMS optional via Twilio | `OSTOUL_SMS_*` | Sold-feature | if SMS sold | Configure or hide |
| FCM/APNs push | roadmap Deferred | Deferred | — | Out unless marketed |
| Map tiles OpenFreeMap default | `VITE_MAP_STYLE_URL` | Hardening | B,C | Commercial/self-hosted at build |
| Traccar admin default creds / UI must be private | go-live §6.3 | Blocker | A,B,C | §6.3 |
| Device configure/reboot `accepted: true` without audit; noop if Traccar token unset | device handlers | Hardening | B,C | Fail if unconfigured when sold |
| Single-node Kafka OK for A only | compose | Hardening | C | Managed/multi-broker |

---

## 8. Observability / validation (from go-live-plan, under-documented before)

| Gap | Evidence | Severity | Blocks | Close via |
|-----|----------|----------|--------|-----------|
| Prometheus alert set not wired (lag, DLQ, 5xx, disk, cert, `/ready`) | go-live §8; **stubs:** `deploy/prometheus/alerts.yml` + deploy §13.1 | Partial (stubs); wire+chaos still open | B,C | §8 |
| Web error monitoring missing | — | Hardening | B,C | Sentry |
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
| Offline driver PWA, driver safety scoring, Morocco legal workspace | [commercial-expansion-plan.md](commercial-expansion-plan.md) |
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
- Billing: live Stripe, `past_due`/dunning, core route entitlement enforcement, seats if sold, honest Billing UI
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
| Tier B hardening | **Partial** (A3–A9 + web ErrorBoundary/nginx/Vite args + JWT rotate notes + alert stubs; still open: live monitoring, map tile policy, staging A10) |
| Tier C SaaS product | **Open** (signup/org create, reset/verify, sessions, billing lifecycle, legal, deep GDPR/org offboarding, load/SLO) |
| Deferred roadmap | Non-blocking unless marketed |

Remediation order: follow [go-live-plan.md](go-live-plan.md) §14, with this file as the acceptance inventory for “is the gap actually closed?”
