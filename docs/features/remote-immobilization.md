# Feature: Remote immobilization

| Field | Value |
|-------|-------|
| **Status** | approved |
| **Owner** | platform |
| **Created** | 2026-08-11 |
| **Updated** | 2026-08-11 |
| **Related ADRs** | ADR-0003, ADR-0004, ADR-0005 |
| **Parent plan** | [o12-verticals-implementation-plan.md](../o12-verticals-implementation-plan.md) |

**Locked defaults (parent plan):** D5 — Enterprise entitlement + device capability; rental may *request* when both `rental` and `immobilize` are on.

**Closeout (2026-08-11):** R0 scaffold + R5 live Traccar path shipped with speed/capability gates, audit, and trust tests. Soft-delete deferred.

## Goal / problem statement

Operators (especially rental / stolen workflows) need a **safety-gated** remote engine-stop / restore path with mandatory confirmation, audit, optional two-person approval, and reliable ack/timeout handling — never while the vehicle is moving.

## Scope

### In scope

- Package `internal/immobilize`; HTTP under `/api/v1/immobilize/…`
- Entitlement `immobilize` (**Enterprise only**)
- Request → pending approval → approve/reject → worker → Traccar command → ack/fail
- Emergency **restore mobility** path
- Hard safety: reject when `vehicle_current_state.speedKmh > 0` (or unsafe policy) → 409 `unsafe_to_immobilize`
- Device capability flag (hardware catalogue / O9) — enabled devices only
- Optional two-person approval (`requester_user_id ≠ approver_user_id`) — tenant policy
- Full audit on request, approve, reject, restore
- Link from rental stolen cases / agreement context (`agreementId?`)
- Optional school policy hook (usually off — not required for school MVP)

### Out of scope (wave-specific)

- **R0 scaffold:** API + policy + command stub (no live Traccar yet)
- **R5 live:** real Traccar `engineStop` / custom cmd + restore
- Changing Traccar position ingestion / Pipeline
- Automatic immobilize on geofence exit without human approval
- School default-on immobilize

## Waves

| Wave | Scope |
|------|--------|
| **R0** | Module + policy + API stub + events scaffold; command path no-op or dry-run |
| **R5** | Live Traccar command + ack/timeout + restore; stolen workflow integration |

**R0 shipped:** `internal/immobilize` + HTTP under `/api/v1/immobilize/…`; hard reject when `speedKmh > 0` → 409 `unsafe_to_immobilize`; device `capImmobilize` (D5); stub worker (superseded by R5).

**R5 shipped:** live Traccar `engineStop` / `engineResume` via immobilize worker; ack/timeout/failure → `immobilize.acked` | `immobilize.failed` + alert `immobilize_failed`; restore → `restore_pending` → worker → `immobilize.restored`; rental stolen workflow links optional immobilize requests; ostoul-web confirm modal + Stolen cases.

## Entitlement choice

**`immobilize` (Enterprise only)** — same packaging tier as `branches` / `custom_roles` / `data_governance`.

| Option | Why not / why |
|--------|----------------|
| Bundle into `rental` | Immobilize is a high-risk safety surface; not all rental tenants want it |
| Professional+ | Competitive §10.2 / plan §3.1 recommend Enterprise |
| **`immobilize`** | Clear sellable + safety packaging; rental *requests* only when both flags on (D5) |

## Dependencies

- Domains: `vehicle_current_state`, devices / hardware catalogue capability, Traccar `SendCommand`, billing, audit, outbox
- Feature docs: [vehicle-rental.md](vehicle-rental.md) (primary consumer), parent O12 plan
- School: optional policy only — no requirement to ship immobilize for school vertical

## API changes

Base: `/api/v1/immobilize` — entitlement `immobilize`; Admin (and policy roles) write.

| Method | Path | Purpose |
|--------|------|---------|
| POST | `/requests` | `{ vehicleId, reason, agreementId? }` — safety check then `pending_approval` |
| POST | `/requests/{id}/approve` | Second actor if two-person; emits approve event |
| POST | `/requests/{id}/reject` | Cancel pending |
| POST | `/requests/{id}/restore` | Restore mobility command path |
| GET | `/requests/{id}` | Status + ack/fail detail |

**Auth / tenant:** cross-tenant IDs → 404; Viewer cannot approve.

## Database changes

| Table / column | Purpose |
|----------------|---------|
| `immobilize_requests` | Request lifecycle, reason, vehicle, optional agreement, requester/approver, status, command refs |
| Device / model capability | Flag that hardware supports engine stop (catalogue) |
| Tenant policy | Two-person required?, school immobilize allowed? |

## Event changes

**Event changes:** `immobilize.requested` / `approved` / `acked` / `failed` / `restore_requested` / `restored` producers shipped (R5 live command path).

## Hard safety rules

1. Never immobilize when `speedKmh > 0` — treat violations as critical defects; integration test required.
2. Permission + mandatory confirmation UI + full audit.
3. Optional two-person approval when tenant policy requires it.
4. Ack / timeout / failure handling; always expose restore path.
5. Tenant policy: enabled devices only via capability flag.

```mermaid
sequenceDiagram
  participant U as Admin / Approver
  participant API as immobilize API
  participant OB as outbox
  participant W as immobilize worker
  participant TC as Traccar
  participant VS as vehicle_current_state

  U->>API: POST /immobilize/requests
  API->>VS: read speedKmh, ignition
  alt speedKmh > 0 OR unsafe
    API-->>U: 409 unsafe_to_immobilize
  else safe
    API->>API: pending_approval
    API->>OB: immobilize.requested
    U->>API: POST …/approve
    API->>OB: immobilize.approved
    W->>TC: engineStop / custom cmd
    TC-->>W: commandResult / timeout
    W->>OB: immobilize.acked | immobilize.failed
  end
```

## UI changes

- Shared immobilize confirm modal (speed-gate messaging) from rental agreement / stolen case screens
- Request status on stolen case detail
- Billing label en/fr/ar for `immobilize`

## Edge cases

- Moving vehicle → 409 (never queue)
- Same user approve when two-person required → 403/409
- Device without capability → 409
- Plan has `rental` but not `immobilize` → 403 on immobilize routes
- Command timeout → `immobilize.failed` + alert; operator can retry/restore
- Cross-tenant → 404

## Rollout plan

1. F0: this doc approved + entitlement + planned events.
2. R0 scaffold (stub command) with rental R1–R3 progressing in parallel.
3. R5 live Traccar after R0 + R3.

Monitoring: command latency, fail rate, 409 unsafe counts. Rollback: disable entitlement / worker; leave restore path available for stuck vehicles if any live cmds were sent.

## Open questions

- Two-person approval required vs optional per tenant (parent §11 — default optional until policy UI).
