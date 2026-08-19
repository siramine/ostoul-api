# Billing model

```
Subscription
  id, tenant_id
  plan: starter|professional|enterprise
  status: active|trialing|past_due|canceled|suspended
  stripe_subscription_id?
  current_period_start, current_period_end

Entitlement (derived from plan)
  key: dispatch|school_transport|waste|cold_chain|...
  enabled: bool
```

Entitlements gate API routes and mobile vertical visibility via `GET /billing/subscription`. Stripe Checkout/Portal handle mutations when configured; admin `PATCH /billing/plan` is break-glass only.

Related: [billing-trials](../features/billing-trials.md) · [api/entitlement-matrix](../api/entitlement-matrix.md)
