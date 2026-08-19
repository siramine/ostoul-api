# Feature: Reliability → support loop (COMP-03)

| Field | Value |
|-------|-------|
| **Status** | done |
| **Owner** | platform |
| **Created** | 2026-08-19 |
| **Updated** | 2026-08-19 |
| **Wave** | Competitive Wave 1 — COMP-03 (W1-03) |
| **Related** | [fleet-reliability.md](fleet-reliability.md) · [diagnostic-timeline.md](diagnostic-timeline.md) · [support-tickets.md](support-tickets.md) · [install-workflow.md](install-workflow.md) · [warranty-rma.md](warranty-rma.md) · [competitive-implementation-plan.md](../competitive-implementation-plan.md) |

## Goal / problem statement

The Reliability Center already surfaces presence, diagnostics, recommendations, and a diagnostic timeline — but operators still **cannot close the loop** when hardware misbehaves:

- Stale/offline vehicles have no one-click path to open a support ticket with context pre-filled.
- Field reinstall / comms checks require jumping to Install workflow and re-entering vehicle/device ids.
- Open tickets and in-progress install sessions are invisible from the reliability vehicle drawer.
- `/ops/exceptions` focuses on dispatch/fuel; hardware-health triage stays siloed on `/reliability`.

COMP-03 turns reliability into a **trust + deflection** workflow: diagnose → ticket → install/RMA, without rebuilding telemetry or support engines.

## Scope

### In scope

1. **Vehicle ops context** — one read API aggregating health row, open support tickets, active install sessions, and suggested next actions.
2. **Create support ticket from reliability** — write path that snapshots presence/diagnostics/recommendations into ticket subject + description.
3. **Reliability UI actions** — timeline modal shows ops context, open ticket / start install CTAs, links to Support + Install screens.
4. **Exception board hardware rows** — stale/offline/no-power vehicles surfaced alongside dispatch/fuel anomalies (read-only deep link to reliability).
5. **Cross-links** — reliability summary counts open hardware tickets; optional RMA/warranty hints when entitlement present (Slice D). ✅

### Out of scope

- Kafka notification workers for ticket SLA breaches
- Parent/guardian or customer portal support
- Mobile Fleet Manager UX (may consume new read APIs later)
- Platform-internal health (outbox lag, Kafka lag) in tenant UI
- Automated ticket creation without operator intent

## Dependencies

- Domains: `internal/reliability`, `internal/support`, `internal/installations`, dispatch `/ops/exceptions`
- Feature docs: [fleet-reliability.md](fleet-reliability.md), [support-tickets.md](support-tickets.md), [install-workflow.md](install-workflow.md)
- Entitlements: `reliability` (read), `support` (ticket write), `install_workflow` (install CTA)

## API changes

| Method | Path | Purpose |
|--------|------|---------|
| GET | `/api/v1/reliability/vehicles/{id}/ops-context` | Vehicle health + open tickets + active install sessions + suggested actions (Slice A); `warranty` + `openRmaCases` when entitled (Slice D) |
| POST | `/api/v1/reliability/vehicles/{id}/support-ticket` | Create ticket from current health snapshot; optional `recommendation` override (Slice B) |
| GET | `/api/v1/reliability/summary` | Fleet health counts; `openSupportTickets` when entitled `support` (Slice D) |
| GET | `/api/v1/support/tickets?vehicleId=` | Filter tickets by vehicle (Slice A — extends existing list) |
| GET | `/api/v1/installations?vehicleId=` | Filter install sessions by vehicle (Slice A — extends existing list) |
| — | `GET /ops/exceptions` | Include hardware-health exception rows (Slice C) |

**Auth / tenant:** Viewer+ for reads; ticket create requires Write + entitlement `support`; ops-context requires `reliability` (support/install/warranty sections omitted when entitlements missing — not 403 for whole payload).

## Database changes

None for v1 — reuse `support_tickets`, `installation_sessions`, `vehicle_current_state`, `device_diagnostic_events`.

Optional follow-on: `support_tickets.source_recommendation` column if dedupe rules need persistence (defer until Slice B proves need).

## Event changes

- None for Slice A–C
- Optional later: `support.ticket.created_from_reliability` webhook type

## UI changes (ostoul-web)

| Surface | Change |
|---------|--------|
| Reliability summary | Open support-ticket count when `support` entitled (Slice D) |
| Reliability timeline modal | Warranty + open RMA hints when `warranty` entitled (Slice D) |
| Reliability row actions | Quick "Open ticket" when entitled (Slice C) |
| Support list | Deep link from ticket → reliability vehicle (Slice C) |
| `/ops/exceptions` | Hardware-health rows with link to reliability vehicle (Slice C) |
| i18n | en / fr / ar keys for ops actions and context labels |

## Ops context model

### Suggested action codes

| Code | When |
|------|------|
| `create_support_ticket` | Vehicle has recommendation codes and no open ticket |
| `view_support_ticket` | Open/in-progress/waiting ticket exists for vehicle |
| `create_install_session` | No device or stale/offline with device, and no active install session |
| `view_install_session` | Draft/in-progress install session for vehicle or its device |

### Ticket prefill (Slice B)

Subject template: `{plate} — {primaryRecommendation}`  
Description: JSON-free bullet list of presence, last position, power/GSM, recommendation codes, and `diagUpdatedAt`.

Severity mapping:

| Recommendation | Default severity |
|----------------|------------------|
| `stale_device` (offline) | high |
| `stale_device` (stale) | medium |
| `check_power` | high |
| `await_signal` | medium |
| none | low |

## Edge cases

- Cross-tenant vehicle → 404 on all paths.
- Vehicle with no `support` entitlement → ops-context returns health + actions only; `openTickets` empty array.
- Vehicle with no `install_workflow` entitlement → `activeInstallSessions` empty; install actions omitted.
- Multiple open tickets → all listed; actions include one `view_support_ticket` per ticket.
- Install session linked by `deviceId` only (vehicle step pending) → included when device matches vehicle's assigned device.
- Viewer role → read ops-context; cannot POST support-ticket.

## Rollout plan

1. **Slice A** — `GET /reliability/vehicles/{id}/ops-context`; extend support/install list filters by `vehicleId`; deterministic `actions[]` from health + related rows. ✅
2. **Slice B** — `POST /reliability/vehicles/{id}/support-ticket` with health snapshot prefill + severity mapping. ✅
3. **Slice C** — ostoul-web reliability modal ops panel + `/ops/exceptions` hardware rows + support deep links. ✅
4. **Slice D** — RMA/warranty hints on ops-context when entitled; reliability summary open-ticket count. ✅
5. Update [api/implemented.md](../api/implemented.md) + [openapi.yaml](../openapi.yaml) each slice.

## Acceptance (COMP-03 exit)

- [x] Operator opens reliability vehicle and sees open tickets + active installs without leaving the screen (Slice C web modal)
- [x] One-click create support ticket pre-fills diagnostic context (Slice B API; Slice C web CTA)
- [x] Stale/offline vehicles appear on ops exception board with reliability deep link (Slice C)
- [x] Install session can be started from reliability when device comms fail (Slice C — create install CTA when device assigned)
- [ ] Support tickets per 100 devices measurable ↓ (12-month target in competitive plan)

## Open questions

- Q1: Auto-create tickets for critical offline > N hours? **Default:** no — operator intent only in v1.
- Q2: Should ops-context include latest RMA case? **Default:** Slice D when `warranty` entitled.
- Q3: Dedupe open tickets by vehicle + recommendation? **Default:** warn in UI if open ticket exists; still allow create in Slice B.
