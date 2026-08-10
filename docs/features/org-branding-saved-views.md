# Feature: Org Branding + Saved Views

| Field | Value |
|-------|-------|
| **Status** | implemented |
| **Owner** | platform |
| **Created** | 2026-08-10 |
| **Updated** | 2026-08-10 |
| **Related ADRs** | ADR-0003, ADR-0004, ADR-0011 |

## Goal / problem statement

Enterprise tenants need white-label polish on exported/scheduled reports (logo, header, footer) and durable, per-user filter presets for list screens — without touching the telemetry event path.

## Scope

### In scope

- Org logo (image upload) + report header/footer text on the tenant
- Apply branding into executive report HTML (scheduled + preview)
- User-saved list filter presets (query, filters, hidden columns) scoped by tenant + user + view key
- Promote the existing ostoul-web localStorage saved-views UX to server sync when entitled
- Audit on branding / logo / saved-view mutations
- Seed Atlas / Morocco demo branding + example presets

### Out of scope

- Soft delete / retention (O11)
- Kafka / outbox / worker / Traccar protocol changes
- Shared/org-wide saved views or role-shared presets
- PDF generation beyond existing report HTML
- Tracking-portal public branding (separate surface)

## Entitlement choice

Two **Professional+** flags (not Enterprise-only):

| Flag | Why |
|------|-----|
| **`org_branding`** | Logo + report header/footer writes and logo upload. Name-only `PATCH /orgs` stays ungated (existing). Report HTML reads branding for any plan when fields are set. |
| **`saved_views`** | Cloud CRUD for list presets. Without the flag, web keeps localStorage-only behaviour (Starter-safe). |

| Option | Why not |
|--------|---------|
| Reuse `scheduled_reports` for branding | Branding also matters for future exports/UI; schedules already have their own pack |
| Single combined `enterprise_polish` | Sales may sell branding without cloud sync (or vice versa); matches O6–O9 depth-style splits |
| Enterprise-only | Competitive assessment treats branding/saved configs as Pro+ polish, not SSO/branch tier |

## Dependencies

- Domains: auth org profile, `platform/storage`, reports render, billing entitlements
- Feature docs: [scheduled-executive-reports](scheduled-executive-reports.md), [admin-real](admin-real.md)

## API changes

### Org branding

- Extend `GET /orgs` / `PATCH /orgs` DTOs with `reportHeader`, `reportFooter`, `hasLogo`
- `PATCH /orgs` body: `name` (always); `updateBranding: true` + header/footer requires `org_branding`
- `PUT /orgs/logo` multipart `file` (jpeg/png/webp) — Admin + `org_branding`
- `DELETE /orgs/logo` — Admin + `org_branding`
- `GET /orgs/logo` — any authenticated tenant member (inline image)

### Saved views

- `GET /saved-views?view={viewKey}` — current user’s presets for a list screen
- `POST /saved-views` — create (`view`, `name`, `query`, `filters`, `hiddenColumns`)
- `PATCH /saved-views/{id}` — update own preset
- `DELETE /saved-views/{id}` — delete own preset
- All saved-view routes require entitlement `saved_views`; cross-user IDs → 404

## Database changes

- `tenants`: `logo_storage_key`, `report_header`, `report_footer`
- `saved_list_views` (`id`, `tenant_id`, `user_id`, `view_key`, `name`, `query`, `filters` JSONB, `hidden_columns` JSONB, timestamps)
- Migration `000056_org_branding_saved_views.sql`

## Event changes

- None

## UI changes

- ostoul-web Organization profile form: header/footer + logo when `org_branding`
- List screens: save/apply/delete sync to API when `saved_views`; otherwise localStorage (existing)
- Billing labels en/fr/ar for both entitlements

## Edge cases

- Branding write without entitlement → 403 plan / entitlement
- Logo without storage configured → 503
- Saved view for another user / other tenant → 404
- Empty `view` query on list → 400
- Report render: empty header/footer omit blocks; missing logo skips `<img>`

## Rollout plan

- Entitlements `org_branding` + `saved_views`; goose migration; no worker changes

## Open questions

- None for MVP
