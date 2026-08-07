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
| **Ingest HTTP** (Traccar webhook) | http://localhost:8083 |
| **Kafka UI** | http://localhost:8088 |
| **Traccar** | http://localhost:8082 |
| Kafka | `localhost:9092` (host) / `kafka:29092` (in-compose) |
| Postgres | `localhost:5432` |
| Metrics | ingest-http `:2113`, ingest `:2114`, worker `:2115` |


Also runs `ingest-http`, `ingest`, and `worker` against Kafka.

```bash
make compose-logs   # follow logs
make compose-down   # stop + remove volumes
```

For host-side Go processes instead of containers:

```bash
make compose-up     # or only infra if you trim compose
make run-api
# OSTOUL_EVENTBUS_DRIVER=kafka make run-ingest-http
# OSTOUL_EVENTBUS_DRIVER=kafka make run-ingest
# OSTOUL_EVENTBUS_DRIVER=kafka make run-worker
```

```mermaid
flowchart LR
  Traccar -->|webhook| IngestHTTP
  IngestHTTP -->|positions.raw| Kafka
  IngestHTTP -->|Bridge| Postgres
  IngestHTTP --> Outbox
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
make seed      # 50 vehicles + drivers + related demo data
# make seed-heavy  # 500 vehicles for load tests
```

Login: `dispatcher@atlas-transport.ma` / `password`

Then open the web UI (`http://localhost:3000` via compose, or `npm run dev` in `ostoul-web` with API on `:8080`). The UI auto-logs in and loads live data.

Live GPS (OsmAnd → Traccar): `make simulate` after seed, or `make simulate-heavy` after `make seed-heavy`.

500-device acceptance gate (after `compose-sim-heavy` is steady): `make load-acceptance`.

### Health

`GET http://localhost:8080/api/v1/health`  
`GET http://localhost:8083/health` (liveness) · `GET http://localhost:8083/ready` (Postgres + Kafka)

## Layout

See `docs/architecture.md`. Key packages: `cmd/{api,ingest,worker,migrate}`, `internal/*`, `docs/`, `migrations/`.

## Docs system

| Path | Purpose |
|------|---------|
| `docs/roadmap.md` | Multi-iteration product + eng roadmap (API + web) |
| `docs/go-live-plan.md` | Ordered production / pilot go-live checklist |
| `docs/architecture.md` | System overview |
| `docs/features/` | Feature registry |
| `docs/adr/` | ADRs 0001–0007 |
| `docs/events.md` | Event catalog |
| `docs/api/` | Endpoint contracts |
| `docs/openapi.yaml` | Full UI OpenAPI sketch |
| `docs/deploy.md` | Single-VPS production deploy runbook |
| `docs/go-live-plan.md` | Go-live checklist |
| `docs/go-live-feature-gaps.md` | Tier-aware ship gaps |

New feature: `.\scripts\new-feature.ps1 <name>`

## Make targets

| Target | What |
|--------|------|
| `make compose-up` | Full stack: UI, API, ingest, worker, Kafka, Kafka UI, Traccar, Postgres |
| `make compose-down` | Stop stack (+ volumes) |
| `make compose-logs` | Tail compose logs |
| `make run-api` | API process (host) |
| `make run-ingest` | Outbox → Kafka relay (host) |
| `make run-worker` | Domain consumers (host) |
| `make migrate` | Goose up |
| `make seed` | Demo fleet: 50 vehicles + drivers + related data |
| `make seed-heavy` | Demo fleet: 500 vehicles (load / pilot) |
| `make simulate` | OsmAnd → Traccar for seeded devices (pair with `seed`) |
| `make simulate-heavy` | Concurrent OsmAnd load (pair with `seed-heavy`) |
| `make test` | Unit tests |
| `make test-integration` | Needs Postgres |
| `make check-boundaries` | Traccar import guard |
