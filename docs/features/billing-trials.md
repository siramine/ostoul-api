# Feature: Billing trials (product UX)

| Field | Value |
|-------|-------|
| **Status** | implemented |
| **Owner** | platform |
| **Created** | 2026-08-12 |
| **Updated** | 2026-08-12 |
| **Wave** | IPC W10 |
| **Related** | [commercial-full](commercial-full.md) · [incomplete-present-closure-plan](../incomplete-present-closure-plan.md) (P10, D10) · ADR-0011 |

## Goal / problem statement

`trialing` is treated like `active` with no end date or product UX. Operators need an explicit trial window, countdown, convert path (Checkout / contact), and a hard stop when the trial ends without payment — while billing recovery routes stay reachable.

## Locked decisions (D10)

| # | Decision |
|---|----------|
| **D10** | Status `trialing` + `subscriptions.trial_ends_at` (timestamptz nullable). |
| Entitlements | While `trialing` and before end → **`PlanEntitlements(locked plan)`**. Locked plan = plan on `tenants.plan` / `subscriptions.plan` set by admin `PATCH /billing/plan` or Stripe Checkout / `customer.subscription.*`. **Not** a special trial-only entitlement set. |
| Default plan | If a trial is started **without** an explicit plan (admin or Checkout), keep / set **starter** (D10 “starter unless Checkout chose a plan”). W10’s older “Professional default” wording is **superseded** by D10. |
| Expiry | At/after `trial_ends_at` without convert → persist status **`expired`** (also accept `canceled` from Stripe deleted) → same `subscription_inactive` gate as unpaid; **billing routes remain reachable**. |
| Stripe | Map Stripe subscription `status=trialing` and `trial_end` onto local status + `trial_ends_at`. Convert / paid → `active` and clear `trial_ends_at`. |
| Admin | `PATCH /billing/plan` may set `status: trialing` + `trialEndsAt` (when Stripe unset, or break-glass when Stripe live). |

## Scope

### In scope

- Migration: `subscriptions.trial_ends_at`
- `GET /billing/subscription` → `trialEndsAt`, `trialDaysLeft`
- Admin PATCH + Stripe webhook paths for trialing / trial end
- Lazy expiry on read (GetSubscription / Require) when trial elapsed
- Web: Billing trial panel + app-shell / topbar trial banner; CTA Checkout or contact
- Tests + OpenAPI + `docs/api/implemented.md`

### Out of scope

- Auto-creating trials on every signup (ops/admin or Stripe trial periods only in this wave)
- Email/SMS dunning sequences beyond UI banner
- Invoice-item rental trials
- Changing plan packaging / entitlement matrix (W12)

## API

| Method | Path | Auth | Behavior |
|--------|------|------|----------|
| GET | `/billing/subscription` | Bearer | Includes `trialEndsAt?`, `trialDaysLeft?` when applicable |
| PATCH | `/billing/plan` | Admin | Body may include `status`, `trialEndsAt` in addition to `plan` |
| POST | `/billing/stripe/webhook` | Stripe sig | Syncs `trialing` + `trial_end` |

### Subscription fields (additive)

| Field | Type | Notes |
|-------|------|-------|
| `trialEndsAt` | RFC3339 string | Present when set (including after expiry until cleared on convert) |
| `trialDaysLeft` | integer | Ceiling of remaining duration while `status=trialing` and not yet ended; `0` when ended/expired |

### PATCH `/billing/plan` body

```json
{
  "plan": "professional",
  "status": "trialing",
  "trialEndsAt": "2026-09-12T00:00:00Z"
}
```

- `plan` required (existing).
- `status` optional: `active` \| `trialing` (other statuses remain Stripe-driven).
- When `status=trialing`, `trialEndsAt` is required and must be in the future.
- When `status=active` or omitted without trial fields → `active`, clear `trial_ends_at` (current plan-set behavior).

## Behavior

1. **Active trial:** `status=trialing`, `now < trial_ends_at` → entitlements of locked plan; core APIs allowed.
2. **Expired trial:** on GetSubscription/Require, if still `trialing` and `now >= trial_ends_at` → UPDATE to `expired`; gate with `meta.reason=subscription_inactive`.
3. **Convert:** Checkout completed / subscription `active` → clear trial fields; entitlements follow paid plan.

## Web

- **Billing:** show trial end + days left; primary CTA Checkout (when `checkoutAvailable`) else “Contact” (`mailto:sales@ostoul.com`).
- **Topbar / shell banner:** visible when `status=trialing` and trial not yet expired; same CTAs; navigates to Billing or Checkout.

## Exit criteria

- Trial tenant sees countdown (`trialDaysLeft` / banner).
- After end without pay, core APIs return **403** `subscription_inactive`; `/billing/*` still **200**.
- Stripe `trialing` + `trial_end` round-trips into GET subscription fields.
