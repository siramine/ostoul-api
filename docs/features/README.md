# Feature Workflow

Every product capability starts as a document in `docs/features/`.

**Planned multi-epic tracks:** [ops-crud-commercial-expansion.md](../ops-crud-commercial-expansion.md) (O1–O9 Field Ops / enterprise admin / driver docs / dispatch ops / hardware catalogue done — **Event changes: None**), [commercial-expansion-plan.md](../commercial-expansion-plan.md).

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
