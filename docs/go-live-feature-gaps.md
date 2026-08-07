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
3. **Looks done but is incomplete or dishonest** — MFA badge, invite without email token, billing always-green UI, onboarding `org_profile` → dead `settings`, GDPR erase shallow, Help → engineering roadmap.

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
| 2 | API CI red (Timescale integration, boundaries, lint) | Ops |
| 3 | No prod deploy path / weak prod config (`AUTO_MIGRATE` default true, JWT guard only) | Ops |
| 4 | No org/tenant create + no self-serve signup | Identity / SaaS |
| 5 | No password reset, email verify, change-password; Login ignores `users.status` | Identity |
| 6 | JWT in `localStorage` + `?access_token=` on authenticated routes/SSE/WS | Session / XSS |
| 7 | No login/SSO rate limit or lockout; in-memory public-track limiter only | Abuse |
| 8 | WS `InsecureSkipVerify`; no CORS middleware; `/metrics` public on API mux | Security |
| 9 | Traccar webhook on API skips auth when secret empty; simulate in prod image | Ingest |
| 10 | Billing: `past_due` still entitled; core fleet routes ungated; nil billing → Enterprise | Commercial |
| 11 | No seats/device limits, no trial/dunning webhooks | Commercial |
| 12 | Web: no ErrorBoundary, nginx headers, Dockerfile Vite args, legal/privacy/cookies | Web / legal |
| 13 | GDPR erase shallow + user update without tenant scope; no org deletion | Compliance |
| 14 | Load gate, SLO alerts, restore/JWT-rotate drills not done | Validation |
| 15 | Invite/MFA/onboarding/billing UI dishonest or broken paths | Product honesty |

---

## 1. Ops / ship safety (all tiers)

| Gap | Evidence | Severity | Blocks | Close via |
|-----|----------|----------|--------|-----------|
| API CI: integration uses `postgres:16-alpine` vs Timescale migrations; boundaries exclude `cmd/ingest-http`; lint red historically | `.github/workflows/ci.yml`; `scripts/check-traccar-boundary.sh`; go-live §2 | Blocker | A,B,C | go-live §2 |
| Seeds in schema migrations (`password` bcrypt) | `migrations/000004_seed.sql`, `000011_scale_hard_i7.sql`, demo jobs `000020_dispatch_jobs.sql` | Blocker | A,B,C | go-live §3 |
| Prod compose missing; compose = dev secrets (`docs/deploy.md` runbook exists) | [deploy.md](deploy.md); no `docker-compose.prod.yml` yet | Blocker | A,B,C | go-live §5 + finish prod compose / `.env.production.example` |
| Prod config: only rejects JWT `dev-only-change-me`; **`OSTOUL_AUTO_MIGRATE` defaults `true`** | `internal/platform/config/config.go` (~147, JWT check) | Blocker | A,B,C | Reject short JWT, webhook secret, `sslmode=disable`; force migrate Job |
| First Admin bootstrap = migration seeds (no CLI/flag path documented as implemented) | README seed login; go-live Phase 10 still checklist | Blocker | A,B,C | Phase 10 bootstrap |
| `ostoul-simulate` built into API prod Dockerfile | `deploy/docker/Dockerfile.api` | Blocker | A,B,C | Strip from prod target |
| Kafka UI / Traccar `DATABASE_REGISTER_UNKNOWN` / Keycloak `start-dev` | compose | Blocker | A,B,C | Prod compose profile |
| Process topology documented; prod compose / topic-init still to wire | [deploy.md](deploy.md) §2.3; go-live §4.3 | Blocker | A,B,C | Ship `docker-compose.prod.yml` matching deploy.md |
| Backups + restore drill + prune cron + S3 for POD/GDPR | go-live §7 | Blocker | A,B,C | §7 |
| Stripe/OIDC/S3 vars incomplete in `.env.example`; Stripe URL **defaults** `localhost:5173` | `config.go` Stripe URL defaults | Blocker | C (Hardening B) | `.env.production.example` |

---

## 2. Auth / identity / session (Tier C core)

