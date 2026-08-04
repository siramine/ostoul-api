# Feature: Diagnostic timeline (R8)

| Field | Value |
|-------|-------|
| **Status** | implemented |
| **Owner** | engineering |
| **Created** | 2026-08-04 |
| **Updated** | 2026-08-04 |
| **Ticket** | R8 |
| **Related ADRs** | vehicle current-state; ADR-0001 |

## Goal / problem statement

Let fleet operators open a vehicle on Fleet Reliability and see **when** presence changed (online / offline / stale), so support can explain gaps without reading Kafka or Traccar.

## Scope

### In scope

- Append-only writes to existing `device_diagnostic_events` on presence transitions:
  - `MarkStale` → `presence_stale`
  - `UpsertPresence` → `presence_online` / `presence_offline`
  - Kafka / ingest position apply recovering to online → `presence_online`
- `GET /api/v1/reliability/vehicles/{id}/timeline` (Viewer+, entitlement `reliability`)
- `GET /api/v1/reliability/vehicles/{id}` vehicle health detail (same gate)
- Reliability UI: select row → diagnostic timeline modal
- Feature doc + HTTP isolation / entitlement tests

### Out of scope

- Action execution (reboot / support notes) — R later
- Internal platform health — R9
- Power/GSM material-change events (presence transitions only for now)
- Timescale / long retention jobs for diagnostic events

## Dependencies

- Domains: `vehicle_current_state`, `device_diagnostic_events`, `reliability` service, billing `reliability`
- Feature docs: `fleet-reliability.md`

## API changes

| Method | Path | Notes |
|--------|------|-------|
| GET | `/api/v1/reliability/vehicles/{id}` | Vehicle health + recommendations |
| GET | `/api/v1/reliability/vehicles/{id}/timeline?limit=` | `{ vehicle, events[] }`; default limit 50, max 200 |

### Event DTO

```json
{ "id": "dde_…", "at": "…", "kind": "presence_stale", "summary": "…", "attrs": { "from": "online", "to": "stale" } }
```

Kinds: `presence_online` | `presence_offline` | `presence_stale`.

Auth: JWT Viewer+; entitlement `reliability`. Tenant: `X-Org-Id` / membership.

## Database changes

- None (reuses migration `000032_reliability_diagnostics.sql`)

## Event changes

- None produced to Kafka for MVP; timeline rows are DB-only

## UI changes

- `ReliabilityView`: click vehicle row opens timeline modal via `api.reliabilityVehicleTimeline`
- EN/FR labels for event kinds

## Edge cases

- Unknown vehicle / other tenant → 404
- Starter plan → 403 `plan_required`
- Hot ingest dual-write recovers stale/offline → online and appends `presence_online`
- Empty events → UI empty state (no synthetic current_state row)

## Acceptance criteria

1. Stale loop writes `presence_stale` for each flipped vehicle
2. Ingest recovery from stale/offline writes `presence_online`
3. Timeline API returns only caller-tenant events
4. Professional can load timeline in UI; Starter sees plan-required
5. No Kafka / outbox / Traccar hostnames in timeline JSON
