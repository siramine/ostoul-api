# Feature: Commercial (I8)

| Field | Value |
|-------|-------|
| **Status** | implemented |
| **Owner** | product |
| **Created** | 2026-08-01 |
| **Updated** | 2026-08-01 |
| **Related ADRs** | ADR-0006, ADR-0009 |

## Goal / problem statement

SaaS tenants need plan-based feature gates, enterprise SSO login (not admin CRUD only), and GDPR export/erase that reaches a terminal state.

## Scope

### In scope

- Billing subscription skeleton (`GET /billing/subscription`) reading `tenants.plan` + `subscriptions`
- Entitlement checks: Starter lacks `sso` / `ota` / `exports` / `api_keys` / `gdpr`; Enterprise has all
- OIDC JWKS RSA parse; Keycloak compose profile `oidc` (ADR-0009)
- SSO login: discover / start / callback → Ostoul JWT
- GDPR worker: queued → processing → completed|held

### Out of scope

- Payment provider / Stripe → **I14** ([commercial-full](commercial-full.md), ADR-0011)
- Full SCIM `/scim/v2/Users` → **I13**
- Token denylist → **I13**

## API changes

- `GET /billing/subscription`
- `GET /auth/sso/discover`, `POST /auth/sso/start`, `POST /auth/sso/callback`
- Plan gates on SSO create, OTA start, exports create, API key create, GDPR create

## Database changes

- Migration `000023_commercial_i8.sql`: `subscriptions`, SSO client columns, GDPR worker columns

## UI changes

- Login: Continue with SSO
- Administration: Billing (plan + entitlements)

## Exit

- Tenant gated by plan flag (403 + `meta.reason=plan_required`)
- GDPR request reaches terminal status via worker
