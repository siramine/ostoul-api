# Agent notes — Ostoul API

Read **[docs/README.md](docs/README.md)** first. It explains which document is authoritative for each question and how roadmaps relate (no duplicate “sources of truth”).

## Where to look

| Question | Document |
|----------|----------|
| Shipped routes / stubs | [docs/api/implemented.md](docs/api/implemented.md) + `internal/transport/http/v1/handler.go` |
| Forward product priority | [docs/competitive-implementation-plan.md](docs/competitive-implementation-plan.md) |
| Iteration ledger (I0–I15, deferred) | [docs/roadmap.md](docs/roadmap.md) |
| Launch blockers (Tier C) | [docs/go-live-feature-gaps.md](docs/go-live-feature-gaps.md) + [docs/go-live-plan.md](docs/go-live-plan.md) |
| Feature behavior | [docs/features/](docs/features/) |
| Entitlements | [docs/api/entitlement-matrix.md](docs/api/entitlement-matrix.md) |
| Control UI gaps (ostoul-control client) | [ostoul-control/docs/product-gaps.md](../ostoul-control/docs/product-gaps.md) — API/feature spec: [docs/features/platform-control.md](docs/features/platform-control.md) |

## Rules

- **Do not** recreate retired docs: `competitive-assessment.md`, `OSTOUL_FEATURE_PROGRESS_ASSESSMENT.md`, `commercial-expansion-plan.md` (see docs/README.md §Retired).
- **Do not** add new top-level roadmap/status files — extend the docs above or add `docs/features/<name>.md`.
- Traccar imports **only** in `internal/traccar`.
- New capabilities: [docs/templates/FEATURE.md](docs/templates/FEATURE.md) → implement → update `api/implemented.md` + OpenAPI.
- When executing COMP-* items from the competitive plan, update feature docs and `api/implemented.md`; touch `roadmap.md` only if iteration/deferred tracking changes.
