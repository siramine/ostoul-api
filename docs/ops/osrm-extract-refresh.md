# OSRM Morocco extract refresh

**Audience:** ops / staging  
**Related:** [deploy.md](../deploy.md) §2.5, [osrm-integration-plan.md](../osrm-integration-plan.md) R6, `make osrm-build` / `osrm-up`

Refresh the Geofabrik Morocco PBF, rebuild the MLD graph, and swap the volume with minimal API downtime. Empty `OSTOUL_OSRM_URL` remains the instant rollback (haversine / straight-line; no crash).

## When to refresh

- Monthly, or after major OSM edits that affect demos (new dual carriageways, closures tagged in OSM)
- After changing Lua profile (`car` → `truck` / `bus` via `make osrm-build-truck` / `osrm-build-bus`)

ETAs are **free-flow OSM** only — a fresher extract does not add live traffic.

## Prerequisites

- Docker with enough disk (Morocco extract + `.osrm*` ≈ multi-GB)
- Host path used by compose: `data/osm/` (or the volume mounted into the `osrm` service)
- Current stem in Makefile / compose, e.g. `OSRM_STEM=morocco-260813` → files `morocco-260813.osm.pbf` and `morocco-260813.osrm*`

## Steps

### 1. Download a new Geofabrik extract

```bash
# Pick a dated stem (YYMMDD) so old graphs can be kept until cutover
export OSRM_STEM=morocco-$(date -u +%y%m%d)   # e.g. morocco-260814
mkdir -p data/osm
curl -L -o "data/osm/${OSRM_STEM}.osm.pbf" \
  https://download.geofabrik.de/africa/morocco-latest.osm.pbf
```

On Windows (PowerShell), set `$env:OSRM_STEM = "morocco-260814"` and download with `Invoke-WebRequest` or curl into `data\osm\`.

### 2. Build the graph (slow)

Default car profile:

```bash
make osrm-build OSRM_STEM=$OSRM_STEM
```

Heavy vehicle / bus (custom Lua under `deploy/osrm/`):

```bash
make osrm-build-truck OSRM_STEM=$OSRM_STEM
# or: make osrm-build-bus OSRM_STEM=$OSRM_STEM
```

Expect 10–30+ minutes. Artifacts: `data/osm/${OSRM_STEM}.osrm*`.

### 3. Point compose at the new stem

Update the `osrm` service data file / command in `deploy/docker/docker-compose.yml` (or env override) so `osrm-routed` loads `/data/${OSRM_STEM}.osrm`, matching `OSRM_STEM` used at build time.

Keep the previous stem’s files on disk until the new router is healthy.

### 4. Swap the running router

```bash
# Start / recreate OSRM with the new graph
make osrm-down
make osrm-up OSRM_STEM=$OSRM_STEM   # if your compose reads the stem; else edit compose then osrm-up

# Soft health (API stays up even if OSRM is cold)
curl -sS http://localhost:8080/ready | jq .routing
```

API/worker use `OSTOUL_OSRM_URL` (compose: `http://osrm:5000`, host: `http://localhost:50000`). Profile segment: `OSTOUL_OSRM_PROFILE` (default `driving`) — must match what the graph exposes (custom truck/bus Lua still typically serves as `driving`).

### 5. Verify

1. `GET /ready` → `routing.configured=true`, `routing.healthy=true` once warm  
2. `GET /api/v1/jobs/{id}/route` on a Casa↔Rabat job → non-empty `geometry`, `source=osrm`  
3. Kill OSRM or unset URL → UI/ETA still works (fallback)

### 6. Cleanup

After 24–48h of healthy routing, delete the previous stem’s `.osm.pbf` / `.osrm*` to reclaim disk. Keep one prior stem if you need a fast rollback.

## Rollback

1. Point compose back at the previous `OSRM_STEM` and `make osrm-up`, **or**
2. Unset `OSTOUL_OSRM_URL` on API/worker → instant haversine / no polyline (no redeploy of extract)

## Notes

- Browser never talks to OSRM (D9); only ostoul-api / worker / simulate  
- Multi-country extracts (MA+ES/PT) are out of this runbook — see plan §14  
- `OSTOUL_OSRM_PROFILE` selects the URL profile name; rebuilding with `truck.lua` / `bus.lua` changes the **graph**, not a runtime multi-profile switch on one process  
