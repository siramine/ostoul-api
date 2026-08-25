# Event Catalog

All domain events use the `eventbus.Envelope` shape:

```json
{
  "id": "evt_…",
  "type": "position.received",
  "tenantId": "org_atlas",
  "occurredAt": "2026-07-26T01:00:00Z",
  "idempotencyKey": "pos_…",
  "producer": "ingestion",
  "payload": {},
  "traceId": "…"
}
```

## Conventions

- **Names:** `noun.verb` past tense / state (`position.received`, `geofence.entered`).
- **Idempotency:** consumers must ignore duplicate `idempotencyKey` values.
- **Partition key:** `vehicleId` → `deviceId` → `tenantId` → event `id` (per-entity ordering).
- **Retries:** workers use `RetryPolicy` / `DefaultRetry()` (5 attempts, exponential backoff) before DLQ.
- **Producers/consumers:** document below when wiring real code.

## Catalog

| Type | Producer | Intended consumers | Payload (sketch) |
|------|----------|--------------------|------------------|
| `position.received` | `ingestion` | trips, geofences, alerts, dispatch-eta (throttled), **vehicle-state** (ingest dual-write) | `deviceId`, `vehicleId`, `positionId`, `lat`, `lng`, `speedKmh`, `heading`, `altitudeM`, `ignition`, `recordedAt`, `attributes` (allowlisted by default via `OSTOUL_POSITION_EVENT_SLIM`; set `=0` for full bag) |
| `device.online` | `ingestion` | devices presence worker, **vehicle-state** | `deviceId`, `online: true` |
| `device.offline` | `ingestion` | devices presence worker, alerts (`offline` rules), **vehicle-state** | `deviceId`, `online: false` |
| `trip.started` | trips worker | notifications | `tripId`, `vehicleId`, `driverId`, `startedAt` |
| `trip.ended` | trips worker | analytics | `tripId`, `vehicleId`, `distanceKm`, `endedAt` |
| `overspeed.detected` | alerts engine | notifications, webhooks | `vehicleId`, `speedKmh`, `limitKmh`, `alertId` |
| `alert.created` | alerts engine | notifications, webhooks | `alertId`, `type`, `vehicleId`, `ruleId` (geofence/battery/ext-power/fuel_sudden_drop as well as idle/harsh/offline) |
| `alert.rules_changed` | catalog API | alerts worker (invalidate rules cache) | `ruleId`, `action` (`created`/`updated`/`deleted`) |
| `geofence.entered` | geofences | alerts (only if active `geofence_enter` rule) + webhook_deliveries, notifications | `geofenceId`, `vehicleId`, `at` |
| `geofence.exited` | geofences | alerts (only if active `geofence_exit` rule) + webhook_deliveries, notifications | `geofenceId`, `vehicleId`, `at` |
| `vehicle.state.changed` | vehicle-state worker | (optional WS fan-out later) | `vehicleId`, `from`, `to` |
| `job.created` | dispatch API | notifications | `jobId`, `reference` |
| `job.assigned` | dispatch API | notifications | `jobId`, `vehicleId`, `driverId` |
| `job.status_changed` | dispatch API | notifications | `jobId`, `from`, `to`; on complete may include `plannedDistanceM`, `actualDistanceM` (R6; free-flow / GPS haversine, not traffic) |
| `stop.arrived` | dispatch API / ETA assist (`OSTOUL_AUTO_ARRIVE=auto`) | notifications | `jobId`, `stopId`, `vehicleId` |
| `stop.arrive_suggested` | ETA worker (`suggest`, default) | notifications | `jobId`, `stopId`, `vehicleId` |
| `stop.completed` | dispatch API | notifications | `jobId`, `stopId` |
| `pod.submitted` | dispatch API | notifications | `jobId`, `stopId`, `podId` |
| `job.late` | ETA worker | notifications, alerts | `jobId`, `stopId`, `windowEnd` |
| `route.deviated` | dispatch-detour worker | notifications, alerts | `jobId`, `vehicleId`, `distanceM`, `corridorRadiusM`, `minMinutes` (R6; tenant `detourAlertEnabled`) |
| `dvir.submitted` | dispatch API | notifications | `submissionId`, `vehicleId`, `status` |
| `dvir.failed` | dispatch API | notifications, gates | `submissionId`, `vehicleId` |
| `fuel.logged` | dispatch API | (analytics later) | `fuelLogId`, `vehicleId`, `liters` |
| `fuel.probe.drop` | alerts worker | notifications, webhooks | `alertId`, `vehicleId`, `ruleId`, `fromPct`, `toPct`, `dropPct`, `threshold`, `stationary`, `lat?`, `lng?` |
| `rental.agreement_activated` | rental API | notifications | `agreementId`, `vehicleId`, `customerId` |
| `rental.checked_out` | rental API | analytics later | `agreementId`, `vehicleId`, `checkoutId`, `checkoutAt` |
| `rental.returned` | rental API | usage recompute | `agreementId`, `vehicleId`, `returnId`, `returnAt` |
| `rental.damage_reported` | rental API | notifications | `agreementId`, `damageReportId`, `totalCents` |
| `rental.overdue` | rental-overdue worker | alerts, notifications | `agreementId`, `vehicleId`, `endAt`, `breachId` |
| `rental.mileage_exceeded` | rental-limits worker | alerts, charges | `agreementId`, `vehicleId`, `distanceKm`, `limitKm`, `breachId` |
| `rental.geofence_violated` | rental-limits worker | alerts | `agreementId`, `vehicleId`, `geofenceId`, `breachId` |
| `rental.region_violated` | rental-limits worker | alerts | `agreementId`, `vehicleId`, `lat`, `lng`, `breachId` |
| `rental.stolen_declared` | rental API | notifications, immobilize suggest | `caseId`, `agreementId`, `vehicleId`, `customerId` |
| `rental.renter_reviewed` | rental API | analytics later | `reviewId`, `agreementId`, `customerId`, `vehicleId`, `overallScore` |
| `rental.renter_review_flagged` | rental API | admin moderation | `flagId`, `reviewId`, `reason` |
| `immobilize.requested` | immobilize API | notifications, audit fan-out | `requestId`, `vehicleId`, `agreementId?`, `reason` |
| `immobilize.approved` | immobilize API | immobilize worker | `requestId`, `vehicleId`, `approverUserId` |
| `immobilize.acked` | immobilize worker | notifications, rental | `requestId`, `vehicleId`, `commandId` |
| `immobilize.failed` | immobilize worker | notifications, alerts | `requestId`, `vehicleId`, `error` |
| `immobilize.restore_requested` | immobilize API | immobilize worker | `requestId`, `vehicleId`, `restorerUserId` |
| `immobilize.restored` | immobilize worker | notifications | `requestId`, `vehicleId`, `commandId` |
| `driver.score.updated` | driver-safety worker | (webhooks later) | `driverId`, `date`, `score`, `components` |
| `driver.coaching.created` | driver-safety worker / coaching API | notifications (optional later) | `coachingId`, `driverId`, `alertId?`, `scoreDate?` |

