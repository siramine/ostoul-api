# Feature: Field service / last-mile

| Field | Value |
|-------|-------|
| **Status** | approved |
| **Owner** | platform |
| **Created** | 2026-08-13 |
| **Updated** | 2026-08-13 |
| **Parent plan** | [o13-verticals-implementation-plan.md](../o13-verticals-implementation-plan.md) |

**Locked defaults:** D5 `field_service` Pro+ gates vertical APIs/UI; core `/jobs*` stay on `dispatch`; D10 customer surface = tracking links + branding (no native customer app); **do not fork the job engine**.

## Goal / problem statement

Field-service and last-mile operators need industry presets, SLA clocks, branded customer ETA, and proof packs — packaged as a vertical SKU on existing dispatch, not a second job system.

## Scope

### In scope

- `internal/fieldservice` under `/api/v1/field-service/…`
- Entitlement `field_service` (Professional+)
- Presets, `field_service_job_ext` (SLA / windows / customer ref), board, proof pack, optional SLA report
- Compose existing jobs, POD, tracking links, branches, org branding, dispatch templates
- Web nav **Field service** (deep-link to Job detail)

### Out of scope

- New job status machine or duplicate job CRUD
- Native customer / driver apps (ops PWA OK for FS4)
- Route optimization solvers

## Waves

| Wave | Scope | Next |
|------|-------|------|
| **FS1** | Presets + job_ext + board | → FS2 |
| **FS2** | Branded tracking defaults + proof pack | → FS3 or sell |
| **FS3** | SLA clocks + breach alerts + report | → polish |
| **FS4** | Offline POD via ops PWA | only if field gap |

**Do not** start FS1 until F0 is done.

## Dependencies

- `dispatch`, `dispatch_ops`, `tracking_links`, POD, optional `branches` / `org_branding`, billing `field_service`

## API / DB / events / UI

See parent plan §7. Gate: entitlement `field_service` on `/field-service/*` only.

## Exit (MVP = FS1+FS2)

- Job from preset with SLA/window; board filters; proof pack; starter 403 on vertical routes; core jobs still work with `dispatch` alone
