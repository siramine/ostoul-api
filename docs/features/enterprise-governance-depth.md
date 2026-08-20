# Feature: Enterprise governance depth (COMP-12)

| Field | Value |
|-------|-------|
| **Status** | done |
| **Owner** | platform |
| **Created** | 2026-08-20 |
| **Updated** | 2026-08-20 |
| **Wave** | Competitive Wave 2 — COMP-12 (W2-05) |
| **Related** | [identity-ent.md](identity-ent.md) · [custom-roles.md](custom-roles.md) · [remote-immobilization.md](remote-immobilization.md) · [support-tickets.md](support-tickets.md) · [soft-delete-retention.md](soft-delete-retention.md) · [deploy.md](../deploy.md) · [competitive-implementation-plan.md](../competitive-implementation-plan.md) (W2-05) |

## Goal / problem statement

Enterprise buyers (vs Geotab / Samsara) expect **trustable least privilege** and **audited emergency access**, not only Admin / Dispatcher / Viewer:

- Custom roles exist, but **export** and **immobilize** are still coarse (`withWrite` + plan entitlement) — any Dispatcher can export fleet data or approve engine-stop.
- Support tickets exist, but there is **no tenant-scoped break-glass** with a full audit trail (competitive plan: “tickets exist; no impersonation”).
- Deploy confidence is mostly ops (`deploy.md` / COMP-05b); product-facing governance runbook language is thin.
- Full SLO / observability platforms are out of band for a medium build — tenants still need a **lightweight trust surface**.

COMP-12 deepens governance on top of existing RBAC, audit, immobilize, exports, and support — **no cross-tenant Ostoul admin**, no second identity product.

## Locked decisions

| # | Decision |
|---|----------|
| **D1** | Fine-grained keys for **export** and **immobilize** join the existing permission catalog (`GET /permissions`) and are enforced via `requireCapability` (same pattern as vehicles/jobs/WO). |
| **D2** | **Built-in roles** keep today’s coarse behaviour unless noted: Admin = all keys; Dispatcher/Manager = may create exports and immobilize *requests*; **approve / reject / restore / policy** stay Admin-equivalent for built-ins. Custom roles must hold the explicit key. |
| **D3** | New catalog keys (stable): `exports.create`, `exports.download`, `immobilize.request`, `immobilize.approve`, `immobilize.restore`, `immobilize.policy`. No new billing entitlement — still gated by `exports` / `immobilize` / `custom_roles` as today. |
| **D4** | **Support break-glass is tenant-scoped only.** Org Admin grants a time-boxed elevation to an **existing org member** in the same tenant. **No** Ostoul staff cross-tenant impersonation (remains Deferred in [roadmap.md](../roadmap.md) / architecture “future ADR”). |
| **D5** | Break-glass grant = temporary **Admin-equivalent** principal for the target user (JWT role claim unchanged; elevation resolved server-side from active grant). Reason required; TTL default **60m**, max **8h**; single active grant per target; full audit on create / expire / revoke and on mutations while elevated (`breakGlassGrantId` in audit meta or action suffix). |
| **D6** | Entitlement for break-glass CRUD: **`custom_roles` (Enterprise)** — same sellable pack as fine-grained roles. Built-in Admin can always manage grants when entitled. |
| **D7** | **SLO / trust dashboard** = Admin read model over **existing** audit + grants + export/immobilize counts (24h). **Not** Kafka lag, outbox depth, Prometheus, or multi-tenant ops health (those stay ops-only / COMP-05b). |
| **D8** | **deploy.md** gains a short **product-facing governance** subsection (break-glass + permission keys + audit review) — not new compose/VPS busywork. Staging VPS evidence stays COMP-05b. |
| **D9** | Web deepens **Administration** (Roles permission groups + Break-glass + Trust panel). en / fr / ar. No new sidebar product. |
| **D10** | Out of scope for this COMP: COMP-05b, COMP-13/14, Wave 3 (COMP-15+), cross-tenant break-glass, SCIM Groups, per-resource ACLs, JWT permission arrays. |

## Scope

### In scope

