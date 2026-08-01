# ADR-0011: Stripe Checkout + Customer Portal for billing

| Field | Value |
|-------|-------|
| **Status** | accepted |
| **Date** | 2026-08-01 |
| **Deciders** | Ostoul platform |

## Context

I8 shipped plan entitlements and a `subscriptions` row mirror, but plan changes were ops-only (DB / seed). Tenants need a self-serve upgrade path without building a payment processor.

## Decision

**v1 commercial provider = Stripe** when `OSTOUL_STRIPE_SECRET_KEY` is set:

1. **Checkout Session** (`POST /billing/checkout-session`) — subscribe or upgrade to a price mapped from plan slug (`starter` / `professional` / `enterprise`).
2. **Customer Portal** (`POST /billing/portal-session`) — manage payment method, cancel-at-period-end.
3. **Webhook** (`POST /billing/stripe/webhook`) — signature-verified sync of `subscriptions` + `tenants.plan`.

When Stripe env is unset, Checkout/Portal return `unavailable`; ops changes plan via **`PATCH /billing/plan`** (admin). Entitlement checks continue to read `tenants.plan`.

Source of truth for feature gates remains **`tenants.plan`**; `subscriptions` holds provider ids, status, and period metadata.

## Consequences

### Positive

- Self-serve upgrades without inventing a payment stack
- Honest UI: hide Upgrade/Manage CTAs when provider unset
- Manual admin path for local/dev and non-Stripe tenants

### Negative / trade-offs

- Price IDs are env-configured; product catalog lives in Stripe Dashboard
- Webhook must be reachable (Stripe CLI for local)
- Downgrade mid-cycle depends on Stripe proration settings

## Alternatives considered

- Manual plan admin only — insufficient for SaaS self-serve (kept as fallback)
- Paddle / Lemon Squeezy — similar; Stripe is the common ops default
- Full Stripe Billing UI embed — heavier than Checkout + Portal for v1