| Gap | Evidence | Severity | Blocks | Close via |
|-----|----------|----------|--------|-----------|
| No self-serve signup / register (API or web) | No routes; `LoginView.tsx` only | Blocker | **C** | Signup + tenant provisioning |
| **No `POST` org/tenant create** — only `GET /orgs`; tenants from SQL/seed | handler routes; no create-tenant | Blocker | **C** | Tenant bootstrap API or controlled CLI |
| No password reset / forgot-password | No handlers or UI | Blocker | **C** | Tokenized email reset |
| No email verification | — | Blocker | **C** | Verify-before-activate |
| No authenticated change-password | — | Hardening | B,C | Account settings API + UI |
| **`Login` never checks `users.status`** (`erased` / `disabled` / `invited` still password-login if hash set) | `internal/auth/auth.go` `Login` ~223–247 | Blocker | B,C | Reject non-active statuses |
| Invite = DB row with empty password / `status=invited`; **no invite token, no email** | catalog user create mutations | Blocker | B,C | Invite token lifecycle + accept UI |
| MFA boolean writable / display-only; no TOTP/WebAuthn challenge | `UpdateOrgUser` mfa; web Users badge | Blocker | **C** if marketed | Real MFA or remove badge |
| Access token only; TTL **24h**; no refresh tokens | `cmd/api/main.go` `NewJWTManager(..., 24*time.Hour)` | Hardening | C | Refresh rotation or shorter TTL + refresh |
| No HttpOnly cookie session / CSRF on API — Bearer / API key only | `handler.require` | Blocker | **C** (with localStorage) | Cookie session **or** strict CSP + XSS review |
| JWT accepted from **`?access_token=` on every authenticated route** (not SSE-only) | `handler.go` ~445–447 | Blocker | B,C | Restrict to stream endpoints; prefer cookies |
| Web: JWT (+ email/tenant) in `localStorage` | `ostoul-web/src/lib/api/client.ts` | Blocker | **C** | Same as cookie/CSP work |
| Web/SSE/WS also put token in query string | `fleetSocket.ts`, `positionsStream.ts`, `alertsStream.ts` | Blocker | B,C | Header/cookie auth for streams |
| No login rate limit / lockout / failed-attempt tracking | Only `PublicTrackLimiter`; `Login` is bcrypt only | Blocker | B,C | Rate limit + lockout |
| Public track limiter is **in-process memory** (broken under multi-replica) | `ratelimit.Limiter` | Hardening | C | Redis/shared limiter |
| Web 401 clears token but **does not force login shell** (poll toasts “API refresh failed”) | `client.ts` ~86; `OstoulProvider` poll path | Embarrassing / Hardening | B,C | Set `authStatus: 'unauthenticated'` on 401 |
| Avatar click = instant logout (no account menu) | `App.tsx` `onAvatarClick` → logout | Embarrassing | C | Account menu |
| SSO return only handled on `/`; no deep-link restore | `LoginView.tsx` | Hardening | B,C | Return URL allowlist |
| Cross-tenant break-glass | roadmap Deferred | Deferred | — | Out |

---

## 3. Security / multi-tenant exposure

| Gap | Evidence | Severity | Blocks | Close via |
|-----|----------|----------|--------|-----------|
| WS origin `InsecureSkipVerify: true` | `internal/transport/http/v1/phase4.go` ~182 | Blocker | B,C | Origin allowlist |
| **No CORS middleware** in API (relies on same-origin nginx only) | no CORS in `internal/transport/http` | Blocker | B,C if split origins | Explicit allowlist or document same-origin-only |
| **`GET /metrics` on public API mux** (unauthenticated) | `handler.go` `GET /metrics` | Blocker | B,C | Private scrape network / separate listen |
| Traccar webhook also on **API** at `/internal/traccar/webhook`; **auth skipped if secret empty** | `cmd/api/main.go`; `traccar/webhook.go` `if h.Secret != ""` | Blocker | A,B,C | Require secret; do not expose on public API |
| `RoleDriver` has `PermWrite` (same mutation class as Dispatcher for `withWrite`) | `internal/auth/rbac.go` ~53–56 | Hardening | B,C | Narrow driver permissions |
| API key scopes free-form; empty → read; `admin` → full admin | `apikey.go` | Hardening | B,C | Scope allowlist |
| Outbound webhooks: no HMAC signature; failed retries re-queue without backoff | `internal/webhooks/worker/worker.go` | Hardening | B,C | Sign + exponential backoff + tenant notify |
| SSO `client_secret` stored plaintext in DB | `sso_connections` | Hardening | B,C | Encrypt at rest |
| API `/health` always OK (no DB); `/ready` missing on API | `handler.health`; ingest-http has `/ready` | Hardening | B,C | API `/ready` for deploy gates |
| Audit gaps: no audit on login/logout, billing mutations, device configure/reboot | device handlers ~configure/reboot | Hardening | B,C | Expand audit coverage |
| i18n `escapeValue: false`; `dangerouslySetInnerHTML` in icons | `ostoul-web/src/i18n/index.ts`; `icons.tsx` | Hardening | C | Escape / CSP |
| Untrusted `window.location` to SSO/Stripe URLs without domain allowlist | `LoginView.tsx`; `BillingView.tsx` | Hardening | C | Allowlist IdP/Stripe hosts |

