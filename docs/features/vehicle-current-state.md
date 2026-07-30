# Feature: Canonical vehicle current-state

| Field | Value |
|-------|-------|
| **Status** | implemented |
| **Owner** | platform |
| **Created** | 2026-07-30 |
| **Updated** | 2026-07-30 (live reads from current-state) |
| **Related ADRs** | ADR-0002, ADR-0005, ADR-0007 |

## Goal / problem statement

Ops screens (overview, map, lists) must reflect live telemetry — not seed/PATCH status.
One authoritative `vehicle_current_state` row per vehicle drives presence, motion, last fix, and timestamps.

## Scope

### In scope

- `vehicle_current_state` table + migration `000015` (+ `000018` device_id/attributes)
- Consumer group `ostoul-vehicle-state` on `position.received`, `device.online`, `device.offline`
- Derive presence (`online`/`offline`/`stale`) and motion (`moving`/`idling`/`parked`)
- Mirror `EffectiveStatus` onto `vehicles.status` for list/overview/analytics
- PATCH status limited to `maintenance` / `critical` / `auto` (clear override)
- Latest positions prefer current-state; history stays on `positions`
- Position ingest dual-writes current-state in the same TX (map freshness); Kafka worker still handles presence + state.changed
- Optional `vehicle.state.changed` outbox event
- Stale sweeper (online → stale after `stale_after`, default 3m)

### Out of scope

- Websocket fan-out of `vehicle.state.changed` (later)
- Dedicated presence UI beyond existing status badges

## Dependencies

- P2 Kafka durability (vehicleId partition keys, retry/DLQ)
- Ingestion position + device online/offline events

## API changes

- `PATCH /vehicles/{id}` status: only `maintenance`, `critical`, or `auto`
- List/get/overview continue to use `vehicles.status` (now telemetry-backed)

## Database changes

- `vehicle_current_state` (see migration)

## Event changes

- Consumer: `ostoul-vehicle-state`
- New type: `vehicle.state.changed` (producer: vehicle-state worker)

## UI changes

- Bootstrap/list trust API status
- Live SSE positions derive motion from speed (preserve maintenance/critical)

## Edge cases

- Out-of-order position → ignored for current-state (`IsStale` / `last_position_at`)
- Offline without position → presence offline, keep last fix
- Override not clobbered by motion until `auto`
- Silent seed vehicles → offline after migrate (not seed "moving")

## Acceptance

- move→idle→park→offline→online updates overview counts within consumer lag
- Map markers do not show seed "moving" for silent devices