## Planned (O12 verticals)

Listed for design lock. **Do not** add `internal/eventbus` constants until the first producer PR for each type. Feature docs: [vehicle-rental.md](features/vehicle-rental.md), [school-transport.md](features/school-transport.md), [remote-immobilization.md](features/remote-immobilization.md), [school-mobile-apps.md](features/school-mobile-apps.md).

### Immobilize

| Type | Producer | Intended consumers | Payload (sketch) | Status |
|------|----------|--------------------|------------------|--------|
| `immobilize.requested` | immobilize API | notifications, audit fan-out | `requestId`, `vehicleId`, `agreementId?`, `reason` | implemented (R0) |
| `immobilize.approved` | immobilize API | immobilize worker | `requestId`, `vehicleId`, `approverUserId` | implemented (R0) |
| `immobilize.acked` | immobilize worker | notifications, rental | `requestId`, `vehicleId`, `commandId` | implemented (R5 live) |
| `immobilize.failed` | immobilize worker | notifications, alerts | `requestId`, `vehicleId`, `error` | implemented (R5) |
| `immobilize.restore_requested` | immobilize API | immobilize worker | `requestId`, `vehicleId`, `restorerUserId` | implemented (R5) |
| `immobilize.restored` | immobilize worker | notifications | `requestId`, `vehicleId`, `commandId` | implemented (R5 live) |

### Rental