1. **Fine-grained export / immobilize permissions** — catalog + `requireCapability` on create/download and immobilize mutate paths; Roles UI shows new groups.
2. **Tenant support break-glass** — create / list / get / revoke elevation grants; enforce elevation in auth expansion; audit trail.
3. **Governance trust summary** — Admin `GET` counts (active grants, 24h exports / immobilize / break-glass actions).
4. **deploy.md** product governance subsection (§ link from feature).
5. **Web** Administration surfaces + i18n; OpenAPI + `api/implemented.md` + entitlement matrix notes + competitive §9 + features README.

### Out of scope

- Cross-tenant / Ostoul-operator break-glass or impersonation (Deferred)
- COMP-05b staging VPS sign-off / live A10 on hostname
- COMP-13 portal polish, COMP-14 hardware lifecycle
- Wave 3: AI video, ELD/HOS, EV (COMP-15+)
- Full observability stack (Grafana dashboards, alertmanager product UI)
- Changing Stripe live billing break-glass (`OSTOUL_ALLOW_BILLING_PLAN_PATCH`) — already audited; document only if needed
- Native mobile UX
- New plan SKU / entitlement flag

## Dependencies

- Domains: `internal/roles`, `internal/auth` (RBAC expand), audit inserter, `internal/exports`, `internal/immobilize`, org users / memberships
- Feature docs: [custom-roles.md](custom-roles.md), [identity-ent.md](identity-ent.md), [remote-immobilization.md](remote-immobilization.md)
- Entitlements: `custom_roles` (grants + catalog), `exports`, `immobilize` (unchanged plan membership)
- Ops: [deploy.md](../deploy.md) (docs-only product subsection)

## API changes

| Method | Path | Purpose | Slice |
|--------|------|---------|-------|
| — | `GET /permissions` | Catalog adds export + immobilize keys | A |
| — | existing `/exports*`, `/immobilize*` | `requireCapability` on writes / downloads | A |
| GET | `/api/v1/governance/break-glass` | List grants (`?status=active\|all`) | B |
| POST | `/api/v1/governance/break-glass` | Create grant `{ targetUserId, reason, ttlMinutes? }` | B |
| GET | `/api/v1/governance/break-glass/{id}` | Grant detail | B |
| POST | `/api/v1/governance/break-glass/{id}/revoke` | End early | B |
| GET | `/api/v1/governance/trust-summary` | 24h trust counts for Admin | C |

**Auth / tenant:** Viewer+ may read immobilize/export status as today. Capability keys gate custom-role writers. Break-glass + trust-summary: **Admin** (or elevated grant) + `custom_roles`. All tenant-scoped via `X-Org-Id`.

### Permission catalog additions

| Key | Group | Label | Built-in who gets it via `requireCapability` |
|-----|-------|-------|-----------------------------------------------|
| `exports.create` | Data | Create data exports | Admin, Dispatcher, Manager |
| `exports.download` | Data | Download export artifacts | Admin, Dispatcher, Manager, Viewer* |
| `immobilize.request` | Safety | Request immobilize / restore path create | Admin, Dispatcher, Manager |
| `immobilize.approve` | Safety | Approve / reject immobilize | Admin only |
| `immobilize.restore` | Safety | Restore mobility | Admin only |
| `immobilize.policy` | Safety | Patch immobilize tenant policy | Admin only |

\*Download: keep `withAuth` for built-in Viewer if they can already GET; custom roles need `exports.download` when using custom-role expansion. Implementation must not widen API-key read beyond today’s behaviour.

### Break-glass grant model

```json
{
  "id": "bg_…",
  "tenantId": "org_…",
  "targetUserId": "usr_…",
  "targetEmail": "…",
  "grantedByUserId": "usr_…",
  "reason": "…",
  "status": "active|revoked|expired",
  "startsAt": "…",
  "expiresAt": "…",
  "revokedAt": null,
  "revokedByUserId": null
}
```

**Elevation:** while `status=active` and `now < expiresAt`, target user’s resolved RBAC expands to Admin-equivalent (same as `expandCustomRoleForRBAC` admin path). Grant does **not** mint a new JWT; next request re-resolves. Worker/cron or lazy expiry on read flips `expired`.

**Audit actions (fixed strings):** `governance.break_glass.create`, `.revoke`, `.expire`; mutations while elevated append meta `breakGlassGrantId` (preferred) or use action prefix `break_glass.` — pick meta in Slice B and stick to it.

### Trust summary model

