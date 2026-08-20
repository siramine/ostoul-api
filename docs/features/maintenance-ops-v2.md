# Feature: Maintenance operations v2 (COMP-01)

| Field | Value |
|-------|-------|
| **Status** | **done** |
| **Owner** | platform |
| **Created** | 2026-08-19 |
| **Updated** | 2026-08-19 |
| **Wave** | Competitive Wave 1 — COMP-01 |
| **Related** | [maintenance-depth.md](maintenance-depth.md) · [dispatch-gates.md](dispatch-gates.md) · [scheduled-executive-reports.md](scheduled-executive-reports.md) · [competitive-implementation-plan.md](../competitive-implementation-plan.md) (W1-01) |

## Goal / problem statement

[Maintenance depth](maintenance-depth.md) shipped templates, vendors, lines, approvals, and reminders — but operators still cannot run maintenance as an **uptime product**:

- Vehicle drawer shows a flat WO list; no completed-service timeline, downtime, or cost/km.
- Overview “due soon” counts client-filtered WOs only; no PM dashboard for template/hour-schedule materialization gaps.
- Line-item costs exist but do not roll into scheduled monthly reports.
- Dispatch assign blockers (`blocking_work_order`, `dvir_oos`) return 409 from the API; UI surfaces a toast only — not on vehicle or job surfaces before assign.

Competitors sell **uptime + service history** as table stakes. COMP-01 closes the honesty/UX gap without rebuilding the maintenance engine.

## Scope

### In scope

1. **Vehicle service history** — completed WOs + downtime intervals + cost/km on vehicle detail.
2. **PM due dashboard** — overdue / due-soon work orders **and** unm materialized template/hour-schedule PM in one Fleet → Maintenance view.
3. **Cost rollups** — aggregate WO line costs (+ header `cost` fallback) into report schedule template `maintenance_monthly` and overview fuel+maintenance cost card when analytics entitled.
4. **Assign blocker surfacing** — show dispatch gate blockers on vehicle detail and job assign flow (reuse `POST /dispatch/assign/preview` or existing preview payload); link to blocking WO.
5. **Entitlement** — reuse `maintenance_depth` (Professional+); read paths for service history available to all plans that can list WOs today.

### Out of scope

- DTC / fault-code → WO ([COMP-08](diagnostic-wo-intelligence.md))
- Parts inventory warehouse
- Auto-odometer from live GPS
- Kafka workers
- Mobile apps (Manager may consume new read APIs later)

## Dependencies

- Domains: `internal/maintenance`, `internal/catalog`, `internal/dispatch`, report schedules
- Feature docs: [maintenance-depth.md](maintenance-depth.md), [dispatch-gates.md](dispatch-gates.md)
- Existing: `work_orders`, `work_order_lines`, `maintenance_templates`, `maintenance_hour_schedules`, `blocks_dispatch` column

## API changes

| Method | Path | Purpose |
|--------|------|---------|
| GET | `/api/v1/vehicles/{id}/service-history` | Completed + in-progress WOs (and active blocking WOs), line cost totals with header fallback, blocking/downtime status, cost per km when odometer delta known |
| GET | `/api/v1/maintenance/pm-due` | `{ overdue, dueSoon, items[] }` — open WOs by due status **plus** vehicles past template interval (days/km/hours) without open WO |
| GET | `/api/v1/analytics/maintenance-costs` | Monthly rollup `{ month, partsMad, labourMad, totalMad, workOrderCount }` — entitlement `analytics` or `maintenance_depth` |
| — | Report template `maintenance_monthly` | Scheduled report uses maintenance-costs query |

**Auth / tenant:** standard JWT + org scope; pm-due and service-history Viewer+; cost analytics Viewer+ with entitlement gate.

## Database changes

None required for v1 — compute from existing tables. Optional index later: `work_orders (tenant_id, vehicle, status, due)`.

## Event changes

None.

## UI changes (ostoul-web)

| Surface | Change |
|---------|--------|
| Vehicle drawer → Maintenance tab | Service history table (completed + in-progress), downtime badge when `blocks_dispatch`, cost/km column, row link into maintenance list, assign-blocker panel from gate preview |
| Fleet → Maintenance | “PM due” sub-nav or filter chip: overdue / due-soon / schedule gap |
| Overview | Keep due-soon card; counts from `GET /maintenance/pm-due` when entitled |
| Job assign / vehicle actions | Pre-flight blockers panel from assign preview; blocking WO rows include direct WO link and DVIR OOS remains visible before assign |
| Reports → schedules | New template “Maintenance costs (monthly)” |
| i18n | en / fr / ar keys for new labels |

## Edge cases

- Vehicle with no completed WOs → empty history, not an error.
- Template interval km/hours with missing odometer/engine hours → show “unknown interval” not fake overdue.
- WO with lines but zero header cost → rollup from lines.
- Cross-tenant vehicle → 404.
- Viewer role → read-only; no new write paths.

## Rollout plan

1. **Slice A** — `GET /maintenance/pm-due` + web PM due filter/dashboard ✅
2. **Slice B** — `GET /vehicles/{id}/service-history` + vehicle drawer UX ✅
3. **Slice C** — assign blocker panel on vehicle + job assign ✅
4. **Slice D** — analytics maintenance costs + report template ✅
5. Update [api/implemented.md](../api/implemented.md) + OpenAPI per slice

Entitlement: existing `maintenance_depth`; no migration.

## Acceptance (COMP-01 exit)

- [x] Vehicle page shows full service history (completed WOs, costs, downtime when blocking)
- [x] Overdue PM dashboard (WO + schedule gaps)
- [x] WO costs appear in monthly scheduled report
- [x] Blocking WO visible before assign attempt (vehicle + job)

## Open questions

- Q1: Include DVIR OOS in pm-due dashboard or keep dispatch-gates only? **Default:** dispatch preview only for assign; pm-due is maintenance-specific.
- Q2: Cost currency — tenant `currency` with MAD default? **Default:** yes, match fuel reports.
