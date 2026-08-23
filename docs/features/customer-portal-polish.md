# Feature: Customer-facing portal polish (COMP-13)

| Field | Value |
|-------|-------|
| **Status** | done |
| **Owner** | platform |
| **Created** | 2026-08-20 |
| **Updated** | 2026-08-20 |
| **Wave** | Competitive Wave 2 — COMP-13 (W2-06) |
| **Related** | [field-service.md](field-service.md) · [org-branding-saved-views.md](org-branding-saved-views.md) · [proof-of-delivery.md](proof-of-delivery.md) · [osrm-routing.md](osrm-routing.md) · [competitive-implementation-plan.md](../competitive-implementation-plan.md) (W2-06) |

## Goal / problem statement

Public tracking, org branding, and field-service proof packs already ship — but operators still cannot **configure the customer portal**, **template proof packs**, or **see share engagement**. GPS-only vendors cannot easily copy a branded, measurable customer surface; Ostoul’s bones are partial:

- Per-link flags (`showPod`, `showVehicleApprox`, precision) exist; **no tenant portal defaults** for fields / visibility / locale.
- `tenants.default_locale` exists (migration `000034`) but is **unused** in API/UI; public `/t/:token` always starts from browser/localStorage language.
- Org logo/header/footer apply on public track (FS2); no dedicated **portal config** surface tying fields + locale + branding defaults.
- Proof packs are a **hardcoded** EN summary PDF/ZIP (`fieldservice.BuildProofPackPDF`) — no named templates or include toggles.
- `tracking_link_views` is written on every public open; **no analytics read API or dispatcher UI**.

COMP-13 polishes the customer-facing portal on top of tracking links, branding, and field-service proof — **no second customer app**, no school-share fork, no Wave 3.

## Locked decisions

| # | Decision |
|---|----------|
| **D1** | Customer surface stays **`/public/track/{token}`** (+ web `/t/:token`). No native customer app; school `share_links` out of scope. |
| **D2** | **Portal config** = tenant defaults for new tracking links + public page locale: visibility hours, precision, `showPod`, `showVehicleApprox`, `showCustomerName`, `showEtaWindow`, `defaultLocale` (`en`\|`fr`\|`ar`). Wire existing `tenants.default_locale`; store other defaults in `tenant_portal_settings` (1:1 tenant). Per-create body still overrides. |
| **D3** | Branding (logo / report header / footer) stays on **`org_branding`** paths already shipped. Portal config UI deep-links branding; does **not** duplicate logo upload. PublicView continues to embed branding when set. |
| **D4** | Entitlements: portal config + share analytics → **`tracking_links`** (Pro+). Proof pack templates → **`field_service`**. No new billing SKU. Starter → 403 `plan_required` on new routes. |
| **D5** | **Proof pack templates** = named rows (`id`, name, locale, include flags). Download uses `?templateId=` or tenant **default** template; omit → today’s hardcoded layout (compat). Not a free-form HTML/PDF designer. |
| **D6** | Template include flags (fixed): `includeBranding`, `includeCustomer`, `includeReference`, `includePriority`, `includePodNotes`, `includePodGeo`, `includeSummaryPdf`. ZIP always includes `summary.json` + POD blobs when present. |
| **D7** | **Share analytics** = aggregates over `tracking_link_views` only. Expose per-job link stats + tenant rollup (7d / 30d). No raw IP/UA productization (columns may stay empty); no PII in responses. Honesty caption: opens ≠ unique humans. |
| **D8** | `PublicView` gains `localeDefault` (from tenant). Optional field omission when tenant defaults hide customer name / ETA window (stops list always present when link active; vehicle/POD still gated by link flags). Free-flow ETA honesty unchanged. |
| **D9** | Web: Organization **Portal** settings; Field service **Proof templates**; Jobs / Field service **Share analytics** panels. en / fr / ar. No new sidebar product. |
| **D10** | Out of scope: COMP-05b, COMP-14, Wave 3 (COMP-15+), school share analytics, SMS/WhatsApp delivery metrics, click-through from email, real-time websocket dashboards, native apps. |

## Scope

### In scope

