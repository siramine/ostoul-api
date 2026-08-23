# Ostoul Architecture

## Purpose

Ostoul is a multi-tenant fleet telematics SaaS. The product UI and public API are **Ostoul**. Traccar is an **infrastructure subsystem** used for:

- device protocol decoding
- TCP/UDP connection management
- raw position / status emission

Ostoul owns tenants, users, fleets, vehicles, drivers, devices (canonical IDs), trips, alerts, geofences, maintenance, dispatch, billing, analytics, integrations, and notifications.

## High-level diagram

```
Devices ──(protocols)──► Traccar ──(webhook/events)──► Ostoul Traccar Adapter
                                                         │
                                                         ▼
                                                   Ingestion Pipeline
                                                         │
                                                         ▼
                                                    Event Bus
                              ┌──────────┬───────────┼───────────┬──────────┐
                              ▼          ▼           ▼           ▼          ▼
                           Telemetry   Trips     Geofences    Alerts   Analytics
                              │
                              ▼
                         Ostoul API  ◄──── ostoul-web / partners
```

## Service boundaries

| Process | Role |
|---------|------|
| `cmd/api` | Public REST `/api/v1`, JWT/OIDC auth; optional Traccar webhook (sync or async enqueue) |
| `cmd/ingest-http` | Dedicated Traccar webhook → Kafka `ostoul.positions.raw` → parallel Bridge consumers (scale path) |
| `cmd/ingest` | Outbox → Kafka `ostoul.events` relay |
| `cmd/worker` | Async domain consumers (trips, geofences, alerts) |

Internal packages under `internal/<domain>` define **interfaces** and domain types. HTTP handlers depend on those interfaces only.

## Persistence

Postgres is the system of record (ADR-0004). Telemetry publish uses a **transactional outbox** (ADR-0007): position + `event_outbox` in one transaction; `cmd/ingest` relays to Kafka (ADR-0005).

## Auth

Local HS256 JWT from `/auth/login`, plus optional OIDC/JWKS verifier when `OSTOUL_OIDC_ISSUER` is set (ADR-0006).

## Traccar integration approach

1. Traccar never stores Ostoul business entities as source of truth.
2. Adapter code lives exclusively in `internal/traccar`.
3. Adapter responsibilities:
   - receive Traccar payloads
   - map Traccar device ID → Ostoul device ID (`devices.Mapper`)
   - normalize units/fields into `telemetry.Position`
   - publish via `ingestion.Pipeline` → EventBus
   - optionally dispatch commands back to Traccar
4. Domain packages must not import Traccar DTOs.

## Event flow

1. Position arrives (Traccar webhook or future MQTT bridge).
2. `ingestion.Pipeline` persists (when store configured) and publishes `position.received`.
3. Subscribers (trip detector, geofence evaluator, alert engine, analytics) react.
4. Consumers are **idempotent** using `Envelope.IdempotencyKey`.
5. Failed handling goes to Dead Letter (`event_dlq`). Operators replay/discard via `ostoul-dlq` CLI or Admin API (`/api/v1/admin/dlq`).

See [`events.md`](events.md).

## Data ownership

| Data | Owner |
|------|-------|
| Tenants, users, RBAC | Ostoul |
| Fleets, vehicles, drivers | Ostoul |
| Device registry + Traccar mapping | Ostoul |
| Positions / telemetry history | Ostoul |
| Trips, alerts, geofences | Ostoul |
| Protocol sessions | Traccar |
| Raw protocol buffers (short-lived) | Traccar |

## Multi-tenancy strategy

- Every domain entity includes `TenantID`.
- Request tenant resolved primarily from JWT; `X-Org-Id` / `?org=` override requires membership (403 otherwise).
- Repositories must filter by tenant on every query.
- Event envelopes always carry `tenantId`.
- No cross-tenant reads from **tenant** principals. Cross-tenant administration for Ostoul staff uses a separate platform operator domain ([ADR-0016](adr/0016-platform-operator-trust-boundary.md), [platform-control](features/platform-control.md)) — not tenant JWT or membership.

## Non-goals of early scaffolding (now addressed or deferred)

- ~~Full JWT/OIDC~~ → local JWT + OIDC JWKS RSA verifier when `OSTOUL_OIDC_ISSUER` is set (ADR-0006); Keycloak compose profile `oidc` (ADR-0009)
- ~~Production message broker~~ → Kafka (ADR-0005)
- OpenAPI route coverage tracked in [`api/implemented.md`](api/implemented.md); stubs/planned tagged in OpenAPI
- Running Traccar business rules inside Ostoul handlers
- ~~TimescaleDB~~ → ADR-0014 hypertable ([scale-500](features/scale-500.md))
- ~~True SSE/WS pub/sub~~ → Postgres LISTEN/NOTIFY (I15 / ADR-0012)
- SCIM `/scim/v2/Users` (implemented — I13)

## Documentation

Product and engineering docs: [README.md](README.md) (index). Shipped routes: [api/implemented.md](api/implemented.md). Forward priority: [competitive-implementation-plan.md](competitive-implementation-plan.md).
