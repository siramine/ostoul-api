# Feature: Soft Delete / Restore + Retention Policy UI

| Field | Value |
|-------|-------|
| **Status** | implemented |
| **Owner** | platform |
| **Created** | 2026-08-10 |
| **Updated** | 2026-08-25 |
| **Related ADRs** | ADR-0003, ADR-0004, ADR-0011 |

## Goal / problem statement

Enterprise admins need recoverable deletes for operational master data and a per-tenant telemetry retention / legal-hold policy — without changing position ingest or the event bus.

## Scope

### In scope

- Soft-delete (`deleted_at`) on catalog entities: vehicles, drivers, fleets, sites, assets, devices, geofences, work orders
- Convert existing hard DELETEs (assets, sites, geofences) to soft-delete; add DELETE where missing (vehicles, drivers, fleets, devices, work orders)
- Admin restore: `POST /{entity}/{id}/restore`
- List/Get exclude soft-deleted by default; Admin + entitlement may pass `?includeDeleted=true`
- `tenant_retention_settings`: `retention_days` + `legal_hold`
- `cmd/prune-telemetry` honors per-tenant retention for **positions** + **`positions_1min`** and skips legal-hold tenants (global env remains fallback/ceiling for ops tables)
- Seed Atlas retention settings + one soft-deleted demo vehicle for restore demos
- Audit on soft-delete, restore, retention updates

### Out of scope

- Kafka / outbox / worker / Traccar / position ingest changes
- Soft-delete for config rows (webhooks, flags, SSO, device_models, branches, roles)
- Merging with GDPR erase/export semantics (keep separate)

## Entitlement choice

**`data_governance` (Enterprise only)** — same packaging tier as `branches` / `custom_roles`.

| Option | Why not / why |
|--------|----------------|
| Reuse `gdpr` | GDPR is subject-rights export/erase/offboard; restore + retention policy are admin recovery / hold — different sales motion and audit story |
| Professional+ | Soft recovery + legal hold are enterprise admin compliance surfaces (assessment §9.12 / §8.8) |
| **`data_governance`** | Clear sellable pack; gates restore, `includeDeleted`, and retention settings UI/API |

Soft-delete on DELETE remains available to Admin/Dispatcher write roles on all plans (safer than hard delete). **Restore**, **includeDeleted**, and **retention settings** require `data_governance`.

## Dependencies

- Domains: vehicles, fleets, devices, catalog (drivers/sites/assets/work_orders), geofences, billing, prune-telemetry CLI
- Feature docs: [admin-real](admin-real.md), GDPR surfaces in commercial/go-live docs

## API changes

### Soft delete / restore

| Method | Path | Notes |
|--------|------|-------|
| DELETE | `/vehicles/{id}`, `/drivers/{id}`, `/fleets/{id}`, `/devices/{id}`, `/work-orders/{id}` | Soft-delete (new) |
| DELETE | `/assets/{id}`, `/sites/{id}`, `/geofences/{id}` | Soft-delete (was hard) |
| POST | `…/{id}/restore` for each above | Admin + `data_governance` |
| GET lists | `?includeDeleted=true` | Admin + `data_governance`; response may include `deletedAt` |

### Retention

- `GET /retention-settings` — Admin + `data_governance`
- `PATCH /retention-settings` `{ retentionDays, legalHold }` — Admin + `data_governance`

## Database changes

- `deleted_at TIMESTAMPTZ` on: vehicles, drivers, fleets, sites, assets, devices, geofences, work_orders
- Partial unique indexes for live plate/IMEI (`WHERE deleted_at IS NULL`)
- `tenant_retention_settings (tenant_id PK, retention_days, legal_hold, updated_at)`
- Migration `000057_soft_delete_retention.sql`

## Event changes

- None. Prune remains an offline CLI job.

## UI changes

- Administration → Data retention (FormSpec: days + legal hold), gated by `data_governance`
- List screens: Admin “Show deleted” toggle when entitled; Restore row action
- Billing label en/fr/ar for `data_governance`

## Edge cases

- Soft-deleted Get → 404 (unless includeDeleted / restore path)
- Restore without entitlement → 403
- Legal hold → prune skips that tenant’s raw positions **and** `positions_1min` CAGG
- Retention days clamped 7–365; default 90
- Timescale global 90d drop **removed** in `000111` — prune + legal hold are authoritative (see [telemetry-storage-optimization.md](telemetry-storage-optimization.md))
- Plate/IMEI reuse after soft-delete allowed (partial unique)

## Rollout plan

- Entitlement `data_governance`; goose migration; update prune-telemetry; no worker/ingest changes

## Open questions

- None for MVP
