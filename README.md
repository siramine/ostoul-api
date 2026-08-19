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
| **Traccar** | http://localhost:8082 |
| Kafka | `localhost:9092` (host) / `kafka:29092` (in-compose) |
| Postgres | `localhost:5432` |
| Metrics | ingest-http `:2113`, ingest `:2114`, worker `:2115` |

Optional Kafka UI (profile `kafka-ui`): http://localhost:8088

```bash
docker compose -f deploy/docker/docker-compose.yml --profile kafka-ui up -d kafka-ui
```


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

Migration seed logins (password `password`) are **purged** by `000040_purge_dev_seed_logins.sql`.
Production / staging must not rely on them.

**Local demo** (after migrate):

```bash
make seed
curl -s -X POST localhost:8080/api/v1/auth/login \
  -H 'content-type: application/json' \
  -d '{"email":"dispatcher@atlas-transport.ma","password":"password"}'
```

**First Admin (prod / staging)** — never use seed passwords:

```bash
make migrate
make bootstrap ARGS='-tenant-name "Pilot Co" -email admin@pilot.ma -name "Ada Admin" -password "choose-a-long-secret"'
```

See [docs/deploy.md](docs/deploy.md) (Bootstrap first admin) and go-live plan §3 / §10.

### Demo fleet data

```bash
make migrate   # if needed (includes purge of migration seed logins)
make seed      # recreates atlas demo users + 50 vehicles (local/dev only)
# make seed-heavy  # 500 vehicles for load tests
```

Login (local after `make seed`): `dispatcher@atlas-transport.ma` / `password`

Then open the web UI (`http://localhost:3000` via compose, or `npm run dev` in `ostoul-web` with API on `:8080`). The UI auto-logs in and loads live data.

Live GPS (OsmAnd → Traccar): `make simulate` after seed, or `make simulate-heavy` after `make seed-heavy`.

500-device acceptance gate (after `compose-sim-heavy` is steady): `make load-acceptance`.

### Health

`GET http://localhost:8080/api/v1/health` (liveness)  
`GET http://localhost:8080/ready` (API readiness — Postgres ping)  
`GET http://localhost:8083/health` (ingest-http liveness) · `GET http://localhost:8083/ready` (Postgres + Kafka)  
`GET http://localhost:2112/metrics` (API Prometheus; private scrape port)

## Layout

See `docs/architecture.md`. Key packages: `cmd/{api,ingest,worker,migrate}`, `internal/*`, `docs/`, `migrations/`.

## Docs

**Start here:** [docs/README.md](docs/README.md) — sources of truth, how docs relate, retired files.  
**Agents:** [AGENTS.md](AGENTS.md) — quick rules and doc pointers.

Quick links:

| Path | Purpose |
|------|---------|
| [docs/competitive-implementation-plan.md](docs/competitive-implementation-plan.md) | Forward competitive roadmap (waves, COMP-* backlog) |
| [docs/roadmap.md](docs/roadmap.md) | Iteration backlog (API + web) |
| [docs/api/implemented.md](docs/api/implemented.md) | Shipped routes |
| [docs/go-live-plan.md](docs/go-live-plan.md) | Production / pilot go-live checklist |
| [docs/go-live-feature-gaps.md](docs/go-live-feature-gaps.md) | Tier-aware launch blockers |
| [docs/architecture.md](docs/architecture.md) | System overview |
| [docs/features/](docs/features/) | Per-feature specs |
| [docs/openapi.yaml](docs/openapi.yaml) | OpenAPI contract |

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
| `make migrate` | Goose up (includes purge of migration seed logins) |
| `make seed` | Demo fleet + atlas demo logins (local/dev only) |
| `make seed-heavy` | Demo fleet: 500 vehicles (load / pilot) |
| `make bootstrap` | First tenant Admin (`ARGS='-tenant-name … -email … -password …'`) |
| `make purge-dev-seed` | One-shot seed-login purge (same as mig 000040) |
| `make simulate` | OsmAnd → Traccar for seeded devices (pair with `seed`) |
| `make simulate-heavy` | Concurrent OsmAnd load (pair with `seed-heavy`) |
| `make test` | Unit tests |
| `make test-integration` | Needs Postgres |
| `make check-boundaries` | Traccar import guard |
