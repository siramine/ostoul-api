# Feature: Hardware Catalogue Metadata Depth

| Field | Value |
|-------|-------|
| **Status** | implemented |
| **Owner** | platform |
| **Created** | 2026-08-10 |
| **Updated** | 2026-08-10 |
| **Related ADRs** | ADR-0003, ADR-0004 |

## Goal / problem statement

Installers and sales need SKU-level clarity on device models: structured capability flags, certifications, protocol notes, and compatibility rules — without inventing new telemetry or changing inventory/warranty/install workflows.

## Scope

### In scope

- Extend existing `device_models` (already exposed as `/device-models`) with:
  - Capability flags: CAN, fuel probe, camera, temperature, I/O, backup battery
  - Certifications (free text)
  - Protocol notes (free text)
  - Compatibility rules (JSON object)
- Keep legacy freeform `capabilities` / `firmwareCompat` strings
- Admin UI in ostoul-web for catalogue depth on Device Models
- Entitlement `hardware_catalog` (Professional+)
- Audit on create/update (existing `device_model.*` actions)
- Seed Atlas / Morocco demo: curated Traccar catalogue; fleet devices use **FMC130** (primary) and **FMB920** (secondary)

### Out of scope

- Inventory stock flows (O1), warranty/RMA (O2), install session semantics beyond linking model name/SKU
- Kafka / outbox / worker / Traccar protocol changes
- New event types
- Runtime enforcement of compatibility rules on assign/install (rules are documentary for now)

## Entitlement choice

**`hardware_catalog` (Professional+)** — not reused `hardware_stock`.

| Option | Why not / why |
|--------|----------------|
| Reuse `hardware_stock` | Stock is receive/reserve/assign/retire at sites; catalogue metadata is sales/installer SKU docs and is useful without inventory |
| **`hardware_catalog`** | Matches O6/O7/O8 “depth” entitlements; keeps Field Ops stock packaging independent of catalogue admin |

List/read of models (including depth fields) stays ungated so operators on any plan can see seeded/shared catalogue data. Writing depth fields requires `hardware_catalog` (`catalogDepth: true` on create/update). Basic name/manufacturer/protocol create/update remains available without the entitlement.

## Dependencies

- Domains: catalog `device_models`, billing entitlements
- Feature docs: [ota-real](ota-real.md), [hardware-sim-inventory](hardware-sim-inventory.md), [device-installation-workflow](device-installation-workflow.md)

## API changes

- Extend `GET/POST /api/v1/device-models` and `PATCH /api/v1/device-models/{id}` DTOs with depth fields
- Write body flag `catalogDepth: true` applies capability/cert/notes/rules and requires entitlement `hardware_catalog`
- Without `catalogDepth`, PATCH preserves existing depth columns (basic fields still update)
- Auth: Admin/Dispatcher write (existing `withWrite`); Viewer list

## Database changes

- `device_models`: `cap_can`, `cap_fuel_probe`, `cap_camera`, `cap_temp`, `cap_io`, `cap_backup_battery`, `certifications`, `protocol_notes`, `compatibility_rules` (JSONB)
- Migration `000055_hardware_catalogue_metadata.sql`

## Event changes

- None

## UI changes

- ostoul-web Integrations → Device Models: deepen create/edit FormSpecs (capability selects, certifications, protocol notes, compatibility JSON)
- Entitlement gate on depth writes (`hardware_catalog`); list columns show capability summary
- Billing label for `hardware_catalog` (en/fr/ar)

## Edge cases

- Cross-tenant model IDs → 404 (existing)
- Depth write without entitlement → 403 plan / entitlement error
- Invalid `compatibilityRules` JSON → 400
- Do not alter `hardware_stock_*` or install session tables

## Rollout plan

- Entitlement `hardware_catalog`; goose migration; no worker changes

## Seed catalogue (Traccar)

Fleet devices, OTA campaigns, and hardware stock use **FMC130** (majority) and **FMB920** (light/coastal minority). Legacy `OST-T400` / `OST-T200` rows are removed on re-seed.

Additional catalogue rows are **hand-picked** from [Traccar supported devices](https://www.traccar.org/devices) with exact `traccarProtocol` + `traccarPort` in `compatibility_rules`. Capability flags are conservative (accessories may be required). We intentionally do **not** import the full 1000+ SKU list or Traccar “clones” rows.

| Seed ID | Device | Protocol | Port | Role |
|---------|--------|----------|------|------|
| `seed_dm_fmc130` | Teltonika FMC130 | teltonika | 5027 | Primary fleet |
| `seed_dm_fmb920` | Teltonika FMB920 | teltonika | 5027 | Secondary fleet |
| `seed_dm_osmand` | Traccar Client | osmand | 5055 | Simulate / app |
| `seed_dm_fmb125` | Teltonika FMB125 | teltonika | 5027 | Catalogue |
| `seed_dm_fmb140` | Teltonika FMB140 | teltonika | 5027 | Catalogue |
| `seed_dm_gt06n` | Concox GT06N | gt06 | 5023 | Catalogue |
| `seed_dm_jmvl03` | Jimi JM-VL03 | gt06 | 5023 | Catalogue |
| `seed_dm_gps103` | Coban GPS-103 | gps103 | 5001 | Catalogue |
| `seed_dm_st901` | Sinotrack ST-901 | h02 | 5013 | Catalogue |
| `seed_dm_gl300` | Queclink GL300 | gl200 | 5004 | Catalogue |
| `seed_dm_vl502` | Jimi IoT VL502 | jt808 | 5015 | Catalogue |

Ports chosen are within the local compose publish range `5000-5150` (Freematics `5170` intentionally omitted). No Traccar config, ingest, or event-bus changes accompany this seed.

## Open questions

- None for MVP
