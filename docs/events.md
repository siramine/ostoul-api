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
- **Retries:** use `RetryPolicy`; after max attempts → Dead Letter Store.
- **Producers/consumers:** document below when wiring real code.

## Catalog

| Type | Producer | Intended consumers | Payload (sketch) |
|------|----------|--------------------|------------------|
| `position.received` | `ingestion` | trips, geofences, alerts, analytics | `deviceId`, `vehicleId`, `lat`, `lng`, `speedKmh`, `heading` |
| `device.online` | `ingestion` | devices presence worker | `deviceId`, `online: true` |
| `device.offline` | `ingestion` | devices presence worker | `deviceId`, `online: false` |
| `trip.started` | trips worker | analytics, webhooks, notifications | `tripId`, `vehicleId`, `driverId`, `startedAt` |
| `trip.ended` | trips worker | analytics, webhooks | `tripId`, `vehicleId`, `distanceKm`, `endedAt` |
| `overspeed.detected` | alerts engine | notifications, webhooks | `vehicleId`, `speedKmh`, `limitKmh`, `position` |
| `geofence.entered` | geofences | alerts (+ webhook_deliveries), webhooks, dispatch | `geofenceId`, `vehicleId`, `at` |
| `geofence.exited` | geofences | alerts (+ webhook_deliveries), webhooks | `geofenceId`, `vehicleId`, `at` |

## Dead-letter handling

- Interface: `eventbus.DeadLetterStore`
- Postgres table `event_dlq` + Kafka topic `ostoul.events.dlq`
- Ops: replay / discard tooling (future)

## Transport

| Driver | Use |
|--------|-----|
| `memory` | Unit tests / single-process dev |
| `kafka` | Production path via outbox relay (`cmd/ingest`) |

## Idempotency store

Table `processed_events (consumer_name, idempotency_key)` — workers insert before side effects.

## Adding a new event

1. Add constant in `internal/eventbus/eventbus.go`
2. Document row in this catalog
3. Reference the event in the feature doc under **Event changes**
4. Prefer additive payload fields; avoid breaking renames without ADR
