# Feature: Cold-chain monitoring

| Field | Value |
|-------|-------|
| **Status** | approved — **CC0–CC4 implemented** (compliance + calibrations) |
| **Owner** | platform |
| **Created** | 2026-08-13 |
| **Updated** | 2026-08-14 |
| **Parent plan** | [o13-verticals-implementation-plan.md](../o13-verticals-implementation-plan.md) |

**Locked defaults (parent plan):** D1 samples from `positions.attributes`; D2 `cold_chain` Pro+; D6 ≤4 channels; D7 excursion after continuous out-of-range (default 5m); hardware honesty via `cap_temp` (no invented temps). Humidity opportunistic from attrs when present — **no** `cap_humidity` column in F0 (`cap_temp` remains catalogue honesty).

## Goal / problem statement

Refrigerated fleets need multi-probe temperature (humidity when present), thresholds, excursion + door-open alerts, graphs, and compliance export — as a sellable Professional+ vertical.

## Scope

### In scope

- Shared sensor registry (CC0) then `internal/coldchain` under `/api/v1/cold-chain/…`
- Entitlement `cold_chain` (Professional+)
- Channels, thresholds, excursions, live + series, calibrations, optional job shipment profiles, compliance export (CC4)
- Alerts: `temp_excursion`, `humidity_excursion`, `door_open_while_cooling`, `sensor_disconnected`, `calibration_due`
- Web nav **Cold-chain**

### Out of scope

- Inventing temperature without position attrs
- Video / ADAS, route optimization
- Dedicated samples hypertable until volume forces it (D1)
- PDF compliance artifact (CSV + JSON shipped; PDF deferred like other vertical reports)

## Waves

| Wave | Scope | Next |
|------|-------|------|
| **CC0** | Shared attr → VCS temp/humidity/door + series helper | → CC1 (**done**) |
| **CC1** | Channels, thresholds, excursion worker, alerts, live panel | → CC2 (**done**) |
| **CC2** | Graphs, door correlation, excursion timeline | → CC3 (**done**) |
| **CC3** | Job / shipment profile link | → CC4 (**done**) |
| **CC4** | Compliance export + calibration register | → polish / CX1 or FS1 |

**CC0 shipped:** `internal/telemetry` extractors + `BucketFloatSamples`; mig `000079`; VCS dual-write; `GET /cold-chain/live` + `/cold-chain/series`; `SensorSilent` helper (alert wiring in CC1).

**CC1 shipped:** mig `000080` channels/thresholds/excursions; CRUD APIs; `coldchain-eval` worker on `position.received`; events + alerts; web Live probes panel.

**CC2 shipped:** series response `doorIntervals` + overlapping excursions + threshold bands; door alert requires temp sample + `tempC` on event; web series chart with door/excursion overlays; Excursions timeline view.

**CC3 shipped:** mig `000081` `coldchain_shipment_profiles`; `GET/POST /cold-chain/shipment-profiles`; `POST /jobs/{id}/cold-chain-profile`; `GET /jobs/{id}/cold-chain` strip; job detail attach UI.

**CC4 shipped:** mig `000082` calibrations + compliance export audit tables; `GET/POST/PATCH /cold-chain/calibrations`; certificate download; `GET /cold-chain/reports/compliance` (JSON + CSV); `coldchain.calibration_due` + hourly due ticker; web Calibrations + Compliance export screens.

## Attribute aliases (CC0)

| Channel | Aliases (first match wins) | Notes |
|---------|----------------------------|-------|
| `temp_c` | `temp`, `temperature`, `tempC`, `temp_c`, Teltonika-style io when configured | Clamp plausible °C; multi-probe via channel config |
| `humidity_pct` | `humidity`, `hum`, `humidity_pct` | Clamp `[0,100]`; optional |
| `door_open` | `door`, `doorOpen`, `io_door` | Bool / 0\|1 |

`cap_temp` on `device_models` is catalogue honesty only — do not invent readings when attrs absent.

## Dependencies

- W6/W7 VCS attr pattern, alerts worker, geofences (none required for MVP), jobs (CC3), storage (calibration certs), billing `cold_chain`

## API changes (sketch)

See parent plan §4.3. Gate: `requireColdChain` / entitlement `cold_chain`.

## Database / events / UI

See parent plan §4.1, §4.4–4.5.

## Exit

- [x] Live °C when attrs present; empty when not
- [x] Threshold + duration → alert + excursion
- [x] Series chart; starter 403; tenant isolation
- [x] Door-open windows overlay on series; excursion timeline
- [x] Shipment profile attach to job; job strip shows setpoints + window excursions
- [x] Calibration register + due alert/event
- [x] Compliance CSV/JSON export (excursions + calibrations)
