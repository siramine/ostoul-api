# Feature: Compliance filing workflow

| Field | Value |
|-------|-------|
| **Status** | implemented |
| **Owner** | platform |
| **Created** | 2026-08-12 |
| **Updated** | 2026-08-12 |
| **Wave** | IPC W5 |
| **Related** | [incomplete-present-closure-plan](../incomplete-present-closure-plan.md) (P5, D6) · [admin-real](admin-real.md) (exports) |

## Goal / problem statement

Jurisdiction mileage **export** exists (`ifta_crossings` + compliance CSV export), but “filing” is not a real process. Operators need a quarter workflow they can prove in audit: draft → package → mark submitted → archive — **without** claiming electronic submission to any authority (no fake EDI / US IFTA e-file).

## Locked decisions (D6)

| # | Decision |
|---|----------|
| **D6** | **Workflow + export**, not US electronic filing. UX copy toward “jurisdiction mileage package”; keep `/compliance/ifta/…` for crossings compat. |
| Package | `POST …/package` creates an `export_jobs` row (resource `ifta`, period filters) and links it as `export_artifact_id`. Prefer sync render when Renderer is available; else leave queued for the existing export worker. |
| Submit | Manual operator confirmation only: status `submitted` + optional `externalRef` / notes. Never call an authority API. |
| Entitlement | Same as current compliance pages (Viewer+ read; Write for mutations). No new `compliance_workspace` gate for this wave. |
| Paths | New `/compliance/filings` API. Do not rename `/compliance/ifta/crossings` in this wave. |
| Copy | CTAs = **Create quarter package** / **Mark submitted**. Never “File with authority” / EDI language. |

## Scope

### In scope

- Feature contract + migration `compliance_filings`
- API: create / list / package / mark submitted / archive / download package
- Reuse `export_jobs` + export Renderer/worker for the package artifact
- Extend export Renderer with resource `ifta` (period-filtered crossings)
- Audit: `compliance.filing.create`, `.package`, `.submit`, `.archive`
- Web: Compliance filings tab + status machine; download package; honest CTAs
- OpenAPI + `docs/api/implemented.md`

### Out of scope

- US IFTA EDI / electronic filing integrations
- Renaming `/compliance/ifta` → `/compliance/jurisdictions`
- Morocco CNDP / Law 09-08 certification claims
- New billing entitlement `compliance_workspace`
- Auto-detecting quarters from GPS (crossings remain catalog/list data)

## Status machine

```text
draft ──package──► packaged ──submit──► submitted ──archive──► archived
                      │                    │
                      └── archive ─────────┘  (optional early archive)
```

- **package** allowed from `draft` (re-package from `packaged` replaces artifact).
- **submit** allowed from `packaged` only.
- **archive** allowed from `packaged` or `submitted`.

## API

| Method | Path | Auth | Behavior |
|--------|------|------|----------|
| GET | `/compliance/filings` | Bearer (Viewer+) | List filings for tenant (newest first) |
| POST | `/compliance/filings` | Write | Body `{ periodStart, periodEnd, notes? }` → `draft` |
| POST | `/compliance/filings/{id}/package` | Write | Queue/render `ifta` export for period; status `packaged` |
| POST | `/compliance/filings/{id}/submit` | Write | Body `{ externalRef?, notes? }` → `submitted` + `submittedAt` |
| POST | `/compliance/filings/{id}/archive` | Write | Status `archived` |
| GET | `/compliance/filings/{id}/download` | Bearer | Stream export artifact when packaged+ |

### Create body

```json
{ "periodStart": "2026-01-01", "periodEnd": "2026-03-31", "notes": "" }
```

Dates are inclusive calendar days (`YYYY-MM-DD`). `periodEnd` must be ≥ `periodStart`.

### Response shape (`ComplianceFiling`)

| Field | Type | Notes |
|-------|------|-------|
| `id` | string | `cfl_…` |
| `tenantId` | string | |
| `periodStart` / `periodEnd` | date | |
| `status` | enum | `draft` \| `packaged` \| `submitted` \| `archived` |
| `exportArtifactId` | string? | `export_jobs.id` |
| `submittedAt` | date-time? | |
| `externalRef` | string | Operator-entered authority reference |
| `notes` | string | |
| `createdAt` / `updatedAt` | date-time | |
| `downloadUrl` | string? | Present when artifact ready |

## Database

```sql
CREATE TABLE compliance_filings (
  id                  TEXT PRIMARY KEY,
  tenant_id           TEXT NOT NULL,
  period_start        DATE NOT NULL,
  period_end          DATE NOT NULL,
  status              TEXT NOT NULL DEFAULT 'draft'
                      CHECK (status IN ('draft','packaged','submitted','archived')),
  export_artifact_id  TEXT,
  submitted_at        TIMESTAMPTZ,
  external_ref        TEXT NOT NULL DEFAULT '',
  notes               TEXT NOT NULL DEFAULT '',
  created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
  CHECK (period_end >= period_start)
);
```

## Audit

| Action | When |
|--------|------|
| `compliance.filing.create` | Filing created |
| `compliance.filing.package` | Package (export linked) |
| `compliance.filing.submit` | Marked submitted |
| `compliance.filing.archive` | Archived |

No Kafka domain events required for this wave (audit trail is the proof surface).

## UI / web

- Compliance view: **Filings** tab listing quarters with status badges
- Primary CTA on IFTA/Filings: **Create quarter package** (year + quarter → period dates → create + package)
- Row actions: **Download package** (when artifact ready), **Mark submitted** (optional external ref), **Archive**
- Subtitle / help: jurisdiction mileage package; filing is operator-confirmed, not electronic

## Tests

- Create → package → submit → archive happy path
- Invalid transitions rejected
- Tenant isolation on list/get/mutate
- Package links `export_jobs` with period filters; download streams bytes when ready

## Exit criteria

- [x] Operator can prove a quarter package was generated and marked submitted with audit trail
- [x] No EDI / “file with authority” claim in API or UI copy
- [x] OpenAPI + `implemented.md` updated
