# Feature: Platform control (`ostoul-control`)

| Field | Value |
|-------|-------|
| **Status** | approved |
| **Owner** | platform |
| **Created** | 2026-08-23 |
| **Updated** | 2026-08-24 |
| **Related** | [ADR-0016](../adr/0016-platform-operator-trust-boundary.md) · [enterprise-governance-depth.md](enterprise-governance-depth.md) · [billing-trials.md](billing-trials.md) · [deploy.md](../deploy.md) · [data-models/platform-operator.md](../data-models/platform-operator.md) · [ostoul-control README](../../ostoul-control/README.md) · [ostoul-control product-gaps](../../ostoul-control/docs/product-gaps.md) |

## Goal / problem statement

The Ostoul SaaS owner today cannot **onboard, inspect, manage, or monitor tenants** without SQL or `cmd/bootstrap`. All shipped admin APIs are **tenant-scoped** (JWT `tenant_id` + membership). Public signup and CLI bootstrap exist, but there is no operator product surface.

**Target outcome:** The Ostoul operator can onboard, inspect, manage, troubleshoot, and monitor every tenant safely **without SQL access** and **without weakening tenant isolation**.

**Deep reference:** [Appendix A](#appendix-a--reuse--baseline-ostoul-api) (reuse & baseline) · [Appendix B](#appendix-b--frontend-reuse-ostoul-web--ostoul-control) (frontend reuse) · [Appendix C](#appendix-c--operator-workflows) (operator workflows).

## Locked decisions

| # | Decision |
|---|----------|
| **D1** | New frontend repo **`ostoul-control`** — separate origin, deployment, CSP, and sessions from `ostoul-web`. Reuse tokens + UI primitives; do not copy fleet state/views. |
| **D2** | Platform API namespace: **`/api/v1/platform/*`**. Tenant routes unchanged. |
| **D3** | Platform JWT `aud=ostoul_platform` — **no `tenant_id` claim**. Tenant JWTs (`ostoul`, `school_parent`), API keys, SCIM tokens are **hard-rejected** on platform routes. |
| **D4** | Operators in **`platform_operators`** — not a special tenant user. Bootstrap via CLI; no public signup. |
| **D5** | Platform handlers pass **explicit `{tenantId}`** into existing services. **Do not** remove repository `tenant_id` filters. |
| **D6** | **Separate audit table** `platform_audit_entries` — immutable, operator-scoped. Tenant `audit_entries` unchanged. |
| **D7** | Provisioning reuses **`bootstrap.CreateTenantAdmin`** (extended for locale/timezone/country/currency/trial). |
| **D8** | **Billing/commercial unchanged:** entitlements = `billing.PlanEntitlements(plan)`. Operators change **plan/status** only — no arbitrary entitlement mutations. “Adjust limits” in MVP = change plan tier (`PlanLimits`). |
| **D9** | **Mandatory MFA** for all platform operators. Short sessions (15m access / 8h refresh). |
| **D10** | **No platform routes** for immobilize, exports, GDPR erase, or tenant JWT minting in MVP. |
| **D11** | Support access = time-limited support sessions + banner + scoped read proxies + audit — **not** silent JWT minting. |
| **D12** | Kafka consumer lag / Prometheus = **ops-only** in MVP (`deploy.md`); platform health uses DB aggregates + `/ready`. |

## MVP scope (tightened)

### In scope

1. Platform auth (login, MFA, refresh, logout, me)
2. Tenant directory (list, search, filter, sort, summary counts)
3. Tenant detail (metadata, subscription, entitlements read-only, users, reliability summary, tenant audit with filters)
4. Tenant provisioning (transactional: tenant → plan/subscription → initial admin invite or password)
5. Tenant admin: patch metadata, change plan, suspend/reactivate, resend admin invite
6. Platform health summary + degraded-tenant list + cross-tenant DLQ (read; ops replay/discard)
7. Platform audit log (read)
8. **`ostoul-control`** MVP screens wired to the above
9. ADR-0016, data models, OpenAPI + `api/implemented.md` on ship

### Out of scope (MVP)

- Per-tenant entitlement overrides or quota overrides beyond plan tier
- Silent tenant JWT minting / impersonation (Phase 7 ships support sessions instead)
- Platform operator CRUD UI — **shipped Phase 6** (`/operators`); CLI remains for emergencies
- Automatic Stripe subscription sync on platform plan change (manual ops note until stretch)
- Kafka lag in product UI (Prometheus / `deploy.md` only)
- Platform routes for immobilize, exports, GDPR, offboard
- `@ostoul/web-core` shared package extraction (copy primitives for MVP; extract later)
- OIDC for platform operators (local auth + TOTP MVP)

## Dependencies

- Domains: `internal/bootstrap`, `internal/billing`, `internal/auth` (identity invite), `internal/reliability`, `internal/catalog` (tenant audit read), `internal/outbox` (DLQ)
- New package: `internal/platformcontrol/` (auth, rbac, repos, services)
- Feature docs: [enterprise-governance-depth.md](enterprise-governance-depth.md) (tenant break-glass ≠ platform ops), [billing-trials.md](billing-trials.md)
- Client: [ostoul-control](../../ostoul-control/)

## Current state (baseline)

| Capability | Today | Gap |
|------------|-------|-----|
| Tenant list | `GET /platform/tenants` | — |
| Provisioning | `POST /platform/tenants` + control `/tenants/new` | — |
| Plan change | Platform `PATCH /platform/tenants/{id}/subscription` | — |
| Suspend | Platform `POST …/suspend` + `subscription_inactive` fleet gate | — |
| Cross-tenant DLQ | Platform `/platform/dlq` (+ replay/discard) | — |
| Audit | Platform `GET /platform/audit` + control `/audit` | — |
| Reliability | Tenant + platform per-tenant summary | — |
| Operator auth | Platform JWT + MFA + CRUD (`/operators`) | — |
| Platform health | Summary + degraded + ingestion | — |
| Support access | Sessions + scoped GET proxies (`/support`) | — |

**Control UI post-MVP gaps:** Client-side shipped vs deferred work (role nav, billing ops UI, audit export, etc.) lives in [ostoul-control/docs/product-gaps.md](../../ostoul-control/docs/product-gaps.md) — not duplicated here.

## API design

All paths prefixed `/api/v1/platform`. Pagination: `page`, `pageSize`. Errors: existing `apperr` shapes.

### Platform auth

| Method | Path | Auth | Notes |
|--------|------|------|-------|
| POST | `/platform/auth/login` | Public (rate-limited) | Returns MFA challenge or platform JWT |
| POST | `/platform/auth/mfa/verify` | `aud=ostoul_platform_mfa` | Complete login |
| POST | `/platform/auth/mfa/setup` | Platform JWT (pre-MFA ok) | Enroll TOTP |
| POST | `/platform/auth/refresh` | Refresh token | |
| POST | `/platform/auth/logout` | Platform JWT | Denylist + revoke refresh |
| POST | `/platform/auth/revoke-all` | Platform JWT | Self (any operator) |
| POST | `/platform/auth/change-password` | Platform JWT + MFA **or** password-change token | Self |
| POST | `/platform/auth/mfa/reset` | Platform JWT + MFA | Self — verify TOTP, returns enroll `mfaToken` |
| GET | `/platform/auth/me` | Platform JWT + MFA | Returns operator profile + `session.clientIp` + `session.ipAllowlist` readout |

### Tenants

| Method | Path | Permission | Audit | Exists? |
|--------|------|------------|-------|---------|
| GET | `/platform/tenants` | `platform.read` | — | Implemented |
| POST | `/platform/tenants` | `platform.write` | `platform.tenant.create` | Implemented |
| GET | `/platform/tenants/{tenantId}` | `platform.read` | — | Implemented |
| PATCH | `/platform/tenants/{tenantId}` | `platform.write` | `platform.tenant.update` | Implemented |
| GET | `/platform/tenants/{tenantId}/subscription` | `platform.read` | — | Implemented |
| GET | `/platform/tenants/{tenantId}/usage` | `platform.read` | — | Implemented |
| GET | `/platform/tenants/{tenantId}/health` | `platform.read` | — | Implemented |
| GET | `/platform/tenants/{tenantId}/users` | `platform.read` | — | Implemented |
| GET | `/platform/tenants/{tenantId}/reliability/summary` | `platform.read` | — | Implemented |
| GET | `/platform/tenants/{tenantId}/audit` | `platform.read` | — | Implemented (filters implemented) |
| PATCH | `/platform/tenants/{tenantId}/subscription` | `platform.billing` | `platform.tenant.subscription.update` | Implemented |
| POST | `/platform/tenants/{tenantId}/suspend` | `platform.billing` | `platform.tenant.suspend` | Implemented |
| POST | `/platform/tenants/{tenantId}/reactivate` | `platform.billing` | `platform.tenant.reactivate` | Implemented |
| POST | `/platform/tenants/{tenantId}/admins/{userId}/resend-invite` | `platform.write` | `platform.tenant.invite.resend` | Implemented |

**Directory query params:** `q`, `status`, `plan`, `billingAlert` (`past_due` \| `suspended` \| `trial_ending` — trialing with trial ending within 7 days), `sort` (`createdAt` \| `name` \| `lastActivity`), `page`, `pageSize`.

**`PlatformTenantSummary`:** id, name, plan, status (from `subscriptions.status`), createdAt, countryCode, timezone, defaultLocale, counts (vehicles, devices, users, onlineDevices, offlineDevices), lastActivityAt (derived), quotaUtilization (vehicles/devices/seats vs `PlanLimits`).

### Platform health & DLQ

| Method | Path | Permission | Exists? |
|--------|------|------------|---------|
| GET | `/platform/health/summary` | `platform.read` | Implemented |
| GET | `/platform/health/tenants/degraded` | `platform.read` | Implemented |
| GET | `/platform/health/ingestion` | `platform.ops` | Implemented |
| GET | `/platform/health/ingestion/history` | `platform.ops` | Implemented — hourly buckets from `event_outbox` + `event_dlq` (`hours` 1–168, default 24) |
| GET | `/platform/dlq` | `platform.ops` | Implemented |
| POST | `/platform/dlq/{id}/replay` | `platform.ops` | Implemented |
| POST | `/platform/dlq/{id}/discard` | `platform.ops` | Implemented |

### Platform audit & operators

| Method | Path | Permission | Exists? |
|--------|------|------------|---------|
| GET | `/platform/audit` | `platform.audit` | Implemented |
| GET | `/platform/audit/{id}` | `platform.audit` | Implemented |

**Platform audit query params:** `action` (substring), `operatorId`, `targetTenantId`, `from` / `to` (ISO8601 / RFC3339, filter on `occurredAt`), `page`, `pageSize`. List responses include `targetTenantName` when `targetTenantId` is set (joined from `tenants.name`).
| GET | `/platform/operators` | `platform.operators` | Implemented |
| POST | `/platform/operators` | `platform.operators` | Implemented |
| PATCH | `/platform/operators/{id}` | `platform.operators` | Implemented — `name`, `roles`, `forcePasswordReset` |
| POST | `/platform/operators/{id}/disable` | `platform.operators` | Implemented |

### Support sessions (Phase 7)

| Method | Path | Permission | Audit | Notes |
|--------|------|------------|-------|-------|
| GET | `/platform/support/sessions` | `platform.support` | — | List; non-owners see own only |
| POST | `/platform/support/sessions` | `platform.support` | `platform.support.session.start` | Reason + MFA step-up; one active per operator |
| GET | `/platform/support/sessions/active` | `platform.support` | — | Caller’s active session or `{session:null}` |
| GET | `/platform/support/sessions/{id}` | `platform.support` | — | |
| POST | `/platform/support/sessions/{id}/end` | `platform.support` | `platform.support.session.end` | Reason + MFA step-up |
| GET | `/platform/support/sessions/{id}/vehicles` | `platform.support` | — | Active own-session proxy |
| GET | `/platform/support/sessions/{id}/devices` | `platform.support` | — | Active own-session proxy; `plate` enriched from vehicles |
| GET | `/platform/support/sessions/{id}/positions` | `platform.support` | — | Latest positions proxy; `plate` enriched from vehicles |
| GET | `/platform/support/sessions/{id}/alerts` | `platform.support` | — | Alerts proxy |

**Hard exclusions:** no immobilize, exports, GDPR, or tenant JWT minting under `/platform/support/*`.

### Provisioning request (`POST /platform/tenants`)

```json
{
  "tenant": {
    "name": "Acme Fleet",
    "plan": "professional",
    "defaultLocale": "fr",
    "timezone": "Africa/Casablanca",
    "countryCode": "MA",
    "currency": "MAD"
  },
  "subscription": {
    "status": "trialing",
    "trialEndsAt": "2026-09-23T00:00:00Z"
  },
  "initialAdmin": {
    "email": "admin@acme.ma",
    "name": "Fleet Admin",
    "inviteOnly": true
  },
  "reason": "Sales contract #1234"
}
```

**Flow:** validate → single transaction (`bootstrap` + tenant columns + trial) → invite via `IdentityService.IssueInvite` when `inviteOnly` → platform audit → `201`.

**Failures:** duplicate email `409`; invalid plan `400`; any DB error → full rollback.

### Tenant health indicator

Transparent states — **not** an opaque score.

| State | Rule |
|-------|------|
| `healthy` | All signals ok |
| `degraded` | Any signal at degraded threshold |
| `critical` | Any signal at critical threshold |
| `unknown` | Insufficient data |

| Signal | Source | Degraded | Critical |
|--------|--------|----------|----------|
| Subscription | `subscriptions.status` | `past_due`; trial ending &lt;3d | `suspended`, `expired`, `canceled` |
| Connectivity | `reliability.Summary` | &gt;30% stale+offline | &gt;60% or 0 online with &gt;5 devices |
| Telemetry | `MAX(devices.last_message_at)` | &gt;24h with devices | &gt;72h |
| DLQ | `event_dlq` pending | ≥5 | ≥20 |
| Quota | usage/limit | any ≥80% | any ≥95% |

Response includes `signals[]` with code, level, detail — worst signal wins.

## Database changes

Migration (next free number at implement time — confirm against repo):

**Platform tables:** `platform_operators`, `platform_refresh_tokens`, `platform_token_denylist`, `platform_audit_entries`, `platform_support_sessions` (Phase 7) — see [platform-operator.md](../data-models/platform-operator.md).

**Tenant extensions:**

```sql
ALTER TABLE tenants
  ADD COLUMN IF NOT EXISTS country_code   TEXT NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS timezone       TEXT NOT NULL DEFAULT 'UTC',
  ADD COLUMN IF NOT EXISTS internal_notes TEXT NOT NULL DEFAULT '';
```

Update [tenant.md](../data-models/tenant.md).

## Security model

### Risk classification

| Risk | Actions | Safeguards |
|------|---------|------------|
| **Low** | List/read tenants, health, audit | Platform JWT + MFA |
| **Medium** | Patch tenant metadata, resend invite, read DLQ, patch operator name/roles | Audit logged |
| **High** | Create tenant, plan change, suspend/reactivate, DLQ replay/discard, create/disable operator, start/end support session | **Reason required** + **MFA step-up** + before/after audit |

### Controls (MVP)

- Separate JWT audience; CI auth-boundary tests
- Mandatory MFA; 15m access / 8h refresh
- Rate limit login (5/min per IP + email)
- `OSTOUL_PLATFORM_CORS_ORIGINS` — control origin only
- Optional `OSTOUL_PLATFORM_IP_ALLOWLIST`
- Require `X-Ostoul-App: ostoul-control/<semver>`
- `OSTOUL_PLATFORM_ENABLED` gate for platform routes

### Phase 7+ — support sessions

Table `platform_support_sessions`: operator, tenant, reason, expiry, optional tenant approval ref, start/end audit ids. Scoped GET proxies only (vehicles, devices, positions, alerts) — **no silent tenant JWT**, no immobilize/exports/GDPR. Create/end require reason + MFA step-up + platform audit. Permission `platform.support` (Owner, Support).

## UI — ostoul-control

| Screen | Phase | Purpose |
|--------|-------|---------|
| Login + MFA | 1 | Platform auth |
| Dashboard | 5 | Summary cards + degraded tenants |
| Tenant directory | 2 | Search/filter/sort |
| Tenant detail | 2 | Tabs: overview, subscription, users, reliability, audit |
| Provision tenant | 3 | Single-page wizard |
| Admin actions | 4 | Plan, suspend, reactivate, resend invite |
| Platform health | 5 | Ingestion + DLQ |
| Platform audit | 6 | Operator action log |
| Operators | 6 | Manage platform users |
| Account & security | post-MVP | Self-service password, MFA re-enroll, revoke sessions |
| Support sessions | 7 | Start/end sessions + scoped read proxies + active banner |

Layout: [ostoul-control/docs/layout.md](../../ostoul-control/docs/layout.md). Post-MVP UI gaps and roadmap: [ostoul-control/docs/product-gaps.md](../../ostoul-control/docs/product-gaps.md).

## Event changes

None. Platform audit is synchronous insert on mutation (same pattern as tenant `recordAudit`).

## Testing requirements

| Area | Requirement |
|------|-------------|
| Auth boundary | Tenant JWT → 401 on `/platform/*`; platform JWT → 401 on `/api/v1/vehicles`; API key/SCIM rejected |
| RBAC | Each role: allowed 200, forbidden 403 |
| Cross-tenant | Platform list/detail never leaks via JWT tenant (platform has none) |
| Provisioning | Happy path + duplicate email + rollback |
| Suspend | Tenant core APIs → 403 `subscription_inactive` |
| Audit | Every high/medium mutation → `platform_audit_entries` |
| MFA step-up | High-risk without step-up → 403 |
| ostoul-control | Unit + component (Vitest); E2E (Playwright): login → directory → provision → suspend |

CI gate: `internal/transport/http/v1/platform_auth_boundary_test.go` on auth/platform handler changes.

## Deployment

| Item | Detail |
|------|--------|
| API config | `OSTOUL_PLATFORM_ENABLED`, `OSTOUL_PLATFORM_CORS_ORIGINS`, optional `OSTOUL_PLATFORM_IP_ALLOWLIST` |
| Bootstrap | `cmd/bootstrap-platform-operator` before first login |
| Control host | `control.<domain>` — not fleet web hostname |
| Metrics | Private Prometheus unchanged; platform health uses DB + `/ready` in MVP |

See [deploy.md §13.0.1](../deploy.md#131-platform-control-ostoul-control).

## Implementation phases

Execute in order. Each phase has a **Definition of Done** — do not start the next until met.

### Phase 0 — Design & schema (≈1 week)

| Step | Work |
|------|------|
| P0-1 | Land ADR-0016 (done) + this doc |
| P0-2 | Migration: platform tables + tenant columns |
| P0-3 | `internal/platformcontrol/` skeleton (types, rbac, errors) |
| P0-4 | `cmd/bootstrap-platform-operator` CLI |

**DoD:** Migrations apply; one `PlatformOwner` in dev; package compiles.

### Phase 1 — Platform auth + control shell (≈1.5 weeks)

| Step | Work |
|------|------|
| P1-1 | Platform JWT manager (`aud=ostoul_platform`), refresh, denylist |
| P1-2 | Auth HTTP routes |
| P1-3 | `requirePlatform()` + auth boundary tests |
| P1-4 | `platform_audit_entries` writer |
| P1-5 | Scaffold ostoul-control (Vite, tokens, ui, login) |
| P1-6 | Control login + MFA UI |
| P1-7 | OpenAPI stub for auth routes |

**DoD:** Operator logs in with MFA via control; cross-audience rejection tests green.

### Phase 2 — Tenant directory & detail (≈1.5 weeks)

| Step | Work |
|------|------|
| P2-1 | `ListTenants` read-model (counts, lastActivity, quota %) |
| P2-2 | `GET /platform/tenants`, `GET /platform/tenants/{id}` |
| P2-3 | Sub-resources: subscription, usage, users, reliability |
| P2-4 | Tenant health indicator |
| P2-5 | `GET /platform/tenants/{id}/audit` with filters |
| P2-6 | Control: directory + detail views |
| P2-7 | OpenAPI + `api/implemented.md` |

**DoD:** Operator browses all tenants without SQL.

### Phase 3 — Provisioning (≈1 week)

| Step | Work |
|------|------|
| P3-1 | Extend `bootstrap.CreateTenantAdmin` (locale, timezone, country, currency, trial) |
| P3-2 | `POST /platform/tenants` + audit |
| P3-3 | Invite-only admin path |
| P3-4 | Control provision form |
| P3-5 | Integration tests |

**DoD:** End-to-end tenant onboard from control; admin receives invite.

### Phase 4 — Tenant administration (≈1 week)

| Step | Work |
|------|------|
| P4-1 | Subscription PATCH wrapping `billing.SetPlan` |
| P4-2 | Suspend / reactivate |
| P4-3 | Resend admin invite |
| P4-4 | MFA step-up for high-risk |
| P4-5 | Control admin actions + confirm modals |

**DoD:** Plan change + suspend work with audit; suspended tenant blocked on fleet APIs.

### Phase 5 — Platform health (≈1 week)

| Step | Work |
|------|------|
| P5-1 | `GET /platform/health/summary` |
| P5-2 | Degraded tenants list |
| P5-3 | Cross-tenant DLQ + replay/discard |
| P5-4 | Ingestion health (outbox + DLQ counts) |
| P5-5 | Control health dashboard |

**DoD:** Operator sees fleet-wide health and DLQ backlog.

### Phase 6 — Hardening (≈1 week)

| Step | Work |
|------|------|
| P6-1 | `GET /platform/audit` (+ `{id}`) — **done** |
| P6-2 | Operator CRUD API — **done** |
| P6-3 | IP allowlist + CORS + rate limits — **done** |
| P6-4 | Security test suite in CI — **done** (`platform_phase6_test.go`) |
| P6-5 | Control audit + operators views — **done** |
| P6-6 | Production deploy notes — **done** |

**DoD:** Full audit trail; second operator creatable; staging deploy documented.

### Phase 7 — Support access

| Step | Work |
|------|------|
| P7-1 | ADR-0016 amendment — **done** |
| P7-2 | Migration `platform_support_sessions` — **done** |
| P7-3 | Session create/list/end + scoped read proxies — **done** |
| P7-4 | Reason + MFA step-up + platform audit on start/end — **done** |
| P7-5 | Trust-boundary tests (`platform_phase7_test.go`) — **done** |
| P7-6 | Control support UI + active banner — **done** |
| P7-7 | OpenAPI + `api/implemented.md` + deploy notes — **done** |

**DoD:** Operator starts a support session with reason + MFA; scoped proxies work while active; banner visible; session end audited; no tenant JWT minted.

## MVP exit criteria

- [x] Operator provisions tenant without SQL or `cmd/bootstrap`
- [x] Operator lists/searches all tenants with status, plan, counts, last activity
- [x] Operator views subscription (read-only entitlements), users, reliability, tenant audit
- [x] Operator changes plan, suspends, reactivates, resends invite — with audit + MFA on high-risk
- [x] Operator sees platform health + degraded tenants + cross-tenant DLQ
- [x] Platform audit log browsable
- [x] Tenant JWT cannot call `/platform/*`; platform JWT cannot call tenant fleet routes
- [x] No silent tenant JWT impersonation — Phase 7 support sessions use scoped read proxies only
- [x] ADR-0016 + this doc + OpenAPI + `api/implemented.md` updated on ship

## Control UI — post-MVP (client)

MVP **API + screen wiring** is complete (Phases 0–7). Remaining **operator UX and product** work is tracked in **[ostoul-control/docs/product-gaps.md](../../ostoul-control/docs/product-gaps.md)** (authoritative for Control-only scope).

Summary (see that doc for detail, API dependencies, and priority):

| Theme | Examples |
|-------|----------|
| **Permissions UX** | Role-aware sidebar; gate Provision / Operators / DLQ by Owner/Billing/Support/Ops matrix |
| **Billing ops** | ~~Stripe links, past_due triage, post–plan-change checklist~~ — auto-Stripe sync still deferred ([Q2](../../ostoul-api/docs/features/platform-control.md#open-questions)) |
| **Support console** | ~~Read-only session map, plate-first proxies, export snapshot~~ — no tenant JWT |
| **Audit / health** | ~~Date range, CSV export, tenant name on entries~~; ~~ingestion trends / Grafana links~~ |
| **Operator self-service** | ~~Password, MFA re-enroll, `revoke-all`~~ — shipped in ostoul-control |
| **Polish** | ~~Session idle warning~~, ~~toasts~~, ~~full fr/ar~~, ~~Playwright in CI~~ — see [product-gaps](../../ostoul-control/docs/product-gaps.md) |
| **Engineering** | `@ostoul/web-core`, Sentry, UI tests |

**Explicitly remain out of Control:** tenant JWT minting, fleet routes, entitlement overrides, auto-Stripe sync (MVP), Kafka lag product UI — see [Out of scope (MVP)](#out-of-scope-mvp) and [product-gaps.md §Explicitly out of scope](../../ostoul-control/docs/product-gaps.md#explicitly-out-of-scope-do-not-build-in-control).

## Open questions

| # | Question | Default |
|---|----------|---------|
| Q1 | Shared vs separate JWT signing secret? | Same secret, distinct `aud`; boundary tests enforce |
| Q2 | Stripe sync on platform plan change? | Manual ops note in MVP; automate in P4 stretch |
| Q3 | Per-tenant quota overrides for enterprise sales? | Defer until required; use plan tier in MVP |
| Q4 | Materialize `lastActivityAt` column? | Derive in read-model; materialize only if p95 slow |

## Risks

| Risk | Mitigation |
|------|------------|
| Cross-tenant data leak in list DTOs | Code review + integration tests; minimal fields in summary |
| Operator auth drift from tenant auth | Shared TOTP/MFA patterns; separate middleware tests |
| Stripe desync on plan patch | Document manual step; log provider ids in audit after_data |
| Webhook / ingest failures invisible in MVP | `GET /platform/health/ingestion` + ops Prometheus (`deploy.md` §13.1); dedicated `webhook_failures` table deferred |
| ostoul-web / control UI drift | Copy tokens + ui for MVP; extract `@ostoul/web-core` when control stabilizes |

---

## Appendix A — Reuse & baseline (ostoul-api)

Do **not** reimplement tenant business rules. Platform handlers orchestrate existing packages with an explicit `tenantId` from the path.

### What exists today (do not rebuild)

| Need | Existing code | Notes |
|------|---------------|-------|
| Provision transaction | `internal/bootstrap/bootstrap.go` → `CreateTenantAdmin` | Extend for locale/timezone/country/currency/trial; keep single tx |
| Admin invite email | `internal/auth/identity.go` → `IssueInvite` | `PurposeInvite`; used after provision when `inviteOnly` |
| Subscription read/write | `internal/billing/postgres/service.go` | `GetSubscription`, `SetPlan`; entitlements from `billing.PlanEntitlements` |
| Quota / usage | `billing.GetSubscription` → `limits` + `usage` | `EnsureQuota` unchanged; operators change plan tier only |
| Reliability summary | `internal/reliability/postgres/repo.go` → `Summary` | Per-tenant; same SQL as tenant `GET /reliability/summary` |
| Tenant audit read | `internal/catalog/postgres/repo.go` → `ListAudit`, `ListAuditByActions` | Wire filters on platform route (tenant `GET /audit` does not) |
| DLQ cross-tenant | `internal/outbox/outbox.go` → `DLQStore.List(ctx, "", status, limit)` | Already supports empty `tenantID`; tenant HTTP always passes JWT tenant |
| DLQ replay/discard | `DLQStore.Replay`, `Discard` | Same as `internal/transport/http/v1/dlq.go` |
| Tenant JWT middleware | `handler.require()` | **Do not extend** for platform; parallel `requirePlatform()` |
| Tenant audit write pattern | `internal/transport/http/v1/audit.go` → `recordAudit` | Mirror for `platform_audit_entries` in platform handlers |
| MFA / TOTP | `internal/auth/mfa.go` | Reuse crypto + validation; separate audiences (`ostoul_platform_mfa`) |
| Refresh rotation | `internal/auth/refresh.go`, `auth/postgres/refresh.go` | Pattern only — platform gets own refresh table |
| Rate limit | `internal/platform/ratelimit/ratelimit.go` | Login: 5/min per IP + email |
| IDs | `pkg/ids` → `ids.New("org")`, `ids.New("pop")`, etc. | Same generators |
| CLI bootstrap (dev only) | `cmd/bootstrap/main.go` | Production onboarding → control UI; keep CLI for emergencies |

### What does **not** exist (build new)

| Need | New code |
|------|----------|
| Operator identity | `platform_operators` + `internal/platformcontrol/auth` |
| Cross-tenant list/detail | `internal/platformcontrol/postgres` read-model queries |
| Platform HTTP routes | `internal/transport/http/v1/platform_*.go` |
| Platform middleware | `requirePlatform()` in `handler.go` (or `platform_handler.go`) |
| Operator bootstrap | `cmd/bootstrap-platform-operator` |

### Role → permission matrix (MVP)

| Endpoint group | Owner | Billing | Support | Ops |
|----------------|:-----:|:-------:|:-------:|:---:|
| Auth / me | ✓ | ✓ | ✓ | ✓ |
| `GET /platform/tenants*` (read) | ✓ | ✓ | ✓ | ✓ |
| `PATCH /platform/tenants/{id}` (metadata) | ✓ | — | — | — |
| `POST /platform/tenants` (provision) | ✓ | — | — | — |
| Subscription PATCH, suspend, reactivate | ✓ | ✓ | — | — |
| Resend invite | ✓ | ✓ | — | — |
| `GET /platform/health/*` | ✓ | ✓ | ✓ | ✓ |
| `GET /platform/dlq`, replay, discard | ✓ | — | — | ✓ |
| `GET /platform/audit` | ✓ | ✓ | ✓ | ✓ |
| Operator CRUD | ✓ | — | — | — |
| Support sessions + read proxies | ✓ | — | ✓ | — |

### `lastActivityAt` derivation (read-model)

Computed per tenant on list/detail — **not** stored in MVP. Worst-of:

```sql
SELECT GREATEST(
  COALESCE((SELECT MAX(d.last_message_at) FROM devices d WHERE d.tenant_id = t.id), '-infinity'::timestamptz),
  COALESCE((SELECT MAX(ae.occurred_at) FROM audit_entries ae WHERE ae.tenant_id = t.id), '-infinity'::timestamptz),
  COALESCE((SELECT MAX(u.created_at) FROM users u
            JOIN tenant_memberships tm ON tm.user_id = u.id AND tm.tenant_id = t.id), '-infinity'::timestamptz)
) AS last_activity_at
FROM tenants t
WHERE t.id = $1
```

`org_users.last_active` is a string catalog field — prefer device telemetry + `audit_entries.occurred_at` for consistency. Materialize only if directory p95 exceeds budget (Q4).

### Response examples

**`GET /platform/tenants` → item (`PlatformTenantSummary`)**

```json
{
  "id": "org_acme",
  "name": "Acme Fleet",
  "plan": "professional",
  "status": "active",
  "createdAt": "2026-01-15T10:00:00Z",
  "countryCode": "MA",
  "timezone": "Africa/Casablanca",
  "defaultLocale": "fr",
  "counts": {
    "vehicles": 42,
    "devices": 38,
    "users": 7,
    "onlineDevices": 30,
    "offlineDevices": 8
  },
  "lastActivityAt": "2026-08-23T18:30:00Z",
  "quotaUtilization": {
    "vehicles": 0.42,
    "devices": 0.38,
    "seats": 0.28
  }
}
```

**`GET /platform/health/summary`**

```json
{
  "asOf": "2026-08-23T19:00:00Z",
  "tenants": {
    "total": 120,
    "active": 105,
    "trialing": 8,
    "suspended": 3,
    "degraded": 7,
    "critical": 2
  },
  "devices": {
    "total": 4200,
    "online": 3800,
    "stale": 250,
    "offline": 150
  },
  "ingestion": {
    "outboxPending": 12,
    "dlqPending": 5,
    "oldestOutboxAgeSec": 45
  },
  "services": {
    "api": "ready",
    "database": "ready",
    "routing": { "configured": true, "healthy": true }
  }
}
```

**`GET /platform/tenants/{id}/health`**

```json
{
  "status": "degraded",
  "asOf": "2026-08-23T19:00:00Z",
  "signals": [
    { "code": "connectivity", "level": "degraded", "detail": "12/40 devices offline or stale" },
    { "code": "quota", "level": "ok", "detail": "vehicles 42/100" }
  ],
  "recommendedActions": [
    "Review device power on stale fleet",
    "Confirm billing status with customer"
  ]
}
```

**`platform_audit_entries` row (API shape)**

```json
{
  "id": "pa_01h…",
  "operatorId": "pop_01h…",
  "operatorEmail": "ops@ostoul.com",
  "action": "platform.tenant.suspend",
  "targetTenantId": "org_acme",
  "targetTenantName": "Acme Logistics",
  "targetResource": "subscription",
  "reason": "Non-payment — invoice #4521",
  "beforeData": { "status": "past_due" },
  "afterData": { "status": "suspended" },
  "ip": "203.0.113.1",
  "requestId": "trace-abc",
  "occurredAt": "2026-08-23T19:05:00Z"
}
```

---

## Appendix B — Frontend reuse (ostoul-web → ostoul-control)

Mirror stack: React 19, Vite 7, TypeScript, custom CSS tokens, i18next (en/fr/ar). **Separate deploy and trust boundary** — do not share bundle or localStorage with fleet web.

### Copy or adapt (high value)

| Asset | ostoul-web path | ostoul-control use |
|-------|-----------------|-------------------|
| Design tokens | `src/styles/tokens.css` | Brand parity |
| UI primitives | `src/components/ui/*` | Tables, buttons, panels, empty states |
| Brand mark | `src/components/brand/OstoulMark.tsx` | Login + sidebar |
| HTTP core | `src/lib/api/client.ts` — `request()`, refresh single-flight, `ApiError` | Extract ~200 lines → `lib/api/platformClient.ts` |
| Session pattern | In-memory access JWT; refresh in storage | Refresh in **`sessionStorage`** (`ostoul_control_refresh`) — stricter than web |
| Login + MFA UX | `src/views/LoginView.tsx` | Adapt endpoints to `/platform/auth/*` |
| Overlays | `AppDialog.tsx`, `ToastStack.tsx`, `FormModal.tsx` | Confirm modals, toasts |
| Monitoring | `src/lib/monitoring.ts`, `ErrorBoundary.tsx` | Optional separate Sentry DSN |
| i18n scaffold | `src/i18n/index.ts` | Control-specific keys only |
| Vite shell | `vite.config.ts` (proxy, env) | Port **5174**; proxy `/api` → api |

### Adapt (partial)

| Asset | Adaptation |
|-------|------------|
| `AppShell`, `Topbar` | Ops sidebar (~6 items), not fleet nav |
| `DataTable` | Default compact density |
| `LoginView` | Remove signup; add MFA enroll on first login |
| `rbac.ts` | Platform roles (`PlatformOwner`, …) — not tenant Admin/Dispatcher |

### Do **not** copy

| Asset | Reason |
|-------|--------|
| `OstoulProvider`, `bootstrapApi.ts`, `catalogLoaders.ts` | Fleet state machine |
| `App.tsx`, most `src/views/*` | Entire fleet product |
| `data/nav.ts` | 80-item sidebar |
| MapLibre / `positionsStream` / `fleetSocket` | No map in MVP |
| PWA / offline driver queue | Not field-facing |
| Full 5k-line `client.ts` | Domain-specific tenant APIs |

### Planned ostoul-control structure

```
ostoul-control/src/
  app/ControlProvider.tsx    # auth, theme, toasts, dialogs only
  app/routing.ts
  app/state.ts
  components/layout/         # AppShell, Sidebar, Topbar
  components/ui/             # from ostoul-web
  components/security/       # RiskConfirmModal, ReasonField, MfaStepUpModal
  lib/api/platformClient.ts
  lib/auth/session.ts
  lib/rbac.ts
  views/                     # see Appendix C + docs/layout.md
  i18n/
  styles/tokens.css
```

Defer `@ostoul/web-core` shared package until control UI stabilizes (copy first).

### Client headers

| Header | Value |
|--------|-------|
| `X-Ostoul-App` | `ostoul-control/<semver>` |
| `X-Ostoul-Requested-With` | `OstoulControl` |

---

## Appendix C — Operator workflows

Step-by-step flows for MVP screens. High-risk steps use **RiskConfirmModal**: reason (required) + typed confirmation + MFA step-up token (header e.g. `X-Ostoul-Mfa-Step-Up` — define in OpenAPI during P1).

### C1 — Login and first MFA enroll

```mermaid
sequenceDiagram
  participant Op as Operator
  participant UI as ostoul-control
  participant API as /platform/auth

  Op->>UI: email + password
  UI->>API: POST /login
  alt MFA not enrolled
    API-->>UI: mfa_enroll_required + interim token
    UI->>Op: show QR + backup codes
    Op->>UI: TOTP code
    UI->>API: POST /mfa/setup
  else MFA enrolled
    API-->>UI: mfa_challenge + interim token
    Op->>UI: TOTP code
    UI->>API: POST /mfa/verify
  end
  API-->>UI: access + refresh tokens
  UI->>API: GET /me
  UI->>Op: Dashboard or last route
```

1. No public signup link on login page.
2. Access token in memory; refresh in `sessionStorage`.
3. Idle warning at 12 min; re-auth at 15 min access expiry.
4. Failed login: generic error (no email enumeration).

### C2 — Provision tenant

**Screen:** `/tenants/new` (single page in MVP).

| Step | Fields | Validation |
|------|--------|------------|
| 1 Company | name, countryCode, timezone, defaultLocale, currency | locale ∈ en/fr/ar; timezone IANA |
| 2 Commercial | plan, status (active/trialing), trialEndsAt if trialing | `billing.ValidPlan` |
| 3 Admin | name, email, inviteOnly (default true) | email unique platform-wide |
| 4 Confirm | reason (required), review summary | — |

**On submit:**

1. UI obtains MFA step-up token (high-risk).
2. `POST /platform/tenants` with full body + step-up header.
3. API: single transaction → audit `platform.tenant.create` → `201`.
4. UI: success toast + link to `/tenants/{id}`.
5. If `inviteOnly`: show "Invite sent to {email}" — no password shown.

**Errors:** `409 email_exists` → inline on email; `400` → field errors; `403` → missing step-up.

### C3 — Suspend tenant

**Entry:** Tenant detail → Actions tab → Suspend.

1. Operator clicks **Suspend**.
2. **RiskConfirmModal**:
   - Reason (required)
   - Type tenant name to confirm
   - MFA step-up
3. `POST /platform/tenants/{id}/suspend` with `{ "reason": "…" }`.
4. API: `subscriptions.status = suspended`; audit with before/after.
5. UI: status pill → `suspended`; banner "Tenant cannot access fleet APIs".

**Reactivate:** same modal; `POST …/reactivate`; reason required; MFA step-up.

### C4 — Change plan

**Entry:** Tenant detail → Subscription tab or Actions.

1. Operator selects new plan.
2. If Stripe live: warning "Update Stripe subscription manually if needed" (MVP).
3. RiskConfirmModal: reason + MFA step-up.
4. `PATCH /platform/tenants/{id}/subscription` with `{ plan, reason }`.
5. UI refreshes read-only entitlements list (derived from plan).

### C5 — Platform health triage

**Entry:** Dashboard or `/health`.

1. `GET /platform/health/summary` → summary cards.
2. `GET /platform/health/tenants/degraded` → table.
3. Row click → tenant detail Overview (`GET …/health` signals).
4. Ops role: DLQ section → replay/discard with RiskConfirmModal + audit.
5. Ops role: ingestion trend chart from `GET /platform/health/ingestion/history` (hourly buckets from outbox/DLQ tables).
6. Optional: **Open Grafana** when `VITE_GRAFANA_URL` is set (external observability — `deploy.md` §13.1).

Kafka lag: ops runbook (`deploy.md` §13.1) — not product UI in MVP.

### C6 — Resend admin invite (medium risk)

1. Users tab → Admin row → **Resend invite**.
2. Simple confirm (reason optional); no MFA step-up in MVP.
3. `POST /platform/tenants/{id}/admins/{userId}/resend-invite`.
4. Toast: "Invite resent".

### C7 — Support session (Phase 7)

**Entry:** `/support` — tenant **picker** (searchable directory; not raw id field).

1. Operator selects tenant (+ optional approval ref / TTL).
2. **RiskConfirmModal**: reason + type **tenant name** to confirm + MFA step-up.
3. `POST /platform/support/sessions` → shell **banner** appears.
4. Detail `/support/{id}` loads scoped GET proxies (vehicles, devices, positions, alerts).
5. End: RiskConfirmModal (confirm tenant name) → `POST …/end` → banner clears; audits `platform.support.session.end`.

**Never:** mint `aud=ostoul` JWTs; call immobilize / exports / GDPR from control.