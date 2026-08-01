# Feature: Commercial Full (I14)

| Field | Value |
|-------|-------|
| **Status** | implemented |
| **Owner** | product |
| **Created** | 2026-08-01 |
| **Updated** | 2026-08-01 |
| **Iteration** | I14 |
| **Related ADRs** | [ADR-0011](../adr/0011-stripe-billing.md) |

## Goal / problem statement

Billing and GDPR leave I8 skeleton depth: tenants need a real plan-change path and downloadable export artifacts.

## Scope

### In scope

- Stripe Checkout + Customer Portal when `OSTOUL_STRIPE_*` configured (ADR-0011)
- Webhook sync of `subscriptions` + `tenants.plan`
- Admin `PATCH /billing/plan` when Stripe unset
- GDPR export → JSON artifact in object storage; `GET /gdpr/requests/{id}/download`
- Expanded erase: users + org_users; drivers + messages + position attribute PII keys
- SSO **login** discover/start/callback hard-gated on `sso` entitlement

### Out of scope

- Full Stripe product catalog UI / invoices list
- Legal hold workflows beyond `held` status
- Zip multi-file exports (JSON single artifact is v1)

## SSO login entitlement decision

**Hard gate:** `GET /auth/sso/discover` returns `found: false` (with `reason=plan_required`) when a connection exists but the tenant plan lacks `sso`. `Start` / `Callback` return 403 `plan_required`.

Rationale: a plan downgrade must stop SSO browser login. Admin CRUD create remains gated separately. Do **not** allow login solely because a connection row exists.

## API changes

| Method | Path | Notes |
|--------|------|-------|
| GET | `/billing/subscription` | Adds period end, cancel flag, checkout/portal availability |
| POST | `/billing/checkout-session` | Stripe Checkout URL |
| POST | `/billing/portal-session` | Customer Portal URL |
| PATCH | `/billing/plan` | Admin manual plan set |
| POST | `/billing/stripe/webhook` | Signature-verified sync |
| GET | `/gdpr/requests/{id}/download` | Completed export artifact |

## Database changes

- `migrations/000028_commercial_full_i14.sql`
  - `subscriptions.provider*`, `current_period_end`, `cancel_at_period_end`
  - `gdpr_requests.artifact_*`

## Erase checklist (legal review)

| Subject | Tables / fields |
|---------|-----------------|
| `user:` / email | `users` (name, email, password_hash, status); matching `org_users` |
| `driver:` | `drivers` (name, phone, status); `driver_messages.body`; `positions.attributes` keys `driverName`/`driverPhone`/`phone`/`email`/`driver` on vehicles assigned to that driver |

## UI changes

- Billing: Upgrade / Manage billing CTAs when Stripe configured; period end + entitlements
- GDPR list: Download link on completed exports

## Env

| Var | Purpose |
|-----|---------|
| `OSTOUL_STRIPE_SECRET_KEY` | Enables provider |
| `OSTOUL_STRIPE_WEBHOOK_SECRET` | Webhook HMAC |
| `OSTOUL_STRIPE_PRICE_{STARTER,PROFESSIONAL,ENTERPRISE}` | Price ids |
| `OSTOUL_STRIPE_SUCCESS_URL` / `CANCEL_URL` / `PORTAL_RETURN_URL` | Redirect defaults |

## Exit

- Tenant can change plan via Stripe or `PATCH /billing/plan`
- Completed GDPR export yields downloadable file
- Erase covers agreed tables above
- SSO login gated without `sso` plan
