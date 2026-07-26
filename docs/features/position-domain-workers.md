# Feature: Position-driven domain workers

| Field | Value |
|-------|-------|
| **Status** | implemented |
| **Owner** | platform |
| **Created** | 2026-07-26 |
| **Updated** | 2026-07-26 |
| **Related ADRs** | ADR-0002, ADR-0005 |

## Goal / problem statement

Derive trips, geofence crossings, and overspeed alerts from `position.received`.

## Scope

### In scope

- cmd/worker consumers
- Minimal trip start/end heuristics
- Circle/polygon geofence checks
- Overspeed alert creation

### Out of scope

- Full trip playback API polish
- Complex alert rule DSL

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

## Rollout plan

- Enable worker after Kafka healthy

## Open questions

- Trip end idle timeout defaults
