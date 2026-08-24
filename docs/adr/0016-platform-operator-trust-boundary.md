# ADR-0016: Platform operator trust boundary

| Field | Value |
|-------|-------|
| **Status** | accepted |
| **Date** | 2026-08-23 |
| **Updated** | 2026-08-24 (Phase 7 support sessions) |
| **Deciders** | Ostoul platform |
| **Related** | [ADR-0003](0003-multi-tenant-row-model.md) · [ADR-0006](0006-jwt-and-oidc-skeleton.md) · [features/platform-control.md](../features/platform-control.md) |

## Context

Ostoul is multi-tenant SaaS (ADR-0003). Every shipped HTTP route today assumes a **tenant principal**: JWT claim `tenant_id`, membership checks, repository filters, and billing gates. Tenant onboarding today uses `cmd/bootstrap` or public signup — there is no product UI for the Ostoul SaaS owner to list, inspect, provision, or manage tenants without SQL.

`docs/architecture.md` previously deferred cross-tenant administration to a “future ADR”. [enterprise-governance-depth.md](../features/enterprise-governance-depth.md) (COMP-12) shipped **tenant-scoped** break-glass only — explicitly **not** Ostoul staff impersonation.

We need an operator control plane that:

- Onboards and manages customers without weakening tenant isolation
- Never authorizes platform routes with ordinary tenant JWTs
- Never introduces a “god tenant” or bypasses repository-level `tenant_id` scoping
- Accesses data only through Ostoul API/services (same Postgres, scoped queries — not ad-hoc SQL from the control UI)

## Decision

Introduce a **parallel platform operator domain**, separate from tenant users:

1. **Identity** — `platform_operators` table (not `users` + special membership). Bootstrap via CLI only in MVP; no public signup.
2. **JWT audience** — platform tokens use `aud=ostoul_platform` (refresh: `ostoul_platform_refresh`; MFA intermediate: `ostoul_platform_mfa`). Platform JWTs carry **no** `tenant_id`.
3. **HTTP namespace** — `/api/v1/platform/*` with dedicated middleware `requirePlatform()`. Tenant middleware `require()` **rejects** platform JWTs; platform middleware **rejects** `aud=ostoul`, API keys, and SCIM tokens.
4. **Tenant targeting** — platform handlers take explicit `{tenantId}` path parameters and pass them into existing domain services. Repository interfaces stay tenant-scoped; new read-model queries live in `internal/platformcontrol/`.
5. **Audit** — append-only `platform_audit_entries` (separate from tenant `audit_entries`). Every privileged platform mutation is logged with operator, target tenant, reason (when required), and before/after where applicable.
6. **Client** — new repo **`ostoul-control`**: separate origin, deployment, CSP, and session store from `ostoul-web`.
7. **Commercial model unchanged** — entitlements remain plan-derived (`billing.PlanEntitlements`). Platform operators change **plan/status** via `billing.Service`; no arbitrary entitlement-flag writes. Per-tenant quota overrides are out of MVP scope.

### Explicit non-goals (MVP)

- Minting tenant JWTs (`aud=ostoul`) or silent cross-tenant impersonation
- Platform routes for immobilize, exports, GDPR erase, or other high-impact tenant mutations
- Weakening or removing repository `tenant_id` filters
- Hard-coded owner emails or user IDs

### Amendment — Phase 7 support sessions (2026-08-24)

Time-limited **platform support sessions** are the approved way for Ostoul staff to inspect tenant fleet data without borrowing a customer account:

1. **Session row** — `platform_support_sessions`: operator, tenant, mandatory reason, expiry, optional tenant approval reference, links to platform audit ids on start/end.
2. **Auth stays platform** — Operators continue using `aud=ostoul_platform` JWTs. **Never** mint or return `aud=ostoul` / `school_parent` tokens for support access.
3. **Scoped read proxies only** — Active sessions unlock GET proxies under `/api/v1/platform/support/sessions/{id}/…` (vehicles, devices, latest positions, alerts). Proxies pass the session’s `tenant_id` into existing tenant-scoped services — they do not remove repository filters.
4. **Hard exclusions** — No platform proxies for immobilize, exports, GDPR erase/export, or other high-impact mutations.
5. **Controls** — Create and end require reason + MFA step-up; both write `platform_audit_entries`. UI must show a persistent banner while a session is active.
6. **Permission** — `platform.support` (PlatformOwner, PlatformSupport).

Silent impersonation (staff acting as a tenant user JWT) remains rejected.

## Consequences

### Positive

- Clear trust boundary testable in CI (audience + middleware rejection tests)
- Operators can onboard and troubleshoot without SQL or shared tenant Admin accounts
- Tenant isolation guarantees preserved; cross-tenant reads are explicit, audited, and permission-gated

### Negative / trade-offs

- Second auth stack to maintain (platform login, MFA, refresh, denylist)
- Cross-tenant aggregates must be carefully reviewed to avoid data leaks in list/detail DTOs
- Stripe plan changes from platform may need manual sync when live billing is enabled (documented in feature doc)

## Alternatives considered

| Alternative | Why rejected |
|-------------|--------------|
| Special “platform” tenant + Admin user | Still tenant JWT; blurs trust boundary; tempts bypass of tenant checks |
| Reuse tenant JWT + `X-Org-Id` switching | Cannot list all tenants; still membership-bound; unsafe elevation pattern |
| Direct Postgres access from control UI | Violates requirement; bypasses audit and business rules |
| Single JWT audience with `platform: true` claim | Easier to misconfigure; audience split is harder to get wrong in middleware |
