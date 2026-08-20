# Feature: Compliance workspace lite (COMP-11)

| Field | Value |
|-------|-------|
| **Status** | done |
| **Owner** | platform |
| **Created** | 2026-08-20 |
| **Updated** | 2026-08-20 |
| **Wave** | Competitive Wave 2 — COMP-11 (W2-04) |
| **Related** | [compliance-filing-workflow.md](compliance-filing-workflow.md) · [driver-profile-docs.md](driver-profile-docs.md) · [dvir-checklists.md](dvir-checklists.md) · [scheduled-executive-reports.md](scheduled-executive-reports.md) · [competitive-implementation-plan.md](../competitive-implementation-plan.md) (W2-04) |

## Goal / problem statement

Ostoul already ships jurisdiction filings, compliance documents, driver profile docs/training/incidents, and DVIR — but operators have **no single audit-ready surface**. Competitors sell a compliance workspace without requiring full ELD:

- No **audit dashboard** summarizing what an inspector would ask for first.
- No **driver qualification file (DQF)** assembly — profile pieces live on separate driver screens.
- No **inspection readiness checklist** over required doc types + OOS DVIR + licence validity.
- No **expiring-document rollup by branch** (Overview due-soon is fleet-flat).

COMP-11 packages those four read models on top of existing tables — **no ELD/HOS**, no second compliance SOR, no fake EDI.

## Locked decisions

| # | Decision |
|---|----------|
| **D1** | Workspace = **read models** over `compliance_docs`, `compliance_doc_types`, `driver_documents` / training / incidents, `drivers` (licence), `dvir_submissions`, `compliance_filings`, `branches`. No parallel document store. |
| **D2** | Entitlement stays **`driver_compliance`** (Pro+) for all `/compliance/workspace/*` routes. Filings/docs CRUD remain as already shipped (no new `compliance_workspace` gate — same honesty as [compliance-filing-workflow.md](compliance-filing-workflow.md) D6). |
| **D3** | “Audit dashboard” means **compliance readiness summary**, not enterprise `GET /audit` activity log. Counts + short issue lists only. |
| **D4** | DQF is a **single-driver assembly** endpoint (profile + licence + docs + training + incidents). Download/print = JSON/UI; PDF deferred. |
| **D5** | Inspection readiness is a **deterministic checklist** from required doc types, expiry, verification, open OOS DVIR (24h window aligned with dispatch gates), and assigned-driver licence when present. No free-form checklist editor. |
| **D6** | Expiring rollup groups by **`branchId`** (driver branch for driver-scoped items; vehicle branch for vehicle docs; empty branch = `"unassigned"`). Window default **30 days** (query override 1–365). |
| **D7** | Web deepens **Compliance** view (new workspace tabs) — not a new sidebar product. en / fr / ar. |
| **D8** | Out of scope for this COMP: ELD/HOS/tachograph (COMP-16), enterprise governance (COMP-12), portal polish (COMP-13/14), Wave 3. |

## Scope

### In scope

1. **Audit / workspace dashboard** — tenant summary of expired / expiring / missing quals / OOS DVIR / filing statuses.
2. **Driver qualification file** — assemble one driver’s compliance packet.
3. **Inspection readiness checklist** — fleet (+ optional vehicle filter) pass/fail items.
4. **Expiring-doc rollup by branch** — unified expiry rows with branch buckets + counts.
5. **Web** Compliance workspace tabs + deep links; i18n en/fr/ar.
6. OpenAPI + `api/implemented.md` + competitive §9 + features README.

### Out of scope

- FMCSA ELD, HOS clocks, tachograph (COMP-16)
- New billing entitlement or plan SKU
- PDF/CSV package of DQF (JSON + UI first)
- Auto-remediation / auto-archive of expired docs
- Replacing filings, document upload, or DVIR submit flows
- COMP-05b, COMP-12, COMP-13, COMP-14, Wave 3 (COMP-15+)
- Native mobile UX

## Dependencies

- Domains: `internal/drivercompliance`, `internal/compliancefiling`, `internal/catalog` (drivers/vehicles/docs), dispatch DVIR tables, branches
- Feature docs: [compliance-filing-workflow.md](compliance-filing-workflow.md), [driver-profile-docs.md](driver-profile-docs.md), [dvir-checklists.md](dvir-checklists.md)
- Entitlement: `driver_compliance`
- Reports: Overview due-soon remains; workspace is the branch-aware depth surface

## API changes

| Method | Path | Purpose | Slice |
|--------|------|---------|-------|
| GET | `/api/v1/compliance/workspace/summary` | Audit dashboard counts + top issues | A |
| GET | `/api/v1/compliance/workspace/expiring` | Expiring/expired rollup; `?days=` `&branchId=` | A |
| GET | `/api/v1/compliance/workspace/drivers/{id}/qualification-file` | DQF assembly | B |
| GET | `/api/v1/compliance/workspace/inspection-readiness` | Checklist; optional `?vehicleId=` | B |

**Auth / tenant:** Viewer+ read. Gate: `requireDriverCompliance` / entitlement prefix `/api/v1/compliance/workspace`. Write mutations stay on existing doc/filing/DVIR routes.

### Summary model (`ComplianceWorkspaceSummary`)

