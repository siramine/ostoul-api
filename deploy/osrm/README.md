# OSRM Lua profiles (R6)

Custom extract profiles for heavy vehicles. Default production graph still uses image `/opt/car.lua` via `make osrm-build`.

| File | Target | Notes |
|------|--------|--------|
| `truck.lua` | `make osrm-build-truck` | HGV dimensions (height/width/length/weight) |
| `bus.lua` | `make osrm-build-bus` | Coach/bus dimensions |

Derived from OSRM `car.lua` v5.27.1 (`OSRM_IMG` in Makefile). After rebuild, keep `OSTOUL_OSRM_PROFILE=driving` unless your graph exposes another name.

See [osrm-extract-refresh.md](../../docs/ops/osrm-extract-refresh.md).