| Field | Notes |
|-------|-------|
| `asOf` | Server UTC |
| `breakGlass.active` | Count active grants |
| `breakGlass.createdLast24h` | |
| `exports.createdLast24h` | From `export_jobs` or audit |
| `immobilize.requestedLast24h` / `approvedLast24h` | From immobilize requests |
| `audit.mutationsLast24h` | Approximate admin audit volume |
| `honesty` | Static note: not platform SLO / Kafka health |

## Database changes

- `break_glass_grants` — `id`, `tenant_id`, `target_user_id`, `granted_by_user_id`, `reason`, `status`, `starts_at`, `expires_at`, `revoked_at`, `revoked_by_user_id`, timestamps; unique partial index one `active` per `(tenant_id, target_user_id)`
- Migration `0001xx_break_glass_grants.sql` (next free number at implement time)
- No change to `custom_roles.permissions` schema (array of strings already)

## Event changes

None required. Audit rows are the SoT for governance trail (same honesty as billing plan break-glass).

## UI changes (ostoul-web)

| Surface | Change |
|---------|--------|
| Administration → Roles | New permission groups **Data** / **Safety** in catalog picker |
| Administration → Break-glass | List active/recent grants; create (user + reason + TTL); revoke |
| Administration → Trust | Summary cards from `/governance/trust-summary` + deep link to Audit |
| Immobilize / Export affordances | Hide approve/restore/create when role lacks capability (coarse built-ins unchanged) |
| i18n | en / fr / ar |

## Edge cases

- Starter / no `custom_roles` → break-glass + trust-summary **403** `plan_required`; export/immobilize still entitlement-gated as today without fine keys for custom roles (no custom roles on Starter).
- Target user not in tenant / disabled → 404 / validation.
- Self-grant allowed for Admin (audited) — useful for “I need a recorded window”; reason still required.
- Grant expiry mid-request: elevation checked at start of handler; expired → normal role.
- Two-person immobilize policy still applies; break-glass Admin elevation does not bypass speed gate or `capImmobilize`.
- Cross-tenant IDs → 404.
- API keys: no break-glass elevation for `apikey:*` principals.

## Rollout plan

1. **Slice A** — Permission catalog keys + `requireCapability` on export create/download and immobilize request/approve/reject/restore/policy; unit/handler tests; OpenAPI stub. ✅
2. **Slice B** — `break_glass_grants` migration + CRUD/revoke APIs; elevate in custom-role / principal expand path; audit actions. ✅
3. **Slice C** — `GET /governance/trust-summary`; OpenAPI. ✅
4. **Slice D** — ostoul-web Administration (Roles groups, Break-glass, Trust) + i18n en/fr/ar. ✅
5. **Slice E** — `deploy.md` governance subsection; `api/implemented.md`; entitlement matrix note; competitive §9 COMP-12 **done**; features README; this doc → `done`. ✅

- Feature flag: none (entitlement + role gates only)
- Rollback: remove routes; drop unused; keys unused in roles are harmless

## Acceptance (COMP-12 exit)

- [x] Custom role without `exports.create` cannot `POST /exports` (403); with key + `exports` entitlement can
- [x] Custom role with `immobilize.request` but without `immobilize.approve` cannot approve; Admin can
- [x] Built-in Dispatcher can still create export and immobilize request; cannot patch immobilize policy
- [x] Admin creates break-glass grant with reason + TTL; target becomes Admin-equivalent until expiry/revoke; audit shows create + elevated mutations
- [x] Trust summary shows 24h counts without claiming platform SLO/Kafka health
- [x] `deploy.md` documents tenant break-glass + permission review for operators
- [x] en / fr / ar chrome shipped
- [x] No cross-tenant impersonation API exists; competitive COMP-12 marked done; COMP-05b / COMP-13+ untouched

## Open questions

- **Q1:** Allow break-glass to grant a *subset* of permissions instead of full Admin? **Default:** full Admin-equivalent for MVP (medium build); subset = follow-on.
- **Q2:** Should `exports.download` be required for custom roles on GET download, or only create? **Default:** both create and download keys; built-in Viewer keeps read download if already allowed.
- **Q3:** Surface Trust panel under Administration or Reliability? **Default:** Administration (governance), with optional deep link from Audit.
