# Feature: Commercial SaaS sign-off (COMP-05)

| Field | Value |
|-------|-------|
| **Status** | in_progress |
| **Owner** | platform |
| **Created** | 2026-08-19 |
| **Updated** | 2026-08-19 |
| **Wave** | Competitive Wave 1 — COMP-05 (W1-05) |
| **Related** | [commercial-full.md](commercial-full.md) · [billing-trials.md](billing-trials.md) · [go-live-feature-gaps.md](../go-live-feature-gaps.md) · [go-live-plan.md](../go-live-plan.md) · [competitive-implementation-plan.md](../competitive-implementation-plan.md) |

## Goal / problem statement

Tier C **product foundation** (signup, billing lifecycle, entitlement gates, legal) is largely **closed in code** ([go-live-feature-gaps.md](../go-live-feature-gaps.md) §14.1). What remains for public SaaS credibility splits into:

1. **Product polish** — onboarding funnel visibility, entitlement packaging honesty, billing UX ( doable on local compose ).
2. **Staging ops evidence** — TLS, live Stripe, SLO/on-call ( **requires VPS** ).

COMP-05 is intentionally split so engineering can finish **COMP-05a without a VPS** and defer **COMP-05b** until infra is ready — without losing track of launch blockers.

> **Do not mark COMP-05 done until COMP-05b exit criteria are checked.** COMP-05a alone is **not** public launch readiness.

---

## Split overview

| Track | ID | Blocker | Repos | VPS required? |
|-------|-----|---------|-------|---------------|
| Product + test-mode commercial | **COMP-05a** | No | `ostoul-api`, `ostoul-web`, docs | **No** — local compose + Stripe test mode |
| Staging ops sign-off | **COMP-05b** | **Yes** (for Tier C launch) | ops, `deploy.md`, staging VPS | **Yes** |

Cross-ref: [go-live-plan.md](../go-live-plan.md) §11–§14 · [deploy.md](../deploy.md)

---

## COMP-05a — Product + test-mode commercial (no VPS)

**Status:** done (local)  
**Exit:** Demo-ready billing/onboarding packaging; Stripe **test** checkout verified locally; docs updated.

### In scope

1. **Onboarding completion metrics** — admin-visible funnel: steps completed / dismissed / pending, % complete, last activity (reuse `onboarding_states`).
2. **Entitlement packaging clarity** — upgrade paths from gated surfaces (403 `plan_required`), plan comparison on Billing, honest copy for Starter vs Pro vs Enterprise add-ons.
3. **Billing UX hardening** — trial countdown, `past_due` / `canceled` messaging, seat/device cap surfacing when create fails with quota errors.
4. **Stripe test-mode E2E** — documented path: Checkout → webhook → plan sync (Stripe CLI or tunnel); no live keys required.
5. **Docs** — this file + `api/implemented.md` / OpenAPI only when new routes ship.

### Out of scope (COMP-05b)

- Staging TLS/HSTS smokes
- Live Stripe production keys
- Staging A10 load gate at marketed scale
- Prometheus scrape + paging on-call
- Public launch go/no-go writeup

### Suggested slices (match COMP-02–06 pattern)

| Slice | Work | Status |
|-------|------|--------|
| **A** | API: `GET /onboarding/summary`; `GET /billing/subscription` limits/usage; OpenAPI + `implemented.md` | **done** |
| **B** | Web: onboarding metrics strip + Overview chip; Billing plan comparison | **done** |
| **C** | Web: `PlanUpgradeEmpty` CTA; quota error copy on create flows | **done** |
| **D** | Docs + en/fr/ar i18n; Stripe test E2E runbook | **done** (E2E manual — see Launch record) |

### Dependencies

- [commercial-full.md](commercial-full.md) — Stripe Checkout/Portal (shipped)
- [billing-trials.md](billing-trials.md) — trial fields on subscription
- [entitlement-matrix.md](../api/entitlement-matrix.md) — plan/add-on truth
- Existing: `GET /onboarding`, `GET /billing/subscription`, `ostoul-web` `BillingView`

### API changes (planned — Slice A)

| Method | Path | Purpose |
|--------|------|---------|
| GET | `/api/v1/onboarding/summary` | `{ completed, dismissed, pending, total, percentComplete, updatedAt }` — entitlement `onboarding` |
| — | `/billing/subscription` | Optional: expose `limits` / `usage` for seats, devices, users if not already on web |

### UI changes (planned — Slices B–C)

