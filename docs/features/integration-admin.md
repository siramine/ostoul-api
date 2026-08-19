# Feature: Integration admin UX (COMP-06)

| Field | Value |
|-------|-------|
| **Status** | done |
| **Owner** | platform |
| **Created** | 2026-08-19 |
| **Updated** | 2026-08-19 |
| **Wave** | Competitive Wave 1 — COMP-06 (W1-06) |
| **Related** | [admin-real.md](admin-real.md) · [device-integ.md](device-integ.md) · [competitive-implementation-plan.md](../competitive-implementation-plan.md) |

## Goal / problem statement

Ostoul ships API keys (`ost_…`), outbound webhooks with HMAC signing, and delivery logs — but integration management is **fragmented**:

- API keys and webhooks live on separate nav items with no shared context.
- Failed webhook deliveries retry automatically (worker backoff) but operators cannot **inspect or manually resend** from the UI.
- API key scopes are free-text; partners lack **preset templates** (read-only telemetry vs dispatch write).
- CSV import history (fuel card, onboarding, dispatch jobs) is scattered across audit log and fuel import tables.
- Enterprise buyers expect an **in-product partner onboarding guide**, not a PDF emailed by sales.

COMP-06 unifies integration admin into one hub without inventing a second backend — reuse `/api-keys`, `/webhooks`, and existing HMAC delivery worker.

## Scope

### In scope

1. **Integration hub summary API** — counts of API keys, webhooks, recent failed deliveries.
2. **API key templates** — static scoped presets (`read`, `read,write`, admin, telemetry, dispatch).
3. **Import job history** — unified list: fuel imports + audit-backed onboarding/dispatch CSV imports.
4. **Partner guide** — in-product onboarding doc (auth, headers, webhooks, rate limits, support path).
5. **Webhook delivery retry** — `POST …/deliveries/{id}/retry` resets failed rows to pending.
6. **Web integration hub** — Administration landing unifying keys, webhooks, delivery log, templates, guide, import history.
7. **Retry/resend UX** — failed delivery rows with retry CTA + deep link to webhook detail.
8. **i18n** — en / fr / ar hub chrome.

### Out of scope

- Public partner marketplace / OAuth apps
- Per-key IP allowlists (enterprise admin gap — defer)
- Webhook payload transformation or filtering DSL
- Mobile Fleet Manager integration UX
- New webhook event types

## Dependencies

- Domains: `internal/catalog`, `internal/webhooks`, `internal/fuelanalytics`, `internal/auth`
- Feature docs: [admin-real.md](admin-real.md), [device-integ.md](device-integ.md), [fuel-card-import.md](fuel-card-import.md)
- Entitlements: `api_keys` (hub base + keys); webhooks remain on existing auth gates; import sections gated per source (`fuel_analytics`, `onboarding`, `dispatch_ops`)

## API changes

| Method | Path | Purpose |
|--------|------|---------|
| GET | `/api/v1/integrations/hub/summary` | Key/webhook counts + recent failed deliveries (Slice A) |
| GET | `/api/v1/integrations/api-key-templates` | Scoped key presets (Slice A) |
| GET | `/api/v1/integrations/hub/partner-guide` | In-product partner onboarding sections (Slice A) |
| GET | `/api/v1/integrations/hub/import-jobs` | Unified import history (Slice A) |
| POST | `/api/v1/webhooks/{id}/deliveries/{deliveryId}/retry` | Manual resend of failed delivery (Slice A) |

**Auth / tenant:** Admin for key create (existing); hub reads Viewer+ with entitlement `api_keys`. Webhook retry requires Write. Import sections omitted when entitlement missing (not 403 for whole payload).

## Database changes

None — retry resets `webhook_deliveries.status` / `next_attempt_at`; import history reads existing tables + audit.

## Event changes

None.

## UI changes (ostoul-web)

| Surface | Change |
|---------|--------|
| Administration → Integrations | Hub landing: summary strip, tabs for keys / webhooks / deliveries / imports / partner guide (Slice B) |
| Devices → Webhooks | Deep link from hub; delivery log panel (Slice B/C) |
| Administration → API Keys | Template picker on create; hub deep link (Slice B) |
| Failed delivery rows | Retry button + link to webhook (Slice C) |
| i18n | en / fr / ar keys (Slice D) |

## Edge cases

- Starter plan without `api_keys` → 403 `plan_required` on hub routes.
- Retry on success/pending delivery → 409 `conflict`.
- Retry on delivery belonging to another tenant/webhook → 404.
- Fuel import history omitted when `fuel_analytics` missing; onboarding imports omitted without `onboarding`.
- API key templates are advisory — scopes still validated server-side on create.
- Webhook worker max attempts (5) reset on manual retry.

## Rollout plan

1. **Slice A** — hub read APIs + delivery retry; update OpenAPI + `api/implemented.md`. ✅
2. **Slice B** — ostoul-web integration hub landing (unify keys + webhooks + guide). ✅
3. **Slice C** — delivery log inspection + retry UX + deep links from failures. ✅
4. **Slice D** — en / fr / ar i18n polish. ✅

## Acceptance (COMP-06 exit)

- [x] Operator opens one Integrations hub and manages keys + webhooks without hunting nav (Slice B)
- [x] Failed webhook delivery can be retried from UI (Slice A/C)
- [x] API key create offers scoped templates (Slice B)
- [x] Import job history visible for fuel + CSV onboarding/dispatch when entitled (Slice A/B)
- [x] Partner guide readable in-product (Slice B/D)
- [x] en / fr / ar hub chrome shipped (Slice D)

## Open questions

- Q1: Separate `webhooks` entitlement? **Default:** no — hub gated on `api_keys`; webhook CRUD stays on existing auth (Pro+ via plan bundle).
- Q2: Cross-webhook delivery log vs per-webhook only? **Default:** hub shows recent failures across all webhooks; detail per webhook unchanged.
- Q3: Store import job rows in new table? **Default:** no — aggregate fuel imports + audit for v1.