| Field | Notes |
|-------|-------|
| `asOf` | Server UTC timestamp |
| `documents.expired` / `expiringSoon` / `unverified` | `compliance_docs` + driver profile docs with expiry |
| `licences.expired` / `expiringSoon` | `drivers.license_expiry` |
| `training.expired` / `expiringSoon` | `driver_training.expires_at` |
| `dvir.openOos` | Submissions with `blocks_dispatch` / OOS in last 24h |
| `filings` | Counts by status (`draft` / `packaged` / `submitted` / `archived`) |
| `drivers.missingQualification` | Active drivers missing licence expiry **or** zero profile docs when tenant has required driver doc types |
| `readiness` | `{ ready, notReady, unknown }` vehicle counts from checklist aggregate |
| `topIssues[]` | Up to 20 `{ kind, severity, entityType, entityId, label, detail }` |

`expiringSoon` uses reminder settings `daysBefore` when present, else **30**.

### Expiring rollup (`ComplianceExpiringRollup`)

```json
{
  "days": 30,
  "asOf": "...",
  "branches": [
    {
      "branchId": "br_…",
      "branchName": "Casa",
      "expired": 2,
      "expiringSoon": 5,
      "items": [
        {
          "source": "compliance_doc|driver_document|licence|training",
          "id": "…",
          "entityType": "vehicle|driver",
          "entityId": "…",
          "entityLabel": "…",
          "label": "Registration",
          "expiry": "2026-09-01",
          "status": "expired|expiring_soon"
        }
      ]
    }
  ]
}
```

### DQF (`DriverQualificationFile`)

Profile fields + `licence` + `documents[]` + `training[]` + `incidents[]` + `completeness` (`{ hasLicenceExpiry, documentCount, openIncidents, score 0–100 }`). Cross-tenant / missing driver → 404.

### Inspection readiness (`InspectionReadinessResult`)

| Field | Notes |
|-------|-------|
| `asOf` | |
| `summary` | `{ ready, notReady, unknown }` |
| `vehicles[]` | Each: `vehicleId`, `plate`, `branchId`, `status` (`ready` \| `not_ready` \| `unknown`), `items[]` |

Checklist item ids (fixed):

| id | Pass when |
|----|-----------|
| `required_docs` | All **required** `compliance_doc_types` for `vehicle` have a non-expired doc on that vehicle |
| `docs_verified` | Those required docs are `verification_status=verified` (skip if no required types) |
| `no_oos_dvir` | No OOS / `blocks_dispatch` DVIR in last 24h |
| `driver_licence` | If vehicle has an assigned active driver: licence expiry present and not expired; else `unknown` / N/A pass |

Honesty: `unknown` when no required doc types configured and no assigned driver (nothing to fail against) — UI must not claim “audit certified”.

## Database changes

None required for MVP — SQL aggregates over existing indexes (`compliance_docs` expiry, `driver_documents_expiry_idx`, DVIR vehicle index, filings tenant).

Optional follow-on: composite indexes if rollup p95 regresses (not in Slice A/B).

## Event changes

None. Audit trail for mutations remains on existing filing/doc/DVIR actions.

## UI changes (ostoul-web)

| Surface | Change |
|---------|--------|
| Compliance | New tabs: **Workspace** (summary), **Expiring**, **Readiness**; keep IFTA / Filings / Docs |
| Drivers | Deep link “Qualification file” when `driver_compliance` |
| Overview due-soon | Optional deep link into Expiring tab |
| i18n | en / fr / ar |

## Edge cases

- Starter / no `driver_compliance` → 403 `plan_required` on workspace routes; existing `/compliance/documents` and filings still work.
- Empty tenant → zero counts, empty branches list (or single `unassigned` with zeros).
- Soft-deleted drivers/vehicles excluded.
- Branch filter on expiring: unknown `branchId` → empty items, not 404.
- DQF for terminated driver still returns (read); completeness may be low.
- Cross-tenant IDs → 404.

## Rollout plan

1. **Slice A** — `summary` + `expiring` APIs; OpenAPI + `api/implemented.md` stubs. ✅
2. **Slice B** — DQF + inspection-readiness APIs; OpenAPI. ✅
3. **Slice C** — ostoul-web Compliance workspace tabs + deep links. ✅
4. **Slice D** — i18n en/fr/ar; competitive §9 COMP-11 **done**; features README; this doc → `done`. ✅

- Feature flag: none (entitlement gate only)
- Rollback: remove routes; tables unchanged

## Acceptance (COMP-11 exit)

- [x] Operator opens Compliance → Workspace and sees audit counts (expired, OOS DVIR, filings, readiness)
- [x] Expiring tab shows docs/licences/training grouped by branch
- [x] Operator opens a driver’s qualification file in one view
- [x] Inspection readiness lists per-vehicle checklist with fixed item ids
- [x] en / fr / ar chrome shipped
- [x] Entitlement `driver_compliance` gates workspace; no EDI / ELD claims in copy

## Open questions

- Q1: PDF DQF export? **Default:** defer — JSON + print-friendly UI.
- Q2: Include cold-chain calibration due in readiness? **Default:** no — stays on cold-chain vertical (avoid coupling).
- Q3: Branch rollup for vehicle docs without `vehicles.branch_id`? **Default:** use vehicle’s branch when set; else `unassigned`.
