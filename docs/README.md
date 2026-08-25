# Ostoul documentation index

**Start here** — especially if you are an agent or contributor with no prior chat context.

Ostoul is a multi-repo fleet telematics platform. Product truth lives in **ostoul-api/docs/**; client repos link here for API and roadmap questions.

## Repositories

| Repo | Role | Local docs |
|------|------|------------|
| **ostoul-api** | Backend, OpenAPI, workers, billing | This folder |
| **ostoul-web** | Desktop Fleet Control UI | [`../ostoul-web/README.md`](../../ostoul-web/README.md) — defers to api docs for contracts |
| **ostoul-control** | Platform operator control plane | [`../ostoul-control/README.md`](../../ostoul-control/README.md) — [product-gaps.md](../../ostoul-control/docs/product-gaps.md) for UI roadmap; API in [features/platform-control.md](features/platform-control.md) |
| **ostoul-manager** | Native fleet manager app | `ostoul-manager/docs/` |
| **ostoul-driver** | Native driver app | `ostoul-driver/docs/` |
| **ostoul-guardian** | School parent app | `ostoul-guardian/docs/` |
| **ostoul-installer** | Field install app | `ostoul-installer/docs/` |

Native app folders describe **UX and allowlisted HTTP** for that client. **Wire format and route existence** always defer to [api/implemented.md](api/implemented.md) and [openapi.yaml](openapi.yaml).

---

## How the docs fit together

Several docs look like “roadmaps.” They are **not** duplicates — each has one job:

```mermaid
flowchart TD
  Q1{What do you need?}
  Q1 -->|Shipped API routes| IMP[api/implemented.md + openapi.yaml]
  Q1 -->|What to build next vs competitors| COMP[competitive-implementation-plan.md]
  Q1 -->|Iteration tags I0–I15 / deferred| ROAD[roadmap.md]
  Q1 -->|Public launch blockers| LIVE[go-live-feature-gaps.md + go-live-plan.md]
  Q1 -->|How one feature behaves| FEAT[features/*.md]
  Q1 -->|Architecture / ADRs| ARCH[architecture.md + adr/]
  COMP -->|When executing COMP-*| FEAT
  COMP -->|Update status| ROAD
  FEAT -->|On ship| IMP
```

| Document | Owns | Do **not** use it for |
|----------|------|------------------------|
| [api/implemented.md](api/implemented.md) | Which routes exist, stub vs real | Forward priority, competitor gaps |
| [competitive-implementation-plan.md](competitive-implementation-plan.md) | Forward waves, COMP-* backlog, vs Samsara/Motive/Geotab | “Is route X shipped?” (use implemented.md) |
| [roadmap.md](roadmap.md) | I0–I15 iteration ledger, deferred list, post-I15 track index | Replacing the competitive plan as priority source |
| [go-live-feature-gaps.md](go-live-feature-gaps.md) | Tier A/B/C launch gaps | Product feature specs |
| [go-live-plan.md](go-live-plan.md) | Ordered deploy/security checklist | API behavior |
| [features/](features/) | Per-feature behavior, scope, exit criteria | Global priority (link to competitive plan) |
| [implementation-plan.md](implementation-plan.md) | **Historical** I9–I15 step notes | Current or forward work |

**Rule:** Do not add a new top-level “status” or “roadmap” file. Extend the doc above that matches your question, or add `docs/features/<name>.md` for a new capability.

---

## Decision tree

- **“Does this HTTP route exist / is it stubbed?”** → [api/implemented.md](api/implemented.md), then `internal/transport/http/v1/handler.go`
- **“What should we build next?”** → [competitive-implementation-plan.md](competitive-implementation-plan.md) (Wave 1 → 2 → 3, COMP-01+)
- **“Mark an iteration done or add deferred work”** → [roadmap.md](roadmap.md)
- **“What blocks public SaaS launch?”** → [go-live-feature-gaps.md](go-live-feature-gaps.md) + [go-live-plan.md](go-live-plan.md) + [features/commercial-saas-signoff.md](features/commercial-saas-signoff.md) (**COMP-05a** no VPS · **COMP-05b** VPS checklist)
- **“How does maintenance / dispatch / school / … work?”** → [features/](features/) (registry: [features/README.md](features/README.md))
- **“What gates this route by plan?”** → [api/entitlement-matrix.md](api/entitlement-matrix.md) + `internal/billing/billing.go`
- **“System shape / event bus / Traccar boundary”** → [architecture.md](architecture.md) + [adr/](adr/)
- **“Native app screen or UX”** → that app’s `docs/` (Manager: [layout.md](../../ostoul-manager/docs/layout.md) wins on chrome)
- **“Platform operator / tenant onboarding / ostoul-control”** → [features/platform-control.md](features/platform-control.md) + [adr/0016-platform-operator-trust-boundary.md](adr/0016-platform-operator-trust-boundary.md)
- **“What is missing in ostoul-control UI?”** → [ostoul-control/docs/product-gaps.md](../../ostoul-control/docs/product-gaps.md)

---

## Sources of truth (quick reference)

| Question | Document |
|----------|----------|
| What API routes exist and are they real? | [api/implemented.md](api/implemented.md) + [openapi.yaml](openapi.yaml) |
| What is the machine contract? | [api/overview.md](api/overview.md) |
| What iteration is done vs in progress? | [roadmap.md](roadmap.md) |
| What should we build next vs Samsara/Motive/Geotab? | **[competitive-implementation-plan.md](competitive-implementation-plan.md)** |
| What blocks public launch / Tier C? | [go-live-feature-gaps.md](go-live-feature-gaps.md) + [go-live-plan.md](go-live-plan.md) + [features/commercial-saas-signoff.md](features/commercial-saas-signoff.md) (COMP-05a/05b) |
| How is the system built? | [architecture.md](architecture.md) |
| How does a shipped feature work? | [features/](features/) (one doc per feature) |
| What entitlements gate what routes? | [api/entitlement-matrix.md](api/entitlement-matrix.md) |

---

## Active program plans (by domain)

Use these for **scoped execution** within a domain. Forward **cross-cutting priority** still comes from the competitive plan.

| Program | Doc | When to use |
|---------|-----|-------------|
| Competitive platform (waves, COMP-* backlog) | [competitive-implementation-plan.md](competitive-implementation-plan.md) | Default forward product/engineering priority |
| Go-live / ops trust | [go-live-plan.md](go-live-plan.md) | Deploy, security, staging sign-off |
| Half-shipped honesty closure (IPC W*) | [incomplete-present-closure-plan.md](incomplete-present-closure-plan.md) | Session, MFA, probes, entitlements polish |
| Ops CRUD (inventory, warranty, support) | [ops-crud-commercial-expansion.md](ops-crud-commercial-expansion.md) | Field ops CRUD — **no new event engine** (not the retired `commercial-expansion-plan.md`) |
| O12 verticals (rental, school, immobilize) | [o12-verticals-implementation-plan.md](o12-verticals-implementation-plan.md) | Shipped; reference for extensions |
| O13 verticals (cold-chain, construction, waste, FS) | [o13-verticals-implementation-plan.md](o13-verticals-implementation-plan.md) | Shipped; reference for extensions |
| Rental renter history / return report | [renter-history-implementation-plan.md](renter-history-implementation-plan.md) | Sub-track under rental vertical |
| OSRM routing | [osrm-integration-plan.md](osrm-integration-plan.md) | ETA, match, optimize |
| Web UX | [ui-enhancement-plan.md](ui-enhancement-plan.md) | ostoul-web shell and IA |
| Native apps | [mobile-four-apps-implementation-plan.md](mobile-four-apps-implementation-plan.md) | Manager, Driver, Guardian, Installer |
| Platform control (`ostoul-control`) | [features/platform-control.md](features/platform-control.md) | SaaS owner tenant ops — separate trust boundary |
| Control UI gaps / roadmap | [ostoul-control/docs/product-gaps.md](../../ostoul-control/docs/product-gaps.md) | Post-MVP operator UX — defers API truth to platform-control + implemented.md |
| Telemetry storage optimization (S0–S7) | [telemetry-storage-optimization-plan.md](telemetry-storage-optimization-plan.md) | Cut write amp / disk at 500–1500 devices; keep live map + verticals |

---

## Workflow when shipping work

1. **Spec** — `docs/features/<kebab-name>.md` from [templates/FEATURE.md](templates/FEATURE.md)
2. **Implement** — handlers in ostoul-api; UI in ostoul-web or native app as scoped
3. **Contract** — update [api/implemented.md](api/implemented.md) and [openapi.yaml](openapi.yaml)
4. **Status** — feature doc status; if from competitive plan, note COMP-* id in the feature doc or competitive plan
5. **Roadmap** — update [roadmap.md](roadmap.md) only if you are changing iteration/deferred tracking (not for every small PR)

Agents: read [../AGENTS.md](../AGENTS.md) for code boundaries (Traccar, entitlements, etc.).

---

## Historical (completed — do not update for status)

| Doc | Notes |
|-----|-------|
| [implementation-plan.md](implementation-plan.md) | I9–I15 closeout steps; iterations marked done in [roadmap.md](roadmap.md) |

Product iterations **I0–I15** are complete. Go-live cutover is [go-live-plan.md](go-live-plan.md), not another I* iteration.

---

## Retired (removed — do not recreate)

These files were deleted during doc consolidation (2026-08). **Do not restore them** or cite them as current.

| Removed file | Why | Use instead |
|--------------|-----|-------------|
| `competitive-assessment.md` | Agent prompt/spec, not an operational roadmap | [competitive-implementation-plan.md](competitive-implementation-plan.md) |
| `OSTOUL_FEATURE_PROGRESS_ASSESSMENT.md` | Point-in-time snapshot (2026-08-07); vertical status stale | [api/implemented.md](api/implemented.md) + [features/](features/) |
| `commercial-expansion-plan.md` | Pre-O13 commercial phase; work landed elsewhere | [competitive-implementation-plan.md](competitive-implementation-plan.md) + [features/](features/) + [ops-crud-commercial-expansion.md](ops-crud-commercial-expansion.md) (ops CRUD only) |

If an old link, bookmark, or chat points at one of these paths, redirect to the “Use instead” column.