| Type | Producer | Intended consumers | Payload (sketch) | Status |
|------|----------|--------------------|------------------|--------|
| `rental.agreement_activated` | rental API | notifications | `agreementId`, `vehicleId`, `customerId` | implemented (R2) |
| `rental.checked_out` | rental API | analytics later | `agreementId`, `vehicleId`, `checkoutId`, `checkoutAt` | implemented (R2) |
| `rental.returned` | rental API | usage recompute | `agreementId`, `vehicleId`, `returnId`, `returnAt` | implemented (R2) |
| `rental.overdue` | rental-overdue worker | alerts, notifications | `agreementId`, `vehicleId`, `endAt` | implemented (R3) |
| `rental.mileage_exceeded` | rental-limits worker | alerts, charges | `agreementId`, `vehicleId`, `distanceKm`, `limitKm` | implemented (R3) |
| `rental.geofence_violated` | rental-limits / geofence consumer | alerts, optional immobilize policy | `agreementId`, `vehicleId`, `geofenceId` | implemented (R3) |
| `rental.region_violated` | rental-limits (geofence-set) | alerts | `agreementId`, `vehicleId`, `geofenceId` | implemented (R3) |
| `rental.stolen_declared` | rental API | notifications, immobilize suggest | `caseId`, `agreementId`, `vehicleId` | implemented (R5) |
| `rental.damage_reported` | rental API | notifications | `agreementId`, `damageReportId` | implemented (R2) |
| `rental.renter_reviewed` | rental API | analytics later | `reviewId`, `agreementId`, `customerId`, `overallScore` | implemented (RH1) |
| `rental.renter_review_flagged` | rental API | admin moderation | `flagId`, `reviewId`, `reason` | implemented (RH4) |

### School

| Type | Producer | Intended consumers | Payload (sketch) | Status |
|------|----------|--------------------|------------------|--------|
| `school.run_started` | school driver/admin API | push ops | `runId`, `vehicleId`, `driverId` | implemented (S2) |
| `school.run_completed` | school driver/admin API | reports | `runId`, `vehicleId` | implemented (S2) |
| `school.stop_arrived` | school API / geofence assist | attendance assist | `runId`, `stopId`, `vehicleId` | implemented (S2 driver confirm) |
| `school.stop_departed` | school API / geofence assist | missed-pickup check | `runId`, `stopId`, `vehicleId` | implemented (S2 driver confirm) |
| `school.student_boarded` | school driver API | parent push (opt-in) | `runId`, `studentId`, `stopId` | implemented (S2) |
| `school.student_alighted` | school driver API | parent push | `runId`, `studentId`, `stopId` | implemented (S2) |
| `school.missed_pickup` | school-boarding worker | parent + driver + ops | `runId`, `studentId`, `stopId` | implemented (S4) |
| `school.arrival_imminent` | school-arrival worker | parent push | `runId`, `studentId`, `etaAt`, `distanceM` (OSRM when enabled) | implemented (S4; OSRM R4) |
| `school.route_deviated` | school-deviation worker | alerts, ops, policy parent | `runId`, `vehicleId` | implemented (S4) |
| `school.sos` | school driver API | alerts, high-sev push | `runId`, `vehicleId`, `driverId` | implemented (S2; alert type `school_sos`) |

**Phone GPS:** reuse existing `position.received` (Pipeline `Producer: "ingestion"`); set `Attributes.source=mobile_driver`. No separate phone-position event type.

## Planned (O13 verticals)

Listed for design lock. **Do not** add `internal/eventbus` constants until the first producer PR for each type. Feature docs: [cold-chain.md](features/cold-chain.md), [construction-equipment.md](features/construction-equipment.md), [waste-municipal.md](features/waste-municipal.md), [field-service.md](features/field-service.md). Parent: [o13-verticals-implementation-plan.md](o13-verticals-implementation-plan.md).

### Cold-chain

| Type | Producer | Intended consumers | Payload (sketch) | Status |
|------|----------|--------------------|------------------|--------|
| `coldchain.excursion_started` | coldchain-eval worker | alerts, notifications | `excursionId`, `vehicleId`, `channel`, `min`, `max`, `observed` | implemented (CC1) |
| `coldchain.excursion_ended` | coldchain-eval worker | notifications, reports | `excursionId`, `vehicleId`, `channel`, `endedAt` | implemented (CC1) |
| `coldchain.sensor_disconnected` | coldchain-eval worker | alerts | `vehicleId`, `channel`, `silentForSec` | implemented (CC1) |
| `coldchain.door_open` | coldchain-eval worker | alerts | `vehicleId`, `at`, `tempC` | implemented (CC1; tempC CC2) |
| `coldchain.calibration_due` | coldchain API / hourly ticker | alerts, notifications | `calibrationId`, `vehicleId`, `dueAt` | implemented (CC4) |

