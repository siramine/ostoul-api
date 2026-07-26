# Data Models

Domain models are owned by Ostoul packages under `internal/`. Postgres is the system of record (`OSTOUL_STORE=postgres` by default). The in-memory store remains for tests and scaffolding only.

| Doc | Domain |
|-----|--------|
| [tenant.md](tenant.md) | Tenants / orgs |
| [device.md](device.md) | Devices + Traccar mapping |
| [telemetry.md](telemetry.md) | Positions |
| [vehicle.md](vehicle.md) | Vehicles / fleets |
| [trip.md](trip.md) | Trips |
| [alert.md](alert.md) | Alerts |

## Rules

1. Canonical IDs are Ostoul IDs (`veh_…`, `dev_…`).
2. Traccar IDs exist only as mapping fields / adapter concerns.
3. All rows carry `tenant_id`.
4. Prefer ISO-8601 timestamps in UTC at API boundaries.
