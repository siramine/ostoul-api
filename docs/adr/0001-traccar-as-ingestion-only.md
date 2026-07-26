# ADR-0001: Traccar as ingestion-only engine

| Field | Value |
|-------|-------|
| **Status** | accepted |
| **Date** | 2026-07-26 |
| **Deciders** | Ostoul platform |

## Context

We need broad device protocol support without rebuilding protocol stacks. Traccar already solves protocols and connections well, but using Traccar as the product would block multi-tenant SaaS features, custom UX, and business logic ownership.

## Decision

Traccar is an **infrastructure component** only. Ostoul owns the API, UI, tenancy, and all business domains. Integration is confined to `internal/traccar` which normalizes events into Ostoul telemetry and the event bus.

## Consequences

### Positive

- Faster protocol coverage
- Clear product ownership
- Swappable ingestion vendors later

### Negative / trade-offs

- Must maintain device ID mapping
- Operational burden of running Traccar beside Ostoul
- Webhook/bridge reliability becomes critical

## Alternatives considered

- Build custom protocol server — too slow for v1
- Use Traccar UI/API as product — rejects SaaS goals
