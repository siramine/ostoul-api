# Feature Workflow

Every product capability starts as a document in `docs/features/`.

**Planned multi-epic tracks:** [ops-crud-commercial-expansion.md](../ops-crud-commercial-expansion.md) (O1–O11 done — **Event changes: None**; O12 optional registry), [o12-verticals-implementation-plan.md](../o12-verticals-implementation-plan.md) (full rental + school, **includes events**; school driver/parent mobile APIs), [o13-verticals-implementation-plan.md](../o13-verticals-implementation-plan.md) (cold-chain, construction, waste, field-service — **planned**), [osrm-integration-plan.md](../osrm-integration-plan.md) (OSRM road ETAs/paths — **R4 done**), [commercial-expansion-plan.md](../commercial-expansion-plan.md), **[mobile four apps](../mobile-four-apps-implementation-plan.md)** (Fleet Manager · Driver · Guardian · Installer — **approved 2026-08-18**).

**O12 feature docs (F0):** [vehicle-rental.md](vehicle-rental.md), [school-transport.md](school-transport.md), [remote-immobilization.md](remote-immobilization.md), [school-mobile-apps.md](school-mobile-apps.md).

**O13 feature docs (F0 done; cold-chain CC0–CC4 done; construction CX1–CX3 done; field-service FS1–FS3 done; waste WM1–WM4 done):** [cold-chain.md](cold-chain.md), [construction-equipment.md](construction-equipment.md), [waste-municipal.md](waste-municipal.md), [field-service.md](field-service.md) — see [O13 plan](../o13-verticals-implementation-plan.md).

**OSRM (R0–R6 + R3b — persist matched trip geometry on finalize):** [osrm-routing.md](osrm-routing.md) — see [OSRM integration plan](../osrm-integration-plan.md) (keep OSRM, no Valhalla).

**IPC:** [session-refresh-web.md](session-refresh-web.md) (W1), [mfa-totp.md](mfa-totp.md) (W2), [driver-safety-scoring.md](driver-safety-scoring.md) (W4), [compliance-filing-workflow.md](compliance-filing-workflow.md) (W5), [fleet-reliability.md](fleet-reliability.md) (W6), [fuel-probes.md](fuel-probes.md) (W7), [alert-rules-webpush.md](alert-rules-webpush.md) (W8), [ops-pwa.md](ops-pwa.md) (W9), [billing-trials.md](billing-trials.md) (W10), [otel-tracing.md](otel-tracing.md) (W11).

**Local full-ops simulation:** [simday.md](simday.md) — wipe+seed+Traccar+HTTP packs (`make simday`).

## Lifecycle statuses

| Status | Meaning |
|--------|---------|
| `idea` | Rough need captured |
| `draft` | Spec written, not reviewed |
| `approved` | Ready for implementation |
| `in_progress` | Actively coding |
| `implemented` | Code complete, not fully verified |
| `tested` | Automated/manual checks done |
| `released` | In production |
| `deprecated` | Scheduled for removal / replaced |

## Steps

1. Copy [`templates/FEATURE.md`](templates/FEATURE.md) to `features/<kebab-name>.md`
2. Fill problem, scope, dependencies, API/DB/events/UI impacts
3. Open PR with **docs only** when the change is large — or include the feature doc in the implementation PR
4. Update status as work progresses
5. Link related ADRs under `docs/adr/`
6. On release, set status `released` and note version/date

## Naming

- File: `docs/features/live-map-positions.md`
- Title: human readable (`Live Map Positions`)
- Keep one primary feature per file; split when scope balloons

## Definition of done (scaffolding bar)

- [ ] Feature doc status ≥ `implemented`
- [ ] Domain interfaces updated
- [ ] API contract noted in `docs/api/` or OpenAPI
- [ ] Events catalog updated if needed
- [ ] Data model notes updated if needed
- [ ] No Traccar imports outside `internal/traccar`