1. **Portal config** — GET/PATCH tenant portal settings; apply defaults on `POST …/tracking-links` and FS customer tracking-link; expose `localeDefault` (+ field visibility) on `PublicView`.
2. **Proof pack templates** — CRUD templates; BuildProofPack honors template locale + include flags; web template picker on download.
3. **Share analytics** — per-job and tenant rollup read APIs; recordView remains best-effort; web panels.
4. **Wire `tenants.default_locale`** into org/portal DTOs (read/write with portal PATCH; Admin).
5. OpenAPI + `api/implemented.md` + entitlement matrix notes + competitive §9 + features README.

### Out of scope

- COMP-05b staging VPS sign-off
- COMP-14 hardware lifecycle
- Wave 3: AI video, ELD/HOS, EV (COMP-15+)
- School parent share-link analytics / portal
- Marketing attribution, UTM, geo-IP city maps
- Replacing org branding upload/API
- New entitlement flag / plan SKU
- Native Manager/Driver/Guardian UX
- Changing public rate limits or token entropy (already go-live)

## Dependencies

- Domains: `internal/trackinglinks`, `internal/fieldservice`, `internal/auth` (org/tenant), billing entitlements
- Feature docs: [field-service.md](field-service.md) (FS2 proof pack), [org-branding-saved-views.md](org-branding-saved-views.md), public track in [api/implemented.md](../api/implemented.md)
- Entitlements: `tracking_links`, `field_service`, optional deep-link to `org_branding`
- DB: existing `tracking_link_views`, `tenants.default_locale`

## API changes

| Method | Path | Purpose | Slice |
|--------|------|---------|-------|
| GET | `/api/v1/portal/settings` | Tenant portal defaults | A |
| PATCH | `/api/v1/portal/settings` | Update defaults (Admin) | A |
| — | `GET /public/track/{token}` | Add `localeDefault`; honor field visibility | A |
| — | `POST /jobs/{id}/tracking-links`, FS tracking-link | Merge tenant defaults when body omits fields | A |
| GET | `/api/v1/tracking-links/analytics` | Tenant rollup `?days=7\|30` | B |
| GET | `/api/v1/tracking-links/by-job/{id}/analytics` | Per-job / per-link open stats | B |
| GET | `/api/v1/field-service/proof-pack-templates` | List templates | C |
| POST | `/api/v1/field-service/proof-pack-templates` | Create | C |
| PATCH | `/api/v1/field-service/proof-pack-templates/{id}` | Update | C |
| DELETE | `/api/v1/field-service/proof-pack-templates/{id}` | Delete | C |
| — | `GET /field-service/jobs/{id}/proof-pack` | `?templateId=` applies template | C |

**Auth / tenant:** Portal settings GET: Viewer+ with `tracking_links`. PATCH: Admin + `tracking_links`. Analytics: Viewer+ + `tracking_links`. Proof templates: same role pattern as FS presets (Dispatcher+ write, Viewer read) + `field_service`. Public track unchanged (unauthenticated + rate limit).

### Portal settings model

```json
{
  "defaultLocale": "fr",
  "visibilityHours": 72,
  "locationPrecisionM": 200,
  "showPod": true,
  "showVehicleApprox": true,
  "showCustomerName": true,
  "showEtaWindow": true,
  "updatedAt": "…"
}
```

Clamps match existing tracking-link limits (`DefaultVisibilityHours` / precision min–max). Locale must be `en`\|`fr`\|`ar`.

### Share analytics models

**Tenant rollup**

| Field | Notes |
|-------|-------|
| `days` | 7 or 30 (default 7) |
| `asOf` | Server UTC |
| `opens` | Count of `tracking_link_views` in window |
| `linksOpened` | Distinct `link_id` with ≥1 view |
| `linksActive` | Non-revoked, non-expired links |
| `topJobs[]` | Up to 10 `{ jobId, reference, opens }` |
| `honesty` | Static: opens are page loads, not unique customers |

**Per-job**

| Field | Notes |
|-------|-------|
| `jobId` | |
| `links[]` | Each: `linkId`, `label`, `createdAt`, `expiresAt`, `revokedAt?`, `opens`, `lastViewedAt?` |

### Proof pack template model

```json
{
  "id": "ppt_…",
  "name": "Customer delivery pack",
  "locale": "fr",
  "isDefault": true,
  "includeBranding": true,
  "includeCustomer": true,
  "includeReference": true,
  "includePriority": false,
  "includePodNotes": true,
  "includePodGeo": false,
  "includeSummaryPdf": true,
  "createdAt": "…",
  "updatedAt": "…"
}
```

At most **one** `isDefault=true` per tenant (partial unique index). Max **20** templates per tenant.

