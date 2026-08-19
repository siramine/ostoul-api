# Feature: Reporting hub polish (COMP-04)

| Field | Value |
|-------|-------|
| **Status** | done |
| **Owner** | platform |
| **Created** | 2026-08-19 |
| **Updated** | 2026-08-19 |
| **Wave** | Competitive Wave 1 — COMP-04 (W1-04) |
| **Related** | [scheduled-executive-reports.md](scheduled-executive-reports.md) · [maintenance-ops-v2.md](maintenance-ops-v2.md) · [fuel-reconciliation-v2.md](fuel-reconciliation-v2.md) · [competitive-implementation-plan.md](../competitive-implementation-plan.md) |

## Goal / problem statement

Ostoul already ships overview KPIs, fuel analytics, maintenance cost rollups, vertical reports (school, waste, rental, …), and scheduled executive emails — but they live in **separate screens** with no shared catalog or cross-domain rollup.

Buyers comparing demos to Samsara/Motive/Geotab expect a **coherent analytics hub**: one place to discover reports, see fuel + maintenance spend together, and trust that dashboard numbers match scheduled exports.

COMP-04 turns fragmented reporting into an **executive-ready hub** without a new BI engine — reuse scheduled-report snapshot logic and existing aggregates.

## Scope

### In scope

1. **Report catalog API** — discover scheduled templates, on-demand analytics exports, and vertical reports with entitlement flags.
2. **Cross-domain hub summary** — period rollup (distance, jobs, alerts, fuel, idle, maintenance cost, reliability counts) aligned with executive report snapshot math.
3. **Web reporting hub** — single Administration → Reports landing with catalog cards, summary KPI strip, and deep links to existing report screens.
4. **Dashboard vs export honesty** — hub summary documents `source: executive_snapshot` so UI can label “matches scheduled executive report”.
5. **i18n** — en / fr / ar keys for hub labels (web slices).

### Out of scope

- PDF artifact generation for scheduled reports (existing gap)
- New charting library or embedded BI
- Cross-tenant benchmarks (COMP-18)
- Mobile native reporting UX
- Replacing individual vertical report endpoints

## Dependencies

- Domains: `internal/reports`, `internal/analytics`, `internal/fuelanalytics`, `internal/maintenance`, `internal/reliability`
- Feature docs: [scheduled-executive-reports.md](scheduled-executive-reports.md), [fuel-reconciliation-v2.md](fuel-reconciliation-v2.md), [maintenance-ops-v2.md](maintenance-ops-v2.md)
- Entitlements: `analytics` (hub base), plus per-template flags (`scheduled_reports`, `fuel_analytics`, vertical add-ons)

## API changes

| Method | Path | Purpose |
|--------|------|---------|
| GET | `/api/v1/analytics/hub/catalog` | Report template library with `entitled` flags per tenant plan |
| GET | `/api/v1/analytics/hub/summary` | Cross-domain period rollup; optional `from`/`to` RFC3339 (default current calendar month UTC) |

**Auth / tenant:** Viewer+; base entitlement `analytics`. Optional sections omitted (not 403 for whole payload) when add-on missing — same pattern as COMP-03 ops-context:

| Section | Entitlement |
|---------|-------------|
| `operations`, base fuel from `fuel_logs` | `analytics` |
| `fuel.anomalies` (reconciliation queue) | `fuel_analytics` |
| `maintenance` | `analytics` or `maintenance_depth` |
| `reliability` | `reliability` (`openSupportTickets` when `support`) |

## Database changes

None — compute from existing tables (`analytics_distance_day`, `fuel_logs`, `fuel_card_transactions`, `work_orders`, `vehicle_current_state`, …) via the same queries as scheduled executive snapshots.

## Event changes

None.

## UI changes (ostoul-web)

| Surface | Change |
|---------|--------|
| Administration → Reports | Hub landing: catalog grid + summary KPI strip (Slice B) |
| Overview | Optional “View in reporting hub” deep link when analytics entitled (Slice C) ✅ |
| Fuel logs | Hub deep link + fuel spend vs executive snapshot reconciliation label (Slice C) ✅ |
| Maintenance | Hub deep link + completed WO cost vs export reconciliation label (Slice C) ✅ |
| Existing ReportsView | Becomes schedules/history sub-panel of hub (Slice B) |
| i18n | en / fr / ar keys for catalog titles and summary labels |

## Hub summary model

Uses the **same assembly path** as scheduled executive reports (`buildSnapshot`) so dashboard and email stay aligned.

### Cross-domain total

`totalCostMad = fuel.costMad + maintenance.totalMad` when both sections present (idle cost included in fuel section, not double-counted).

### Source honesty

Response includes `source: "executive_snapshot"` — UI copy must not imply live traffic or meter-accurate idle burn when `idleDataQuality` is `duration_estimate`.

## Edge cases

- Starter plan without `analytics` → 403 `plan_required` on hub routes.
- Empty period → zero counts, not an error.
- Tenant with no fuel logs → fuel liters/cost zero; idle may still estimate from alerts.
- Vertical templates appear in catalog with `entitled: false` when add-on missing — still listed for packaging clarity.
- Cross-tenant access N/A (tenant scoped).

## Rollout plan

1. **Slice A** — `GET /analytics/hub/catalog` + `GET /analytics/hub/summary`; update OpenAPI + `api/implemented.md`. ✅
2. **Slice B** — ostoul-web hub landing (catalog + summary + schedule/history tabs). ✅
3. **Slice C** — deep links from Overview / Fuel / Maintenance into hub; export path reconciliation labels. ✅
4. **Slice D** — scheduled report preview from hub catalog card (reuse `POST /report-schedules/preview`). ✅ (wired in Slice B `openHubTemplate`)
5. **Polish** — preview uses hub date range; export preview on overview tab; idle estimate honesty; source label. ✅

## Polish (post-exit)

- `POST /report-schedules/preview` accepts optional `from`/`to` so export HTML matches hub summary period.
- Hub overview tab: **Preview executive export** / **Preview maintenance export** buttons (requires `scheduled_reports`).
- Catalog scheduled cards preview inline on overview tab (same period as date picker).
- Idle cost shows duration-estimate disclaimer when `idleDataQuality=duration_estimate`.

## Acceptance (COMP-04 exit)

- [x] Operator opens one Reports hub and sees all entitled report types (Slice B web)
- [x] Hub summary fuel + maintenance totals match executive report preview for same period (Slice C — fuel dashboard compares hub snapshot; maintenance shows hub + calendar month)
- [x] Dashboard overview cards link to hub with matching numbers (Slice C — overview hub spend strip)
- [x] en / fr / ar hub chrome shipped

## Open questions

- Q1: Should hub summary default 30d or calendar month? **Resolved:** calendar month UTC; custom `from`/`to` on reporting hub web.
- Q2: List unavailable vertical reports or hide them? **Default:** list with `entitled: false` for packaging upsell honesty.
- Q3: Include `GET /report-runs` recent list in summary? **Default:** Slice B web only; summary stays KPI-focused.
