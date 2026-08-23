# Data Models

Domain models are owned by Ostoul packages under `internal/`. Postgres is the system of record (`OSTOUL_STORE=postgres` by default). The in-memory store remains for tests and scaffolding only.

| Doc | Domain |
|-----|--------|
| [tenant.md](tenant.md) | Tenants / orgs |
| [platform-operator.md](platform-operator.md) | Platform operators / control-plane audit |
| [device.md](device.md) | Devices + Traccar mapping |
| [telemetry.md](telemetry.md) | Positions |
| [vehicle.md](vehicle.md) | Vehicles / fleets |
| [trip.md](trip.md) | Trips |
| [alert.md](alert.md) | Alerts |
| [job.md](job.md) | Dispatch jobs / stops / POD |
| [school.md](school.md) | School transport (runs, students, guardians) |
| [billing.md](billing.md) | Subscriptions / entitlements |
| [branch.md](branch.md) | Branches / depots |
| [rental.md](rental.md) | Vehicle rental agreements |
| [cold-chain.md](cold-chain.md) | Cold-chain channels / excursions / profiles |
| [waste.md](waste.md) | Waste contracts / routes / runs |
| [installation.md](installation.md) | Device install sessions / checklists |
| [immobilize.md](immobilize.md) | Remote immobilization requests |

## Rules

1. Canonical IDs are Ostoul IDs (`veh_…`, `dev_…`).
2. Traccar IDs exist only as mapping fields / adapter concerns.
3. All rows carry `tenant_id`.
4. Prefer ISO-8601 timestamps in UTC at API boundaries.
