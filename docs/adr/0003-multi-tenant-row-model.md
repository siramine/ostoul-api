# ADR-0003: Multi-tenant row model

| Field | Value |
|-------|-------|
| **Status** | accepted |
| **Date** | 2026-07-26 |
| **Deciders** | Ostoul platform |

## Context

Ostoul is multi-tenant SaaS. We need isolation without exploding operational complexity early.

## Decision

Use a **shared database, shared schema, row-level tenant_id** model for v1. Every query filters by tenant. Schema-per-tenant and DB-per-tenant remain future options if compliance requires them.

## Consequences

### Positive

- Simple ops and migrations
- Fast feature velocity

### Negative / trade-offs

- Bug risk of missing tenant filters (mitigate with review + helpers)
- Noisy-neighbor concerns later

## Alternatives considered

- Schema-per-tenant — heavier migrations
- Database-per-tenant — ops heavy for early stage
