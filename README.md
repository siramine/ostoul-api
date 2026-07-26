# Ostoul API

Commercial fleet telematics backend. **Ostoul owns** the product API, multi-tenancy, business logic, analytics, alerts, trips, maintenance, billing, and integrations.

**Traccar** is used only as an ingestion/protocol engine. Integration is confined to `internal/traccar`.

## Local stack

```bash
cp .env.example .env
make compose-up
```

Starts the full local stack (build + run):

| Service | URL / port |
|---------|------------|
| **Web UI** | http://localhost:3000 |
| **API** | http://localhost:8080 |
| **Kafka UI** | http://localhost:8088 |
| **Traccar** | http://localhost:8082 |
| Kafka | `localhost:9092` (host) / `kafka:29092` (in-compose) |
| Postgres | `localhost:5432` |
| Redis | `localhost:6379` |

Also runs `ingest` and `worker` against Kafka.

```bash
make compose-logs   # follow logs
make compose-down   # stop + remove volumes
```

For host-side Go processes instead of containers:

```bash
make compose-up     # or only infra if you trim compose
make run-api
# OSTOUL_EVENTBUS_DRIVER=kafka make run-ingest
# OSTOUL_EVENTBUS_DRIVER=kafka make run-worker
```

```mermaid
flowchart LR
  Traccar -->|webhook| API
  API --> Postgres
  API --> Outbox
  Ingest --> Kafka
  Outbox --> Ingest
  Kafka --> Worker
```

### Auth

```bash
curl -s -X POST localhost:8080/api/v1/auth/login \
  -H 'content-type: application/json' \
  -d '{"email":"dispatcher@atlas-transport.ma","password":"password"}'
```

Seed user is created by migration `000004_seed.sql`.

### Demo fleet data

```bash
make migrate   # if needed
make seed      # fleets, vehicles, devices, positions, alerts, trips, geofences
```

Login: `dispatcher@atlas-transport.ma` / `password`

Then open the web UI (`http://localhost:3000` via compose, or `npm run dev` in `ostoul-web` with API on `:8080`). The UI auto-logs in and loads live data.

### Health

`GET http://localhost:8080/api/v1/health`

## Layout

See `docs/architecture.md`. Key packages: `cmd/{api,ingest,worker,migrate}`, `internal/*`, `docs/`, `migrations/`.

## Docs system

| Path | Purpose |
|------|---------|
| `docs/roadmap.md` | Multi-iteration product + eng roadmap (API + web) |
| `docs/architecture.md` | System overview |
| `docs/features/` | Feature registry |
| `docs/adr/` | ADRs 0001–0007 |
| `docs/events.md` | Event catalog |
| `docs/api/` | Endpoint contracts |
| `docs/openapi.yaml` | Full UI OpenAPI sketch |

New feature: `.\scripts\new-feature.ps1 <name>`

## Make targets

| Target | What |
|--------|------|
| `make compose-up` | Full stack: UI, API, ingest, worker, Kafka, Kafka UI, Traccar, Postgres, Redis |
| `make compose-down` | Stop stack (+ volumes) |
| `make compose-logs` | Tail compose logs |
| `make run-api` | API process (host) |
| `make run-ingest` | Outbox → Kafka relay (host) |
| `make run-worker` | Domain consumers (host) |
| `make migrate` | Goose up |
| `make seed` | Insert demo fleet data for UI testing |
| `make test` | Unit tests |
| `make test-integration` | Needs Postgres |
| `make check-boundaries` | Traccar import guard |
