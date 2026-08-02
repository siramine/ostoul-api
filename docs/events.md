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
| `position.received` | `ingestion` | trips, geofences, alerts, dispatch-eta (throttled), **vehicle-state** (ingest dual-write) | `deviceId`, `vehicleId`, `lat`, `lng`, `speedKmh`, `heading`, `ignition` |
| `device.online` | `ingestion` | devices presence worker, **vehicle-state** | `deviceId`, `online: true` |
| `device.offline` | `ingestion` | devices presence worker, alerts (`offline` rules), **vehicle-state** | `deviceId`, `online: false` |
| `trip.started` | trips worker | notifications | `tripId`, `vehicleId`, `driverId`, `startedAt` |
| `trip.ended` | trips worker | analytics | `tripId`, `vehicleId`, `distanceKm`, `endedAt` |
| `overspeed.detected` | alerts engine | notifications, webhooks | `vehicleId`, `speedKmh`, `limitKmh`, `alertId` |
| `alert.created` | alerts engine | notifications, webhooks | `alertId`, `type`, `vehicleId`, `ruleId` |
| `geofence.entered` | geofences | alerts (+ webhook_deliveries), notifications | `geofenceId`, `vehicleId`, `at` |
| `geofence.exited` | geofences | alerts (+ webhook_deliveries), notifications | `geofenceId`, `vehicleId`, `at` |
| `vehicle.state.changed` | vehicle-state worker | (optional WS fan-out later) | `vehicleId`, `from`, `to` |
| `job.created` | dispatch API | notifications | `jobId`, `reference` |
| `job.assigned` | dispatch API | notifications | `jobId`, `vehicleId`, `driverId` |
| `job.status_changed` | dispatch API | notifications | `jobId`, `from`, `to` |
| `stop.arrived` | dispatch API / ETA assist (`OSTOUL_AUTO_ARRIVE=auto`) | notifications | `jobId`, `stopId`, `vehicleId` |
| `stop.arrive_suggested` | ETA worker (`suggest`, default) | notifications | `jobId`, `stopId`, `vehicleId` |
| `stop.completed` | dispatch API | notifications | `jobId`, `stopId` |
| `pod.submitted` | dispatch API | notifications | `jobId`, `stopId`, `podId` |
| `job.late` | ETA worker | notifications, alerts | `jobId`, `stopId`, `windowEnd` |
| `dvir.submitted` | dispatch API | notifications | `submissionId`, `vehicleId`, `status` |
| `dvir.failed` | dispatch API | notifications, gates | `submissionId`, `vehicleId` |
| `fuel.logged` | dispatch API | (analytics later) | `fuelLogId`, `vehicleId`, `liters` |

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