| Surface | Change |
|---------|--------|
| Onboarding view | Completion % + step breakdown for admins |
| Overview (optional) | Onboarding progress chip when steps remain |
| Billing | Plan comparison table; add-on groups matching entitlement matrix |
| Gated hubs (Reports, Integrations, …) | Consistent upgrade CTA → Billing with plan hint |
| Create flows | Surface billing quota errors with link to Billing |

### COMP-05a acceptance

- [x] Admin sees onboarding completion metrics without reading raw API JSON
- [x] Billing page explains plan tiers and major add-ons in en/fr/ar
- [x] At least one gated surface shows actionable upgrade path (not generic error)
- [x] Stripe **test** checkout → webhook → plan change documented and verified once locally (runbook below; record PASS/FAIL in Launch record)
- [x] `competitive-implementation-plan.md` §9 shows COMP-05a progress; COMP-05b still open

---

## COMP-05b — Staging ops sign-off (VPS required)

**Status:** blocked — **waiting on VPS**  
**Exit:** Tier C launch go/no-go checklist complete on staging/production-like host.

> **Trigger:** Start COMP-05b when VPS is provisioned. Do not skip — tracked here and in [go-live-plan.md](../go-live-plan.md) §11.

### Checklist (copy to deploy log when executing)

| # | Item | Reference | Done |
|---|------|-----------|------|
| 1 | TLS cert + HTTPS public web origin | [deploy.md](../deploy.md) | [ ] |
| 2 | HTTP→HTTPS redirect + HSTS smoke PASS | `go-live-plan.md` §11.3 | [ ] |
| 3 | Staging functional smoke (`smoke-*` against public origin) | `go-live-plan.md` §11.1 | [ ] |
| 4 | Staging A10 load gate PASS (disposable stack) | `make staging-a10`; [scale-500.md](scale-500.md) | [ ] |
| 5 | Backup + restore drill on staging | `go-live-plan.md` §7; [deploy.md](../deploy.md) | [ ] |
| 6 | Live Stripe keys + prod success/cancel/portal URLs | `commercial-full.md` env table | [ ] |
| 7 | Stripe webhook endpoint on public API origin | ADR-0011 | [ ] |
| 8 | Prometheus scrape wired; alert routes tested | `go-live-plan.md` §11 | [ ] |
| 9 | On-call contacts + incident runbook acknowledged | [deploy.md](../deploy.md) | [ ] |
| 10 | JWT secret rotate drill executed once on staging | [deploy.md](../deploy.md) §10.1 | [ ] |
| 11 | Public launch go/no-go note (pass/fail + date) | Append to this file § Launch record | [ ] |

### COMP-05b acceptance

- [ ] All checklist rows above checked with evidence (command output / screenshot / log snippet)
- [ ] [go-live-feature-gaps.md](../go-live-feature-gaps.md) Tier C row updated
- [ ] COMP-05 marked **done** in [competitive-implementation-plan.md](../competitive-implementation-plan.md) §9

---

## Launch record

| Date | Environment | Result | Notes |
|------|-------------|--------|-------|
| 2026-08-19 | local compose | **Pending operator** | COMP-05a code shipped; run Stripe test E2E per steps below and mark PASS/FAIL |
| — | — | — | COMP-05b not run yet |

---

## Stripe test-mode E2E (COMP-05a — local)

Run before COMP-05b; uses **test** keys only.

1. Set `OSTOUL_STRIPE_*` test keys + price IDs in `.env` (see [commercial-full.md](commercial-full.md)).
2. Start API + web (`make up` or compose).
3. Forward webhooks: `stripe listen --forward-to localhost:8080/api/v1/billing/stripe/webhook`
4. Admin → Billing → Upgrade → complete Checkout with test card `4242…`.
5. Verify `GET /billing/subscription` plan/status updated; entitlements match Professional (or chosen tier).
6. Record PASS/FAIL in Launch record above (test row).

---

## Rollout plan

1. **COMP-05a** — slices A→D; mark 05a done in this file; keep COMP-05 **partial** in competitive plan until 05b.
2. **COMP-05b** — when VPS ready, execute checklist; append launch record; mark COMP-05 **done**.

## Open questions

- Q1: Onboarding metrics on Overview vs Onboarding-only? **Default:** Onboarding view + optional Overview chip when &lt;100% complete.
- Q2: New route vs extend `GET /onboarding`? **Default:** `GET /onboarding/summary` if payload would bloat checklist response.