## Database changes

- `tenant_portal_settings` — `tenant_id` PK FK tenants, visibility/precision/show_* booleans, timestamps; sync `tenants.default_locale` on PATCH (single write path)
- `field_service_proof_pack_templates` — template columns above; `tenant_id`, indexes; partial unique default
- Migration `000104_customer_portal_polish.sql` (next free at implement time — confirm against repo)
- `tracking_link_views` — **no schema change**; optional later index `(tenant_id, viewed_at DESC)` if rollup p95 needs it (Slice B if measured)

## Event changes

None required. Audit on portal settings PATCH and proof-template CRUD (`portal.settings.update`, `fieldservice.proof_pack_template.*`).

## UI changes (ostoul-web)

| Surface | Change |
|---------|--------|
| Organization | **Portal** section: locale + field defaults; link to branding when `org_branding` |
| Public `/t/:token` | Prefer `localeDefault` when visitor has no stored locale; hide customer/ETA when flags false |
| Field service → Proof packs | Template picker on download; manage templates sub-view |
| Jobs detail / FS Proof packs | Share analytics: opens + last viewed per link; optional tenant rollup card |
| i18n | en / fr / ar |

## Edge cases

- Starter / no `tracking_links` → portal settings + analytics **403** `plan_required`; existing public tokens still work until expiry.
- No `field_service` → proof template routes 403; legacy proof-pack download unchanged for entitled tenants without templates.
- Unknown `templateId` → 404; deleted default → fall back to hardcoded layout.
- Cross-tenant job/link/template IDs → 404.
- Analytics on job with zero links → empty `links[]`, zeros.
- `recordView` failure must not fail `PublicView` (keep best-effort).
- Locale `defaultLocale` invalid on PATCH → 400.
- Hiding `showCustomerName` clears public `customerName`; reference may remain (ops identity).

## Rollout plan (proposed slices — confirm before coding)

1. **Slice A — Portal config** — migration `tenant_portal_settings` + wire `default_locale`; GET/PATCH `/portal/settings`; merge defaults on create; `PublicView.localeDefault` + field visibility; tests; OpenAPI stub.
2. **Slice B — Share analytics** — GET tenant + per-job analytics; indexes if needed; tests; OpenAPI.
3. **Slice C — Proof pack templates** — migration + CRUD; BuildProofPack/PDF locale + includes; `?templateId=`; tests; OpenAPI.
4. **Slice D — ostoul-web** — Portal settings, public locale default, proof templates UI, share analytics panels; i18n en/fr/ar.
5. **Slice E — Docs closure** — `api/implemented.md`, entitlement matrix note, competitive §9 COMP-13 **done**, W2-06 timing, features README, this doc → `done`.

- Feature flag: none (entitlement gates only)
- Rollback: remove routes; unused settings/templates harmless; public track remains FS2-compatible

## Acceptance (COMP-13 exit)

- [x] Admin patches portal defaults; new tracking link inherits visibility/precision/show flags when body omits them
- [x] Public track returns `localeDefault`; web applies it when no stored locale; customer name / ETA hidden when configured
- [x] Org branding still appears when `org_branding` logo/header/footer set (no regression)
- [x] Tenant + per-job share analytics reflect `tracking_link_views` opens; honesty note present
- [x] Proof pack template create/default; download with `templateId` changes PDF locale/includes; omit templateId keeps legacy layout
- [x] Starter 403 on portal/analytics/templates; entitled Pro+ succeeds
- [x] en / fr / ar chrome shipped
- [x] Competitive COMP-13 / W2-06 marked done; COMP-05b / COMP-14 / Wave 3 untouched

## Open questions

- **Q1:** Should portal PATCH also live under `PATCH /orgs` with `updatePortal: true` instead of `/portal/settings`? **Resolved:** dedicated `/portal/settings`.
- **Q2:** Cap analytics retention (e.g. purge views older than 90d)? **Default:** no purge in COMP-13; document follow-on if table growth bites.
- **Q3:** Extend analytics to school share links? **Default:** no (D10); separate if Guardian GTM asks.

## Status notes

- Slices A–E shipped (api + web + docs). Job analytics path is `/tracking-links/by-job/{id}/analytics` (avoids ServeMux conflict with `/jobs/pods/...`).
- Web settings UX: dedicated pages for **Profile & settings**, **Organization** (portal defaults), and **Proof templates** (list/manage) — not modals.
