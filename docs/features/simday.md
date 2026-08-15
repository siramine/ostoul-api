# Feature: Simday (full-ops external simulation)

| Field | Value |
|-------|-------|
| **Status** | implemented |
| **Owner** | platform |
| **Created** | 2026-08-15 |
| **Updated** | 2026-08-15 |

## Goal

Drive Ostoul like a real fleet day from **outside** the API process: wipe demo data, seed world fixtures, emit OsmAnd → Traccar telemetry, and perform dispatcher/driver actions over HTTP so UI/UX, misses, alerts, and errors can be observed live.

## Hard rules

1. Runtime never writes domain state via DB or domain services — only OsmAnd→Traccar and HTTP as seeded users.
2. Every `make simday` starts with wipe + world seed.
3. World seed may insert registry/catalog only (vehicles, geofences, waste routes, school registry, cold channels, FS presets, OOS DVIR). No frozen in-progress jobs/runs.

## Entry points

| Command | Role |
|---------|------|
| `make simday` | Wipe → seed → Traccar map → telemetry + HTTP packs |
| `make simday-waste` | Packs `waste,chaos` only |
| `make seed` | Wipe + world seed only (browse UI without a live day) |
| `make simulate` | Telemetry-only against existing seed (load path) |

## Env

| Var | Default | Notes |
|-----|---------|-------|
| `OSTOUL_API_URL` | `http://localhost:8080` | HTTP actor base |
| `OSTOUL_SIMDAY_PACKS` | `all` | `dispatch,waste,cold,school,chaos` |
| `OSTOUL_SIMDAY_DURATION` | `25m` | Wall clock after packs (telemetry keeps running) |
| `OSTOUL_SIM_OSMAND_URL` | `http://localhost:5055` | Traccar OsmAnd |
| `OSTOUL_SIM_OSRM_URL` / `OSTOUL_OSRM_URL` | empty | Road-follow when set |
| `OSTOUL_SIM_INTERVAL` | `5s` | Position tick |

## Packs

| Pack | What happens | Watch in UI |
|------|----------------|-------------|
| **chaos** | Assign → 409 on OOS DVIR; short SLA FS job; offline vehicle | Gates, Exceptions, SLA report |
| **dispatch** | Create/assign/start job; mission to stops; POD; tracking link | Jobs, Map, tracking page |
| **waste** | Generate runs; dwell/confirm; skip + incomplete → misses | Waste Today’s runs, Misses, reports |
| **cold** | Reefer job + forced excursion attrs | Cold-chain live, Alerts |
| **school** | Materialize run; arrive/board/SOS | School Today’s runs |

## Prerequisites

```text
make compose-up   # api, ingest-http, worker, traccar, postgres
# optional: make osrm-up
make simday
```

Login (web): `dispatcher@atlas-transport.ma` / `password`

## Code layout

- `internal/simfixture` — wipe + world seed + Traccar sync
- `internal/simday` — HTTP client + packs
- `internal/simday/telemetry` — OsmAnd engine (mission-aware)
- `cmd/simday`, `cmd/seed`, `cmd/simulate`
