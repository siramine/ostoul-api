# Architecture Decision Records

Use ADRs for irreversible or hard-to-change choices (tenancy model, event bus, Traccar boundary, auth protocol, storage engines).

1. Copy [`../templates/ADR.md`](../templates/ADR.md)
2. Name files `NNNN-short-title.md` (zero-padded)
3. Link from feature docs when relevant

## Index

| ADR | Title | Status |
|-----|-------|--------|
| [0001](0001-traccar-as-ingestion-only.md) | Traccar as ingestion-only engine | accepted |
| [0002](0002-event-driven-telemetry.md) | Event-driven telemetry fan-out | accepted |
| [0003](0003-multi-tenant-row-model.md) | Multi-tenant row model | accepted |
| [0004](0004-postgres-as-system-of-record.md) | Postgres as system of record | accepted |
| [0005](0005-kafka-event-bus.md) | Kafka event bus | accepted |
| [0006](0006-jwt-and-oidc-skeleton.md) | Local JWT and OIDC/JWKS skeleton | accepted |
| [0007](0007-transactional-outbox.md) | Transactional outbox | accepted |
| [0008](0008-position-history-storage.md) | Position history: Postgres for now | superseded (see 0014) |
| [0009](0009-keycloak-oidc-compose.md) | Keycloak in compose for local OIDC | accepted |
| [0010](0010-ota-traccar-custom-channel.md) | Traccar custom command as OTA channel | accepted |
| [0011](0011-stripe-billing.md) | Stripe Checkout + Customer Portal | accepted |
| [0012](0012-listen-notify-realtime.md) | Postgres LISTEN/NOTIFY for live SSE/WS | accepted |
| [0013](0013-kafka-positions-topic.md) | Kafka raw positions for async webhooks | accepted |
| [0014](0014-timescale-position-history.md) | TimescaleDB for position history | accepted |
| [0015](0015-redis-webhook-caches.md) | In-process hot-path caches (not Redis) | accepted |
| [0016](0016-platform-operator-trust-boundary.md) | Platform operator trust boundary (`ostoul-control`) | accepted |
