# Feature: Fuel-card CSV import + supplier mappings

| Field | Value |
|-------|-------|
| **Status** | implemented |
| **Owner** | engineering |
| **Created** | 2026-08-04 |
| **Updated** | 2026-08-04 |
| **Ticket** | F3 |

## Goal / problem statement

Import fuel-card CSV exports from Morocco suppliers into `fuel_logs`, with per-tenant column mappings and a dry-run validation step before creating logs.

## Scope

### In scope

- Tables `fuel_supplier_mappings` and `fuel_imports`
- Canonical Morocco CSV template (documented below)
- Supplier mapping CRUD (header → canonical field)
- `POST /fuel/imports` with `dryRun` (default true) and optional `mappingId`
- Create `fuel_logs` via existing dispatch path on apply
- Entitlement `fuel_analytics` (Professional / Enterprise)
- Web UI on Fuel logs / analytics: template download, mapping select, dry-run preview, confirm apply

### Out of scope

- `fuel_efficiency_day` rollup worker
- Idle fuel / theft detection
- Automatic supplier detection from file fingerprints

## Dependencies

- Domains: `fuel_logs` / dispatch, vehicles (plate unique per tenant), billing entitlements, storage (optional CSV archive)
- External systems: none

## Morocco CSV template

Download: `GET /api/v1/fuel/imports/template`

```
date,plate,liters,costMad,odometer,station,cardNumber
2026-08-01,12345-A-6,45.5,520.00,125430,Afriquia Casa,CARD-001
```

| Column | Required | Notes |
|--------|----------|-------|
| `date` | no | `YYYY-MM-DD` or `DD/MM/YYYY` (UTC) |
| `plate` | yes | Matched to `vehicles.plate` (case/space insensitive) |
| `liters` | yes | Positive; `,` or `.` decimal |
| `costMad` | yes | MAD cost; non-negative |
| `odometer` | no | |
| `station` | no | Folded into fuel log notes |
| `cardNumber` | no | Folded into fuel log notes |

Canonical fields for `columnMap` values: `date`, `plate`, `liters`, `costMad`, `odometer`, `station`, `cardNumber`, `notes`.

Default mapping name when creating without a custom map: identity map matching the template headers (Ostoul Morocco shape).

## API changes

- Auth: JWT Viewer+ for reads; Write for mutations; entitlement `fuel_analytics`
- Tenant: `X-Org-Id` / membership

## Database changes

- Migration `000038_fuel_imports.sql`

## Event changes

- Apply path publishes existing `fuel.logged` per created log

## UI changes

- Fuel logs view: import controls when entitlement present
- Dry-run preview then confirm apply
- Plan-required state unchanged for analytics when starter

## Edge cases

- Unknown plate → row skipped with warning (never 500)
- Partial apply success (created + skipped + errors)
- Storage unavailable → import still succeeds with empty `file_key`
- Other tenant mappings/imports never appear

## Acceptance criteria

1. Professional can dry-run then apply a valid Morocco CSV and see new fuel logs
2. Starter plan → 403 `plan_required` on import/mapping routes
3. French-style headers work via custom `columnMap`
4. Cross-tenant mapping/import IDs return 404
