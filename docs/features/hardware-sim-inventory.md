# Feature: Hardware & SIM Stock

| Field | Value |
|-------|-------|
| **Status** | implemented |
| **Owner** | platform |
| **Created** | 2026-08-09 |
| **Updated** | 2026-08-09 |
| **Related ADRs** | ADR-0003, ADR-0004 |

## Goal / problem statement

Field ops need stock of **trackers and SIMs** (receive, reserve, assign, return, retire) so the commercial package can include hardware ops — distinct from future **client inventory** (parts/cargo on jobs).

Receiving a hardware **item** without `deviceId` **find-or-provisions** a telematics `devices` row (by IMEI) and links it, so assign only needs a vehicle.

## Scope

### In scope

- Hardware stock items (serial, IMEI, model/SKU) located at an existing **site**
- On item create without `deviceId`: require IMEI+serial+model; find existing device by IMEI or `devices.Provision` and link `deviceId` (counts toward device quota when provisioning)
- SIM stock (ICCID) at a site
- Status transitions: reserve → assign → return | retire
- Stock summary by site/status
- Optional explicit `deviceId` / vehicle on assign
- Entitlement `hardware_stock` (Professional+)
- Audit on mutations; tenant isolation

### Out of scope

- Client inventory / warehouses / job cargo (separate future feature)
- Dedicated warehouse CRUD (use **sites** instead)
- New Kafka / eventbus types
- Traccar ingest changes

## Dependencies

- Domains: sites, devices (optional Assign), tenants, billing
- Feature docs: device-installation-workflow

## API changes

- Base path: `/api/v1/hardware-stock`
- `GET/POST /hardware-stock/items`, `GET/PATCH .../{id}`, transitions `reserve|assign|return|retire`
- `GET/POST /hardware-stock/sims`, same transitions
- `GET /hardware-stock/summary`
- Filters: `status`, `siteId`

## Database changes

- Tables: `hardware_stock_items`, `hardware_stock_sims` (`site_id` → `sites`)
- Migration: `000045_hardware_stock.sql` (fresh); `000048_hardware_stock_from_inventory.sql` if an older 000045 created `inventory_*` warehouses

## Event changes

- None

## UI changes

- ostoul-web Integrations/Fleet → **Hardware stock**; FormSpec create item/SIM with **site** picker (not warehouse)

## Edge cases

- Cross-tenant IDs → 404
- Assign without deviceId requires item already linked to a device
- Retire is terminal
- Seed spare stock rows always include linked unassigned `seed_dev_stock_*` devices (mirrors receive find-or-provision)

## Rollout plan

- Entitlement `hardware_stock`; goose migration

## Open questions

- None for MVP
