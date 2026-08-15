# Feature: Field service / last-mile

| Field | Value |
|-------|-------|
| **Status** | FS1–FS3 implemented — sellable SKU with SLA clocks |
| **Owner** | platform |
| **Created** | 2026-08-13 |
| **Updated** | 2026-08-15 |
| **Parent plan** | [o13-verticals-implementation-plan.md](../o13-verticals-implementation-plan.md) |

**Locked defaults:** D5 `field_service` Pro+ gates vertical APIs/UI; core `/jobs*` stay on `dispatch`; D10 customer surface = tracking links + branding (no native customer app); **do not fork the job engine**.

## Goal / problem statement

Field-service and last-mile operators need industry presets, SLA clocks, branded customer ETA, and proof packs — packaged as a vertical SKU on existing dispatch, not a second job system.

## Scope

### In scope

- `internal/fieldservice` under `/api/v1/field-service/…`
- Entitlement `field_service` (Professional+)
- Presets, `field_service_job_ext` (SLA / windows / customer ref), board, proof pack, SLA report
- Compose existing jobs, POD, tracking links, branches, org branding, dispatch templates
- Web nav **Field service** (deep-link to Job detail)

### Out of scope

- New job status machine or duplicate job CRUD
- Native customer / driver apps (ops PWA OK for FS4)
- Route optimization solvers

## Waves

| Wave | Scope | Next |
|------|-------|------|
| **FS1** | Presets + job_ext + board | **done** → FS2 |
| **FS2** | Branded tracking defaults + proof pack | **done** → FS3 |
| **FS3** | SLA clocks + breach alerts + report | **done** → polish / FS4 if needed |
| **FS4** | Offline POD via ops PWA | only if field gap |

**Do not** start FS1 until F0 is done.

## Dependencies

- `dispatch`, `dispatch_ops`, `tracking_links`, POD, optional `branches` / `org_branding`, billing `field_service`

## API / DB / events / UI

See parent plan §7. Gate: entitlement `field_service` on `/field-service/*` only.

**FS1 shipped:** migration `000089_field_service_fs1.sql` (`field_service_presets`, `field_service_job_ext`); APIs presets CRUD, `POST /field-service/jobs` (creates core job + ext), `GET /field-service/board`; event `fieldservice.job_created`; web Presets + Board; starter → 403.

**FS2 shipped:** branded public tracking (`PublicView.branding` + `GET /public/track/{token}/logo` from org logo/header/footer); `POST /field-service/jobs/{id}/tracking-link` (customer defaults); `GET /field-service/jobs/{id}/proof-pack` (ZIP with summary.json/pdf + POD photos/signatures; `format=pdf`); board filters `status`/`priority` + `hasPod`; web Proof packs + board polish.

**FS3 shipped:** migration `000090_field_service_fs3.sql` (`field_service_sla_events`); `fieldservice-sla` worker (breach once on open jobs past `sla_due_at`; rescue on complete); events `fieldservice.sla_breached` / `fieldservice.sla_rescued` + alert `fieldservice_sla_breached`; `GET /field-service/reports/sla?from=&to=`; board uses durable breach/rescue; web SLA report nav. No offline POD (FS4).

## Exit (MVP = FS1+FS2; FS3 = SLA depth)

- Job from preset with SLA/window; board filters; proof pack; starter 403 on vertical routes; core jobs still work with `dispatch` alone
- ✅ MVP exit met — ✅ FS3 SLA clocks + report shipped