### Construction

| Type | Producer | Intended consumers | Payload (sketch) | Status |
|------|----------|--------------------|------------------|--------|
| `construction.hours_updated` | construction-hours worker | maintenance hooks (`construction-maintenance`) | `vehicleId`, `hours`, `source`, `delta` | produced + consumed (CX3) |
| `construction.after_hours_movement` | construction-site worker | alerts, notifications | `vehicleId`, `siteId`, `at` | produced |
| `construction.unauthorized_exit` | construction-site worker | alerts | `vehicleId`, `siteId`, `geofenceId` | produced |
| `construction.excessive_idle` | construction-site / alerts | alerts | `vehicleId`, `idleSec` | planned |

### Waste

| Type | Producer | Intended consumers | Payload (sketch) | Status |
|------|----------|--------------------|------------------|--------|
| `waste.run_started` | waste API | notifications | `runId`, `routeId`, `vehicleId` | implemented (WM2) |
| `waste.stop_serviced` | waste API / waste-progress | progress UI | `runId`, `stopId`, `vehicleId`, `verifyMethod` | implemented (WM3) |
| `waste.stop_missed` | waste API / waste-progress | alerts, reports | `runId`, `stopId`, `missId`, `reason` | implemented (WM3) |
| `waste.run_completed` | waste API / waste-progress | reports | `runId`, `routeId` | implemented (WM2) |
| `waste.route_incomplete` | waste API / waste-progress | alerts, notifications | `runId`, `missCount` | implemented (WM3) |

### Field service

| Type | Producer | Intended consumers | Payload (sketch) | Status |
|------|----------|--------------------|------------------|--------|
| `fieldservice.job_created` | fieldservice API | analytics | `jobId`, `presetId?` | produced (FS1) |
| `fieldservice.sla_breached` | fieldservice-sla worker | alerts, notifications | `jobId`, `slaDueAt` | produced (FS3) |
| `fieldservice.sla_rescued` | fieldservice-sla worker | reports | `jobId`, `completedAt` | produced (FS3) |

## Dead-letter handling

- Interface: `eventbus.DeadLetterStore` (Postgres `event_dlq` is system of record)
- After retries are exhausted, workers write **Postgres `event_dlq` and Kafka `ostoul.events.dlq`** (headers: original topic/partition/offset, consumer, error, attempts)
- Poison (undecodable) messages are DLQ’d then committed so they do not block the partition
- Ops: `go run ./cmd/dlq list|replay|discard` or Admin API `GET/POST /api/v1/admin/dlq…` (Admin role, **tenant-scoped**)
- `event_outbox` / `event_dlq` store `tenant_id` for ops filtering (also present on envelope JSON)
- Outbox relay uses **claim leases** (`claimed_at`) so concurrent ingest processes do not double-publish
- Replay re-inserts into `event_outbox` and clears matching `processed_events` rows

## Out-of-order positions

- Kafka keys prefer `vehicleId` so one vehicle is totally ordered per partition
- Trip and geofence workers skip mutations when a newer `positions.recorded_at` already exists for the vehicle
- Vehicle-state worker ignores older fixes for `vehicle_current_state` (`last_position_at` / `eventbus.IsStale`)
- History rows are still inserted at ingest time (`ON CONFLICT (id) DO NOTHING`); duplicate ids do not re-emit outbox events

## Transport

| Driver | Use |
|--------|-----|
| `memory` | Unit tests / single-process dev |
| `kafka` | Production path via outbox relay (`cmd/ingest`) |

## Idempotency store

Table `processed_events (consumer_name, idempotency_key)` — workers insert before side effects.

## Metrics (ingest / worker)

- `ostoul_ingest_outbox_pending`, `ostoul_ingest_published_total`, `ostoul_ingest_publish_errors_total`
- `ostoul_worker_retry_total`, `ostoul_worker_dlq_total`, `ostoul_worker_consumer_lag`, `ostoul_worker_handler_duration`

## Adding a new event

1. Add constant in `internal/eventbus/eventbus.go`
2. Document row in this catalog
3. Reference the event in the feature doc under **Event changes**
4. Prefer additive payload fields; avoid breaking renames without ADR
