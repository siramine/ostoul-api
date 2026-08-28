# Feature Workflow

Every product capability starts as a document in `docs/features/`.

**Doc index (platform):** [README.md](../README.md) — which roadmap owns what. **Forward priority:** [competitive-implementation-plan.md](../competitive-implementation-plan.md).

**Planned multi-epic tracks:** [competitive-implementation-plan.md](../competitive-implementation-plan.md) (forward platform priority) · [ops-crud-commercial-expansion.md](../ops-crud-commercial-expansion.md) (O1–O11 done) · [o12-verticals-implementation-plan.md](../o12-verticals-implementation-plan.md) · [o13-verticals-implementation-plan.md](../o13-verticals-implementation-plan.md) · [osrm-integration-plan.md](../osrm-integration-plan.md) · [mobile-four-apps-implementation-plan.md](../mobile-four-apps-implementation-plan.md) · [telemetry-storage-optimization-plan.md](../telemetry-storage-optimization-plan.md) (S0–S7 storage)

**O12 feature docs (F0):** [vehicle-rental.md](vehicle-rental.md), [school-transport.md](school-transport.md), [remote-immobilization.md](remote-immobilization.md), [school-mobile-apps.md](school-mobile-apps.md).

**Mobile M0 push:** [mobile-push.md](mobile-push.md) — four-app `app_id`, FCM/APNs send, org `/auth/me/push-tokens`.

**Mobile M1 Driver API gaps:** [driver-day-sos.md](driver-day-sos.md) — `GET /drivers/me/day`, `POST /drivers/me/sos` + `driver_sos`, driver-scoped positions.

**O13 feature docs (F0 done; cold-chain CC0–CC4 done; construction CX1–CX3 done; field-service FS1–FS3 done; waste WM1–WM4 done):** [cold-chain.md](cold-chain.md), [construction-equipment.md](construction-equipment.md), [waste-municipal.md](waste-municipal.md), [field-service.md](field-service.md) — see [O13 plan](../o13-verticals-implementation-plan.md).

**OSRM (R0–R6 + R3b — persist matched trip geometry on finalize):** [osrm-routing.md](osrm-routing.md) — see [OSRM integration plan](../osrm-integration-plan.md) (keep OSRM, no Valhalla).

**IPC:** [session-refresh-web.md](session-refresh-web.md) (W1), [mfa-totp.md](mfa-totp.md) (W2), [driver-safety-scoring.md](driver-safety-scoring.md) (W4), [compliance-filing-workflow.md](compliance-filing-workflow.md) (W5), [fleet-reliability.md](fleet-reliability.md) (W6), [fuel-probes.md](fuel-probes.md) (W7), [alert-rules-webpush.md](alert-rules-webpush.md) (W8), [ops-pwa.md](ops-pwa.md) (W9), [billing-trials.md](billing-trials.md) (W10), [otel-tracing.md](otel-tracing.md) (W11).

**Competitive Wave 1 (COMP-*):** [maintenance-ops-v2.md](maintenance-ops-v2.md) (COMP-01, done), [fuel-reconciliation-v2.md](fuel-reconciliation-v2.md) (COMP-02, done), [reliability-support-loop.md](reliability-support-loop.md) (COMP-03, done), [reporting-hub.md](reporting-hub.md) (COMP-04, done), [integration-admin.md](integration-admin.md) (COMP-06, done), [driver-safety-scoring.md](driver-safety-scoring.md) (COMP-07, done), [commercial-saas-signoff.md](commercial-saas-signoff.md) (COMP-05a/05b).

**Competitive Wave 2:** [diagnostic-wo-intelligence.md](diagnostic-wo-intelligence.md) (COMP-08, done), [fuel-fraud-heuristics.md](fuel-fraud-heuristics.md) (COMP-09, done), [dispatch-intel-v2.md](dispatch-intel-v2.md) (COMP-10, done), [job-editor-multistop.md](job-editor-multistop.md) (COMP-10b, done), [job-template-editor.md](job-template-editor.md) (COMP-10c, done), [compliance-workspace-lite.md](compliance-workspace-lite.md) (COMP-11, done), [enterprise-governance-depth.md](enterprise-governance-depth.md) (COMP-12, done), [customer-portal-polish.md](customer-portal-polish.md) (COMP-13, done), [hardware-lifecycle-analytics.md](hardware-lifecycle-analytics.md) (COMP-14, done).

**Platform ops (SaaS owner):** [platform-control.md](platform-control.md) — `ostoul-control` + `/api/v1/platform/*` (approved, not shipped).

**Local full-ops simulation:** [simday.md](simday.md) — wipe+seed+Traccar+HTTP packs (`make simday`).

**Telemetry storage (implemented — flags default ON):** [telemetry-storage-optimization.md](telemetry-storage-optimization.md) — slim outbox, allowlist, parked history gate, tiered retain, vertical filter; plan [telemetry-storage-optimization-plan.md](../telemetry-storage-optimization-plan.md).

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
