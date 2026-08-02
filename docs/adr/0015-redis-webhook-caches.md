# ADR-0015: Hot-path caches (mapping, rules, fences) — not Redis yet

| Field | Value |
|-------|-------|
| **Status** | accepted |
| **Date** | 2026-08-02 |
| **Deciders** | Ostoul platform |

## Context

I7 removed Redis. At ~100 pos/s, repeated `device_mappings`, `alert_rules`, and active geofence list queries dominate worker/API DB time. Reintroducing Redis for pub/sub is unnecessary (LISTEN/NOTIFY covers SSE).

## Decision

Use **in-process TTL caches** (`internal/platform/ttlcache`):

- Device mapping cache (invalidate on Upsert)
- Alert rules + active geofences caches in workers (~2m TTL)
- Webhook audit sampling (`OSTOUL_TRACCAR_WEBHOOK_AUDIT_RATE`, default 1%)

Revisit Redis only for multi-replica shared cache or session needs with a dedicated ADR.

## Consequences

### Positive

- Zero new infra; large reduction in hot-path queries per replica

### Negative / trade-offs

- Cache not shared across replicas (TTL bounds staleness)
- Rule/fence updates may lag up to TTL
