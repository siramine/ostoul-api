# Feature: Job template editor + multi-stop (COMP-10c)

| Field | Value |
|-------|-------|
| **Status** | done |
| **Owner** | platform |
| **Created** | 2026-08-20 |
| **Updated** | 2026-08-20 |
| **Wave** | Competitive Wave 2 — COMP-10c (follow-on to COMP-10b) |
| **Related** | [job-editor-multistop.md](job-editor-multistop.md) · [dispatch-ops.md](dispatch-ops.md) · [dispatch-jobs.md](dispatch-jobs.md) · [competitive-implementation-plan.md](../competitive-implementation-plan.md) |

## Goal / problem statement

Jobs create/edit is a full-page multi-stop editor, but **Templates** still open a FormModal locked to **pickup + delivery**. Playwright audit (`scripts/dispatch-audit.mjs`) confirmed the modal copies “Reusable pickup/delivery blueprint” and cannot add waypoints — so recurring materialization cannot produce N-stop jobs.

## Locked decisions

| # | Decision |
|---|----------|
| **D1** | Full-page template editor: `/jobTemplates/new`, `/jobTemplates/:id/edit`. No FormModal for primary create/edit. |
| **D2** | Share stop list + map UX with the job editor (N stops: pickup / delivery / waypoint). |
| **D3** | Recurring / failure reasons / CSV import stay modals (no map stop editor). CSV remains P+D until a later item. |
| **D4** | Materialize (row action) stays a small FormModal (reference / vehicle / driver only). |
| **D5** | Entitlement `dispatch_ops`; write roles only. |
| **D6** | API already stores `stops[]` JSON on templates — no backend package change required. |
| **D7** | Job editor form controls use proper `.input` / `.select` field styles (not list search chrome). |

## Scope

### In scope

1. Shared stops editor used by job + template full-page views.
2. Template create/edit routes + App wiring; list primary + row edit navigate to editor.
3. Job editor input/layout polish (field labels, full-width inputs/selects).
4. en/fr/ar; docs + competitive §9 COMP-10c.

### Out of scope

- CSV multi-stop columns
- Template materialize full-page
- ostoul-manager rewrite

## API changes

None required. Consume:

| Method | Path | Use |
|--------|------|-----|
| GET | `/dispatch/templates` | Load template for edit (by id from list) |
| POST | `/dispatch/templates` | Create with `stops[]` |
| PATCH | `/dispatch/templates/{id}` | Replace header + `stops[]` |

## UI changes (ostoul-web)

| Surface | Change |
|---------|--------|
| `/jobTemplates/new` | Full-page create |
| `/jobTemplates/:id/edit` | Full-page edit |
| Templates list | Add / Edit → editor (not FormModal) |
| Job editor | Form field styles aligned with editor chrome |

## Acceptance

- [x] Create/edit template on full-page views with 3+ stops
- [x] Jobs editor inputs no longer use search-bar chrome
- [x] Recurring / import / failure reasons unchanged (modals)
- [x] en/fr/ar
