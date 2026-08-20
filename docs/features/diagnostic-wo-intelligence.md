# Feature: Diagnostic → WO intelligence (COMP-08)

| Field | Value |
|-------|-------|
| **Status** | done |
| **Owner** | platform |
| **Created** | 2026-08-20 |
| **Updated** | 2026-08-20 |
| **Wave** | Competitive Wave 2 — COMP-08 (W2-01) |
| **Related** | [maintenance-ops-v2.md](maintenance-ops-v2.md) · [maintenance-depth.md](maintenance-depth.md) · [fleet-reliability.md](fleet-reliability.md) · [diagnostic-timeline.md](diagnostic-timeline.md) · [competitive-implementation-plan.md](../competitive-implementation-plan.md) (W2-01) |

## Goal / problem statement

Operators see presence/power/GSM on Reliability and run PM/work orders on Maintenance — but **OBD/CAN fault codes never become maintenance work**. Motive-style “diagnostic → WO” is missing:

- Fault codes in position attributes are ignored (no ingest into VCS / timeline).
- No triage board ranking risk or recommending a work-order shape.
- Creating a WO from a code is manual copy/paste with no linkage or dedupe.

COMP-08 closes that loop on top of existing `work_orders`, `device_diagnostic_events`, and reliability surfaces — **no second CMMS**.

## Locked decisions

| # | Decision |
|---|----------|
| **D1** | Deterministic code → risk / recommended WO. **No ML.** |
| **D2** | Entitlement `maintenance_depth` gates triage + create-from-fault. Fault codes still land on VCS/timeline whenever attrs are present (ingest always-on like other diag fields). |
| **D3** | Active codes live on `vehicle_current_state.fault_codes` (JSONB string array). Changes append `fault_code` / `fault_cleared` rows to `device_diagnostic_events`. |
| **D4** | Create WO via catalog `work_orders` with `source_fault_code` for linkage/dedupe. Prefer existing open WO for same vehicle+code over duplicates. |
| **D5** | Reliability vehicle detail/timeline may show fault events; Maintenance owns the triage → WO UX. |

## Scope

### In scope

1. **Fault-code ingestion** — parse CAN/OBD attribute aliases → VCS `fault_codes` + diagnostic timeline events.
2. **Triage read model** — fleet list of active codes with risk, recommended action, open-WO link.
3. **Code → recommended WO / risk** — deterministic catalog (prefix + known codes + keyword fallbacks).
4. **Create WO from fault** — one-shot POST that prefills type/priority/`blocksDispatch` and sets `source_fault_code`.
5. **Web** — Maintenance diagnostic triage + Reliability CTA into create/view WO.
6. **i18n** en/fr/ar; simfixture seed (multi-risk DTCs, linked WOs, timeline history) + simday OsmAnd `dtcs` emit.

### Out of scope

- Predictive / ML maintenance (later Wave)
- Parts inventory / dealer DTC databases
- Auto-create WO without operator intent (operator confirms create)
- COMP-05b, COMP-09, COMP-10
- Native mobile UX

## Dependencies

- Domains: `internal/maintenance`, `internal/catalog` (work orders), `internal/vehicles` (VCS), `device_diagnostic_events`, position attribute map
- Feature docs: [maintenance-ops-v2.md](maintenance-ops-v2.md), [fleet-reliability.md](fleet-reliability.md), [diagnostic-timeline.md](diagnostic-timeline.md)
- Entitlement: `maintenance_depth` (Professional+)

## API changes

| Method | Path | Purpose |
|--------|------|---------|
| GET | `/api/v1/maintenance/fault-triage` | Fleet active-fault triage + summary (Slice A); risk/action fields (Slice B) |
| POST | `/api/v1/maintenance/fault-triage/work-orders` | Create (or return existing open) WO from vehicle+code (Slice A/B) |
| GET | `/api/v1/reliability/vehicles/{id}` | Includes `activeFaultCodes[]` when VCS has codes (Slice A) |
| GET | `/api/v1/reliability/vehicles/{id}/timeline` | May include `fault_code` / `fault_cleared` kinds (ingest) |

**Auth / tenant:** Viewer+ read; Write for create-WO. `requireMaintenanceDepth` on fault-triage routes. Reliability detail remains `reliability`.

## Database changes

- Migration `000100_diagnostic_fault_codes.sql`:
  - `vehicle_current_state.fault_codes JSONB NOT NULL DEFAULT '[]'`
  - `vehicle_current_state.fault_updated_at TIMESTAMPTZ`
  - `work_orders.source_fault_code TEXT NOT NULL DEFAULT ''`
  - Index `(tenant_id, vehicle_id, source_fault_code)` where code set and not deleted

## Attribute map (CAN/OBD)

Position `attributes` → normalized uppercase codes (first matching key wins). Implemented in `internal/telemetry/faults.go`.

| Source keys (popular) | Notes |
|----------------------|--------|
| `dtcs`, `dtc`, `faultCodes`, `fault_codes`, `obdDtc`, `obd_dtc`, `diagnosticCodes`, `troubleCodes` | string, comma/space-separated string, or array of strings |
| `io281` | Teltonika DTC bitmap/string when present as string codes |

Empty / cleared attrs → VCS `[]` and `fault_cleared` events for codes that dropped.

## Event changes

- Timeline kinds: `fault_code` (attrs: `code`, `risk`, `category`), `fault_cleared` (attrs: `code`)
- No Kafka for MVP

## UI changes (ostoul-web)

| Surface | Change |
|---------|--------|
| Fleet → Maintenance | Diagnostic triage strip: risk filters, create/view WO (Slice C) |
| Reliability vehicle modal | Active fault codes + create WO when `maintenance_depth` (Slice C) |
| i18n | en / fr / ar (Slice D) |

## Rollout

1. **Slice A** — ingest + VCS + triage read + create-WO path; OpenAPI + `api/implemented.md` ✅
2. **Slice B** — risk catalog + recommended action fields on triage/create ✅
3. **Slice C** — web Maintenance + Reliability UX ✅
4. **Slice D** — i18n + competitive plan §9 + seed + this doc ✅

## Acceptance (COMP-08 exit)

- [x] Fault codes in attrs update VCS and appear on diagnostic timeline
- [x] Triage board lists active codes with risk + recommended WO shape
- [x] Operator can create (or open existing) WO from a fault in one action
- [x] en / fr / ar chrome shipped
- [x] Entitlement `maintenance_depth` gates triage/create; Starter → 403 / plan empty state

## Open questions

- Q1: Auto-open WO below a risk threshold? **Default:** no — operator confirms (honesty + avoid spam).
- Q2: Clear fault when WO completes? **Default:** no — codes clear from telemetry only.