---

## 4. Billing / SaaS commercial lifecycle

| Gap | Evidence | Severity | Blocks | Close via |
|-----|----------|----------|--------|-----------|
| `Require` blocks only `canceled` / `suspended` — **`past_due` still entitled** | `internal/billing/postgres/service.go` ~79–83 | Blocker | **C** | Gate unpaid states |
| Core entitlements (`fleet`, alerts, trips, dispatch, analytics) **defined but unused** on routes — canceled tenant can still hit vehicles/jobs if status not checked everywhere | `billing.go` entitlements vs handlers | Blocker | **C** | Enforce on core routes |
| Billing nil / unset → **fake Enterprise** entitlements | `commercial.go` `requireEntitlement` / `getBillingSubscription` ~22–53 | Blocker | A,B,C | Fail closed in production |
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
| GDPR **erase** shallow: user update **without `tenant_id`**; does not clear audit/notifications/denylist/trips/positions | `internal/gdpr/postgres/store.go` `eraseSubject` | Blocker | **C** (GDPR marketed) | Tenant-scoped full erase |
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
| No ErrorBoundary → white screen on render errors | `main.tsx` | Blocker | B,C | Recovery UI |
| nginx: no CSP / HSTS / frame / referrer headers | `nginx.conf` | Blocker | B,C | go-live §6.2 |
| Dockerfile: **no Vite build args** → forever default map/`/api/v1` | `ostoul-web/Dockerfile` | Blocker | B,C | `ARG VITE_*` |
| `VITE_API_BASE_URL` localhost fallback (SCIM) | `App.tsx` ~4380 | Blocker | B,C | Fail build in production mode |
| Onboarding **`org_profile` → view `settings`** which is **not a built view** → Placeholder titled like Overview | `OnboardingView.tsx` `STEP_VIEWS`; `routing.ts` / `BUILT_VIEWS` | Embarrassing | B,C | Org profile editor or remap step |
| No org profile PATCH UI (`listOrgs` only) | client | Embarrassing | C | Profile editor |
| Help button opens **internal GitHub roadmap** | `App.tsx` ~4616 | Embarrassing | C | Docs/support URL |
| Prod error copy still mentions `make seed` | `OstoulProvider.tsx` | Embarrassing | B,C | Customer-safe copy |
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
| Prometheus alert set not wired (lag, DLQ, 5xx, disk, cert, `/ready`) | go-live §8 | Blocker | B,C | §8 |
| Web error monitoring missing | — | Hardening | B,C | Sentry |
| Load / scale-500 gate on staging | go-live §11.2; [scale-500](features/scale-500.md) | Blocker | **C** (and B if ≥~100 devices) | `make load-acceptance` on staging |
| Failure drills: Kafka stop, worker restart, DB restore, **JWT secret rotate** | go-live §11.3 | Blocker | B,C | Documented drills |
| Security smoke: seed login dead, metrics not public, webhook without secret rejected | go-live §11.4 | Blocker | A,B,C | Checklist sign-off |
| JWT/webhook rotation calendar | go-live §13 | Hardening | C | Day-2 runbook |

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
- Password reset + email verification + SMTP; Login honors `users.status`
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

## Snapshot (2026-08-07)

| Band | Status |
|------|--------|
| Fleet Control product (I0–I15) | Done |
| Ops / safety for any deploy | **Blocked** (CI, seeds, deploy, secrets, webhook/metrics exposure) |
| Tier B hardening | **Open** (rate limits, WS/CORS, web headers/ErrorBoundary, Vite args, monitoring) |
| Tier C SaaS product | **Open** (signup/org create, reset/verify, sessions, billing lifecycle, legal, GDPR erase depth, load/SLO) |
| Deferred roadmap | Non-blocking unless marketed |

Remediation order: follow [go-live-plan.md](go-live-plan.md) §14, with this file as the acceptance inventory for “is the gap actually closed?”
