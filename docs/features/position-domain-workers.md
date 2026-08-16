# Feature: Position-driven domain workers

| Field | Value |
|-------|-------|
| **Status** | implemented |
| **Owner** | platform |
| **Created** | 2026-07-26 |
| **Updated** | 2026-08-16 |
| **Related ADRs** | ADR-0002, ADR-0005 |

## Goal / problem statement

Derive trips, geofence crossings, and overspeed alerts from `position.received`.

## Scope

### In scope

- cmd/worker consumers
- Minimal trip start/end heuristics
- Circle/polygon geofence checks
- Overspeed alert creation
- Alert rules: only `active=true` evaluate; all-disabled tenants get no default overspeed; rules cache TTL ~15s

### Out of scope

- Full trip playback API polish
- Complex alert rule DSL
- Geofence enter/exit gated by alert_rules (still always fire)

## Dependencies

- Kafka, positions, devices/vehicles mapping

## API changes

- Trips/geofences list endpoints (phase 6)

## Database changes

- trips, geofences, geofence_events, alert_rules

## Event changes

- Produced: trip.started, trip.ended, geofence.entered/exited, overspeed.detected
- Consumed (I4): device.online/offline → device state; geofence.entered/exited → alerts + webhook_deliveries

## UI changes

- Later

## Edge cases

- Idempotent replays
- Missing vehicle on device
- **Stale-vs-VCS early return after claim:** trips (and any worker that mutates from older fixes) can no-op under lag. For trips this zeroes `distance_km` on live trips even when GPS moved — see [trip-alert.md](trip-alert.md) § Future fix. Do not confuse with OSRM Match (complete-only).

## Future fix (trips distance under lag)

Product-critical: split stale handling so **distance catch-up always runs** for active trips; reserve `IsStaleVsCurrentState` for start/end. Optional path recompute from `positions` on finalize. Tracked in trip-alert + scale-500; not a telemetry-storage P0.

## Rollout plan

- Enable worker after Kafka healthy

## Open questions

- Trip end idle timeout defaults
