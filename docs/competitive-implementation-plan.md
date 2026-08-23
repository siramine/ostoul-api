# Ostoul Competitive Implementation Plan

**Status:** Active execution roadmap  
**Date:** 2026-08-19  
**Scope:** Non-mobile platform (`ostoul-api`, `ostoul-web`, enterprise/admin surfaces)  
**Benchmark:** Samsara, Motive, Geotab (2026 public positioning)  
**Doc index:** [README.md](README.md) — how this file relates to [roadmap.md](roadmap.md), [api/implemented.md](api/implemented.md), and retired docs.

**Related:** [api/implemented.md](api/implemented.md) · [go-live-feature-gaps.md](go-live-feature-gaps.md) · [roadmap.md](roadmap.md) · [features/](features/)

Mobile apps (`ostoul-manager`, `ostoul-driver`, `ostoul-guardian`, `ostoul-installer`) are out of scope for this plan except where backend/platform support already exists.

### How to use this document

| Need | Read |
|------|------|
| Is route X already shipped? | [api/implemented.md](api/implemented.md) |
| Mark I* iteration / deferred scope | [roadmap.md](roadmap.md) |
| Tier C launch blockers | [go-live-feature-gaps.md](go-live-feature-gaps.md) |
| **What to build next (this doc)** | Waves 1–3, COMP-01–COMP-19, competitor gaps |

When starting COMP-* work: create or update `docs/features/<name>.md`, implement, then update `api/implemented.md`. Do **not** recreate removed files listed in [README.md §Retired](README.md#retired-removed--do-not-recreate).

---

## 1. What Ostoul already does well — preserve leverage

Do not restart from zero. Ostoul’s current architecture and API breadth are the sequencing constraint.

### 1.1 Fleet-control core (commercially strong)

| Capability | Status | Evidence |
|------------|--------|----------|
| Live map + presence/current-state | Implemented | `vehicle_current_state`, SSE/WS, `/vehicles/positions`, `/stream/positions` |
| Trip history + replay | Implemented | `/trips`, route/series/events, OSRM match optional |
| Alert engine + rules | Implemented | Rules CRUD, worker eval, ack/resolve/assign/notes, webhooks |
| Dispatch + jobs + POD | Implemented | Jobs/stops/assign gates, ETA worker, POD, exceptions |
| Public tracking links | Implemented | `/public/track/{token}`, branding, free-flow ETA honesty |
| Geofences + device commands | Implemented | Draw/edit, enter/exit alerts, configure/reboot via Traccar |
| Driver/vehicle/device CRUD | Implemented | Expanded fields, photos, assign flows |
| Work orders + maintenance depth APIs | Implemented | Templates, vendors, lines, approvals, reminders |
| Compliance documents + IFTA workflow | Implemented | Upload/verify, crossings, filing packages (no EDI) |
| Fuel logs + analytics + CSV import | Implemented | Manual logs, supplier mappings, probe series |
| Exports + scheduled reports | Implemented | Async exports, report schedules, HTML email |
| Reliability center | Implemented | Summary, vehicle health, timeline, recommendations |
| Enterprise identity | Implemented | MFA, SSO, SCIM, JWT denylist, custom roles, branches |
| Billing + entitlements | Implemented | Stripe, plan gates, trials, seat/device caps |
| Integrations | Implemented | API keys, webhooks + HMAC, delivery logs |
| Realtime architecture | Implemented | Traccar → Kafka → workers → LISTEN/NOTIFY |

Source: [api/implemented.md](api/implemented.md), [architecture.md](architecture.md)

### 1.2 Vertical ops depth (differentiator, not commodity)

These are unusually broad for Ostoul’s stage and should be **packaged and polished**, not rebuilt:

| Vertical | Backend status | Leverage |
|----------|----------------|----------|
| Rental | Full lifecycle (agreements, limits, charges, stolen, utilization) | Morocco car-rental + logistics crossover |
| School transport | Routes, runs, attendance, parent/guardian, safety | Regional passenger transport wedge |
| Cold-chain | Live/series, excursions, calibrations, compliance export | Refrigerated logistics without separate cold product |
| Waste / municipal | Contracts, routes, runs, misses, evidence, completion reports | Public-contract reporting |
| Construction | Hour-meter, worksites, utilization, movement events | Heavy equipment without separate CMMS |
| Field service | Presets, board, proof pack, SLA reports | Dispatch-adjacent service ops |
| Immobilization | Two-person policy, speed gate, live Traccar commands | Security-sensitive rental/recovery |
| Hardware ops | Install sessions, stock, SIM stock, OTA, warranty, RMA, support tickets | Field deployment as product, not services-only |

### 1.3 Architectural leverage points

- **Single platform pattern:** entitlements + RBAC + audit + outbox/Kafka workers + Postgres SOR — extend, don’t fork.
- **Honest routing posture:** free-flow OSRM with explicit copy — preserve trust; add providers before claiming traffic.
- **Multilingual admin:** en/fr/ar + RTL — Morocco/MENA GTM advantage vs English-first competitors.
- **Vertical modularity:** sell add-ons (`cold_chain`, `school_transport`, `waste`, `rental`, etc.) from one tenant.

### 1.4 What not to dilute

- Dispatch + POD + tracking links as the operational spine
- Reliability + install + stock + support as the trust spine
- Entitlement-driven packaging (no bespoke forks per customer)
- Traccar-as-ingestion-only (ADR-0001) — business logic stays in Ostoul

---

## 2. Major missing / weak areas vs top competitors

Competitors converge on a common baseline; Ostoul’s gaps are **depth and integration**, not absence of GPS tracking.

| Area | Ostoul today | Competitor baseline | Gap severity |
|------|--------------|---------------------|--------------|
| AI video safety | Absent (`cap_camera` in catalogue only) | Dashcams, clips, coaching, exoneration | Critical for US/trucking ACV; defer full stack |
| Compliance (ELD/HOS/tachograph) | Documents, IFTA workflow, DVIR — no ELD | FMCSA ELD, HOS, audit hub, CSA | Critical in regulated segments only |
| Maintenance | WO depth exists; no fault-code triage, TCO | Diagnostics → WO, predictive, uptime | High |
| Fuel / spend | Logs, import, analytics; no card/spend controls | Card integration, fraud, idle cost, TCO | High |
| EV / sustainability | Absent | Battery, charging, suitability, emissions | Medium (defer until pull) |
| Routing / dispatch | Free-flow ETA, single-job optimize | Traffic-aware, truck restrictions, VRP | High |
| Safety intelligence | Deterministic daily score + coaching queue | Video-linked coaching, benchmarking, AI recs | Medium–High |
| Platform / ecosystem | API + webhooks; no marketplace | 200–400+ integrations, partner SDK | Medium |
| Enterprise admin | SSO/SCIM/audit strong; ops tooling thin | IP allowlist, activity logs, break-glass, SLOs | Medium–High |
| Commercial polish | SaaS foundation in code; staging ops open | Self-serve maturity, packaging, onboarding | High |
| Hardware platform | Install/stock/OTA exist; lifecycle analytics thin | Full sensor ecosystem, accessory depth | Medium |

---

## 3. Classification: compete vs differentiate vs defer

### Must-have to compete (next 12–18 months)

1. Maintenance operations v2 + diagnostic triage path
2. Fuel analytics maturity + transaction reconciliation + idle cost
3. Compliance workspace lite (audit readiness, not full ELD)
4. Dispatch intelligence v2 (restriction-aware routing, better ETA story)
5. Integration management UX + partner API maturity
6. Enterprise governance depth (permissions, audit, deployment confidence)
7. Reporting / analytics polish (cross-domain cost and uptime)
8. Commercial SaaS completion (onboarding, packaging, trust)
9. Hardware lifecycle maturity (install → support → RMA loop)

### Strong differentiators (preserve and sell)

1. Unified vertical ops (dispatch + cold-chain + rental + school + waste + construction)
2. Customer proof systems (tracking links, proof packs, compliance exports, branded portals)
3. Reliability + install + stock + warranty + support under one platform
4. Deterministic safety scoring tied to real alerts (honest, not AI-washed)
5. Immobilization with safety gates (where hardware supports)
6. Multilingual operator experience (en/fr/ar)

### Not worth building yet

1. Full dual-facing AI dashcam + in-cab voice coaching
2. End-to-end claims/exoneration before camera evidence exists
3. Full ELD/HOS/tachograph without regulated-market GTM commitment
4. Advanced EV charging optimization + ESG reporting
5. AI copilot / agent studio / natural-language fleet admin
6. Marketplace-scale partner ecosystem (400+ apps)
7. Global multi-org cross-tenant administration
8. Traffic-aware routing claims on free-flow OSRM alone

---

## 4. Roadmap waves

```mermaid
flowchart LR
  subgraph wave1 [Wave1_Now]
    W1A[Maintenance_v2]
    W1B[Fuel_maturity]
    W1C[Reliability_ops]
    W1D[Reporting_polish]
    W1E[Commercial_SaaS]
    W1F[Integrations_UX]
    W1G[Safety_coaching]
  end
  subgraph wave2 [Wave2_Next]
    W2A[Diag_maintenance]
    W2B[Spend_fraud]
    W2C[Dispatch_intel]
    W2D[Compliance_lite]
    W2E[Enterprise_gov]
    W2F[Portal_polish]
    W2G[Hardware_lifecycle]
  end
  subgraph wave3 [Wave3_Later]
    W3A[Video_safety]
    W3B[ELD_HOS]
    W3C[EV_platform]
    W3D[Ops_intelligence]
    W3E[Ecosystem]
  end
  wave1 --> wave2 --> wave3
```

---

## 5. Wave 1 — Polish, hardening, partial-system closure (`now`)

### W1-01 Maintenance operations v2

| Field | Value |
|-------|-------|
| **Missing today** | Service history UX, downtime tracking, cost/km rollups, dispatch blockers for OOS vehicles, PM materialization visibility |
| **Why it matters** | Table stakes for uptime narrative vs Samsara/Motive/Geotab |
| **Competitor pressure** | High |
| **Type** | Polish |
| **Complexity** | Medium (4–6 eng-weeks) |
| **Repos** | `ostoul-api`, `ostoul-web` |
| **Dependencies** | Existing WO APIs ([maintenance-depth.md](features/maintenance-depth.md)), reliability diagnostics, report schedules |
| **Timing** | Now |
| **Acceptance** | Vehicle page shows full service history; overdue PM dashboard; WO costs roll to monthly report; blocking WO prevents assign (already partial — surface in UI) |

### W1-02 Fuel analytics and transaction matching

| Field | Value |
|-------|-------|
| **Missing today** | Reconciliation UI, import exception queue, probe-vs-purchase variance workflow, idle-cost estimate, unified fuel+maintenance cost view |
| **Why it matters** | Fuel ROI is the easiest mid-market sale |
| **Competitor pressure** | High |
| **Type** | Polish |
| **Complexity** | Medium |
| **Repos** | `ostoul-api`, `ostoul-web` |
| **Dependencies** | [fuel-logs.md](features/fuel-logs.md), [fuel-probes.md](features/fuel-probes.md), [fuel-card-import.md](features/fuel-card-import.md), trip distance |
| **Timing** | Now |

### W1-03 Reliability and hardware-health center

| Field | Value |
|-------|-------|
| **Missing today** | End-to-end health workflow (stale → diagnose → ticket → install/RMA), richer timeline UX, stock/OTA cross-links |
| **Why it matters** | Reduces churn and support cost; demo trust |
| **Competitor pressure** | Medium |
| **Type** | Polish |
| **Complexity** | Medium |
| **Repos** | `ostoul-api`, `ostoul-web` |
| **Dependencies** | [fleet-reliability](features/fleet-reliability.md), [support-tickets.md](features/support-tickets.md), [hardware-sim-inventory.md](features/hardware-sim-inventory.md) |
| **Timing** | Now |

### W1-04 Operator and executive reporting polish

| Field | Value |
|-------|-------|
| **Missing today** | Cohesive analytics hub, cross-domain cost rollups, report template library, reconciliation of dashboard vs export |
| **Why it matters** | First thing buyers compare in demos |
| **Competitor pressure** | High |
| **Type** | Quick win |
| **Complexity** | Medium |
| **Repos** | `ostoul-api`, `ostoul-web` |
| **Dependencies** | Scheduled reports, overview APIs, fuel/maintenance aggregates |
| **Timing** | Now |

### W1-05 Commercial SaaS completion (COMP-05)

| Field | Value |
|-------|-------|
| **Missing today** | See split below — product polish (no VPS) vs staging ops evidence (VPS) |
| **Why it matters** | Required for public SaaS credibility |
| **Competitor pressure** | High |
| **Type** | Polish |
| **Complexity** | Medium |
| **Repos** | `ostoul-api`, `ostoul-web`, [deploy.md](deploy.md) |
| **Dependencies** | [go-live-feature-gaps.md](go-live-feature-gaps.md), [commercial-full.md](features/commercial-full.md), **[commercial-saas-signoff.md](features/commercial-saas-signoff.md)** |
| **Timing** | **05a now** (no VPS); **05b when VPS ready** |

**Authoritative split:** [features/commercial-saas-signoff.md](features/commercial-saas-signoff.md) — do **not** mark COMP-05 done until **COMP-05b** checklist is complete.

#### COMP-05a — Product + test-mode commercial (no VPS)

| Field | Value |
|-------|-------|
| **Missing today** | ~~Onboarding metrics, billing UX, Stripe test runbook~~ **closed in COMP-05a** — operator Stripe test E2E still to record in launch log |
| **Repos** | `ostoul-api`, `ostoul-web`, docs |
| **VPS required** | **No** — local compose + Stripe test mode |
| **Status** | **done** (2026-08-19) |

#### COMP-05b — Staging ops sign-off (VPS required)

| Field | Value |
|-------|-------|
| **Missing today** | Staging TLS/SLO evidence, live Stripe ops, staging A10 PASS, Prometheus/on-call, launch go/no-go |
| **Repos** | ops, staging VPS, [deploy.md](deploy.md) |
| **VPS required** | **Yes** — blocked until infra ready |
| **Status** | Blocked (waiting on VPS) |

### W1-06 Integration management and API maturity

| Field | Value |
|-------|-------|
| **Missing today** | Partner onboarding doc in-product, webhook retry UX, scoped API key templates, import job history |
| **Why it matters** | Enterprise deals expect integration as product |
| **Competitor pressure** | High |
| **Type** | Quick win |
| **Complexity** | Medium |
| **Repos** | `ostoul-api`, `ostoul-web`, `docs/api/` |
| **Dependencies** | [admin-real.md](features/admin-real.md), audit, HMAC webhooks (shipped) |
| **Timing** | Now |

### W1-07 Driver safety scoring and coaching v1

| Field | Value |
|-------|-------|
| **Missing today** | ~~Fleet-wide safety dashboard, coaching SLA, score explanation in reports, link alerts → coaching in one click~~ **done** (COMP-07) |
| **Why it matters** | Retention upsell; competitors lead with safety programs |
| **Competitor pressure** | Medium |
| **Type** | Quick win |
| **Complexity** | Medium |
| **Repos** | `ostoul-api`, `ostoul-web` |
| **Dependencies** | [driver-safety-scoring.md](features/driver-safety-scoring.md) |
| **Timing** | ~~Now~~ **done** |

---

## 6. Wave 2 — Adjacent medium builds (`next`)

### W2-01 Diagnostic maintenance intelligence

| Field | Value |
|-------|-------|
| **Missing today** | Fault-code ingestion, code → WO automation, risk prioritization, recommended actions |
| **Why it matters** | Motive 2026 maintenance launch sets new bar |
| **Competitor pressure** | High |
| **Type** | Medium build |
| **Complexity** | High (8–12 eng-weeks) |
| **Repos** | `ostoul-api`, `ostoul-web` |
| **Dependencies** | W1-01, reliability VCS diag fields, CAN/OBD attribute map |
| **Timing** | ~~Next~~ **done** — [diagnostic-wo-intelligence.md](features/diagnostic-wo-intelligence.md) |

### W2-02 Spend controls and fuel fraud workflows

| Field | Value |
|-------|-------|
| **Missing today** | Card auth rules, geofence/time policies, exception queue, telematics-match scoring |
| **Why it matters** | Motive’s spend pillar; hard ROI |
| **Competitor pressure** | High |
| **Type** | Medium build |
| **Complexity** | High |
| **Repos** | `ostoul-api`, `ostoul-web` |
| **Dependencies** | W1-02, fuel import normalization, alerting |
| **Timing** | ~~Next~~ **done** — [fuel-fraud-heuristics.md](features/fuel-fraud-heuristics.md) |
| **Note** | Shipped as **import + heuristic fraud** (not native fleet card) |

### W2-03 Dispatch intelligence v2

| Field | Value |
|-------|-------|
| **Missing today** | ~~Traffic-aware ETA option, truck/weight/bridge restrictions, multi-depot routing, route profitability hints~~ **done** — see [dispatch-intel-v2.md](features/dispatch-intel-v2.md) (traffic remains honest unavailable until provider ADR). **UX follow-on:** ~~COMP-10b job editor~~ **done** · ~~COMP-10c template multi-stop editor~~ **done** — [job-template-editor.md](features/job-template-editor.md) |
| **Why it matters** | Dispatch is Ostoul’s expansion surface |
| **Competitor pressure** | High |
| **Type** | Medium build |
| **Complexity** | High |
| **Repos** | `ostoul-api`, `ostoul-web` |
| **Dependencies** | [job-stops-eta.md](features/job-stops-eta.md), [osrm-integration-plan.md](osrm-integration-plan.md), routing provider decision |
| **Timing** | ~~Next~~ **intel done**; **10b done** |

### W2-04 Compliance workspace lite

| Field | Value |
|-------|-------|
| **Missing today** | ~~Audit dashboard, driver qualification file, inspection readiness checklist, expiring-doc rollup by branch~~ **done** — see [compliance-workspace-lite.md](features/compliance-workspace-lite.md) |
| **Why it matters** | Table stakes outside full ELD |
| **Competitor pressure** | High |
| **Type** | Medium build |
| **Complexity** | High |
| **Repos** | `ostoul-api`, `ostoul-web` |
| **Dependencies** | [compliance-filing-workflow.md](features/compliance-filing-workflow.md), [driver-profile-docs.md](features/driver-profile-docs.md), reports |
| **Timing** | ~~Next~~ **done** |

### W2-05 Enterprise governance depth

| Field | Value |
|-------|-------|
| **Missing today** | Fine-grained export/immobilize permissions, support break-glass (audited), deployment runbook maturity, SLO dashboards |
| **Why it matters** | Geotab/Samsara win enterprise on trust |
| **Competitor pressure** | High |
| **Type** | Medium build |
| **Complexity** | Medium |
| **Repos** | `ostoul-api`, `ostoul-web`, [deploy.md](deploy.md) |
| **Dependencies** | [identity-ent.md](features/identity-ent.md), audit, custom roles |
| **Timing** | ~~Next~~ **done** |

### W2-06 Customer-facing portal polish

| Field | Value |
|-------|-------|
| **Missing today** | Portal config (fields, branding, locale defaults), proof pack templates, share analytics |
| **Why it matters** | Visible customer value; hard to copy for GPS-only vendors |
| **Competitor pressure** | Medium |
| **Type** | Medium build |
| **Complexity** | Medium |
| **Repos** | `ostoul-api`, `ostoul-web` |
| **Dependencies** | Public track, field-service proof pack, org branding |
| **Timing** | ~~Next~~ **done** — [customer-portal-polish.md](features/customer-portal-polish.md) |

### W2-07 Hardware lifecycle management

| Field | Value |
|-------|-------|
| **Missing today** | Device lifecycle analytics (install → active → RMA), SIM usage alerts, accessory registry |
| **Why it matters** | Faster win than video; bones exist |
| **Competitor pressure** | Medium |
| **Type** | Medium build |
| **Complexity** | Medium |
| **Repos** | `ostoul-api`, `ostoul-web` |
| **Dependencies** | W1-03, [warranty-rma.md](features/warranty-rma.md), OTA, install workflow |
| **Timing** | ~~Next~~ **done** — [hardware-lifecycle-analytics.md](features/hardware-lifecycle-analytics.md) |

---

## 7. Wave 3 — Major strategic epics (`later`)

### W3-01 AI video safety platform (phased)

**Do not start with full dual-facing AI.** Phase order:

| Phase | Scope | Complexity | Timing |
|-------|-------|------------|--------|
| 3a | Camera inventory + `cap_camera` enforcement + clip metadata model | Medium | Later |
| 3b | Event-to-clip linkage (harsh event → retrieve clip) | High | Later |
| 3c | Incident replay + evidence export | High | Later |
| 3d | In-cab alerts + coaching tied to video | Very high | Defer |
| 3e | Claims / exoneration workflow | Very high | Defer until 3b–3c |

| Field | Value |
|-------|-------|
| **Competitor pressure** | High |
| **Type** | Major epic |
| **Repos** | `ostoul-api`, `ostoul-web`, storage infra |
| **Dependencies** | Camera hardware partner, retention economics, privacy policy |

### W3-02 Regulated compliance stack (ELD/HOS/tachograph)

| Field | Value |
|-------|-------|
| **Missing today** | Entire regulated-driver log stack |
| **Why it matters** | Table stakes in US/Canada/EU trucking — regulation-heavy |
| **Competitor pressure** | High (segment-specific) |
| **Type** | Major epic |
| **Complexity** | Very high |
| **Repos** | `ostoul-api`, `ostoul-web`, mobile (future) |
| **Dependencies** | Market selection, legal counsel, FMCSA/tachograph certification |
| **Timing** | Later — **only if regulated GTM chosen** |

### W3-03 EV and sustainability platform

| Field | Value |
|-------|-------|
| **Missing today** | EV asset model, SOC/range, charging events, suitability, emissions |
| **Competitor pressure** | Medium |
| **Type** | Major epic |
| **Complexity** | High |
| **Timing** | Later — defer until mixed-fleet customer pull |

### W3-04 Operations intelligence and benchmarking

| Field | Value |
|-------|-------|
| **Missing today** | Cross-fleet benchmarks, anomaly detection, executive recommendations |
| **Competitor pressure** | Medium |
| **Type** | Major epic |
| **Complexity** | High |
| **Timing** | Later — **deterministic recommendations first** (extend reliability recommendations pattern) |

### W3-05 OEM and ecosystem platform

| Field | Value |
|-------|-------|
| **Missing today** | Marketplace, OEM normalize, partner certification |
| **Competitor pressure** | Medium |
| **Type** | Major epic |
| **Complexity** | High |
| **Timing** | Later — after W1-06 integration UX is excellent |

---

## 8. Feature-area deep dive (all 11 requested categories)

Each row: **missing → commercial why → pressure → type → complexity → repos → deps → timing**

### 8.1 AI video safety

| Item | Missing | Pressure | Type | Complexity | Repos | Timing |
|------|---------|----------|------|------------|-------|--------|
| Dashcam inventory | No camera entities, clip storage | High | Major epic | High | api, web | Later |
| Dual-facing / road-facing | No video ingest | High | Major epic | Very high | api, infra | Defer |
| Video event capture | No event→video link | High | Major epic | High | api | Later (3b) |
| Incident replay / evidence | No clip retrieval UX | High | Medium build | High | api, web | Later (3c) |
| In-cab alerts | Absent | High | Major epic | Very high | api, hardware | Defer |
| Driver coaching (video) | Text coaching only | High | Major epic | High | api, web | Defer |
| Safety score from video | Telemetry-only score | Medium | Major epic | High | api | Defer |
| Claims / exoneration | Absent | Medium | Major epic | Very high | api, web | Defer |

**Opinion:** Do not market video until phase 3b. Telemetry-based coaching (W1-07) is sufficient near-term.

### 8.2 Compliance stack

| Item | Missing | Pressure | Type | Complexity | Repos | Timing |
|------|---------|----------|------|------------|-------|--------|
| ELD / HOS | Absent | High* | Major epic | Very high | api, web | Later* |
| IFTA depth | Workflow exists; no EDI/auto-file | Medium | Polish → medium | Medium | api, web | Now → next |
| Tachograph | Absent | Low (MA) | Major epic | Very high | api | Defer |
| Driver qualification file | Partial docs/training | High | Medium build | Medium | api, web | Next |
| Inspection / audit readiness | Partial | High | Medium build | Medium | api, web | Next |
| Compliance reporting depth | Vertical reports exist; no hub | High | Polish | Medium | web | Now |

*High only if US/Canada trucking GTM.

### 8.3 Maintenance and diagnostics

| Item | Missing | Pressure | Type | Complexity | Repos | Timing |
|------|---------|----------|------|------------|-------|--------|
| Fault-code driven WO | No DTC pipeline | High | Medium build | High | api | Next |
| Predictive maintenance | No ML/rules beyond PM templates | High | Medium build | High | api | Next |
| Work orders | **Exists** — polish UX | — | Polish | Low | web | Now |
| PM scheduling | **Exists** — surface better | — | Polish | Low | api, web | Now |
| Service history | Partial | High | Polish | Medium | web | Now |
| Parts / repair workflow | Lines exist; no parts inventory | Medium | Medium build | Medium | api, web | Next |
| Maintenance cost tracking | Lines exist; weak rollups | High | Polish | Medium | api, web | Now |
| Uptime / TCO reporting | Absent | High | Medium build | Medium | api, web | Next |

### 8.4 Fuel and spend management

| Item | Missing | Pressure | Type | Complexity | Repos | Timing |
|------|---------|----------|------|------------|-------|--------|
| Fuel card integrations | CSV import only | High | Medium build | High | api | Next |
| Spend controls | Absent | High | Medium build | High | api | Next |
| Fraud detection | Probe drop only | High | Medium build | Medium | api | Next |
| Transaction matching | Partial import | High | Polish | Medium | api, web | Now |
| Fuel efficiency analytics | **Exists** — extend | — | Polish | Low | web | Now |
| Idle-cost visibility | Partial (idle alerts) | High | Polish | Medium | api, web | Now |
| Unified fuel+maintenance report | Absent | High | Polish | Medium | api, web | Now |

### 8.5 EV / sustainability / energy

| Item | Missing | Pressure | Type | Complexity | Repos | Timing |
|------|---------|----------|------|------------|-------|--------|
| EV fleet support | Absent | Medium | Major epic | High | api | Later |
| Battery / charge visibility | Absent | Medium | Major epic | High | api | Later |
| Charging events | Absent | Medium | Major epic | Medium | api | Later |
| EV suitability analysis | Absent | Low | Major epic | High | api | Defer |
| Emissions reporting | Absent | Medium | Major epic | Medium | api | Later |
| Energy cost tracking | Absent | Medium | Medium build | Medium | api | Later |

**Opinion:** Defer entire pillar until ≥2 enterprise prospects require it.

### 8.6 Routing / dispatch intelligence

| Item | Missing | Pressure | Type | Complexity | Repos | Timing |
|------|---------|----------|------|------------|-------|--------|
| Traffic-aware routing | Free-flow only | High | Medium build | High | api | Next |
| Commercial navigation | Handoff only | Medium | Medium build | Medium | web | Next |
| Truck restrictions / hazmat | Absent | High | Medium build | High | api | Next |
| Better ETA quality | OSRM + fallback exists | High | Polish → medium | Medium | api | Now → next |
| Route profitability | Absent | Medium | Medium build | High | api | Next |
| Dispatch automation | Manual assign | Medium | Medium build | High | api | Next |

### 8.7 Safety / operations intelligence

| Item | Missing | Pressure | Type | Complexity | Repos | Timing |
|------|---------|----------|------|------------|-------|--------|
| Benchmarking | Absent | Medium | Major epic | High | api | Later |
| AI recommendations | Deterministic recs only (reliability) | Medium | Major epic | High | api | Later |
| Anomaly detection | Alert rules only | Medium | Medium build | High | api | Next |
| Risk prediction | Absent | Medium | Major epic | High | api | Later |
| Coaching prioritization | Basic queue | Medium | Polish | Medium | web | Now |
| Executive insights | Scheduled reports only | High | Polish | Medium | web | Now |
| Cross-fleet intelligence | Per-tenant only | Low | Major epic | High | api | Defer |

### 8.8 Platform / ecosystem / integrations

| Item | Missing | Pressure | Type | Complexity | Repos | Timing |
|------|---------|----------|------|------------|-------|--------|
| OEM integrations | Traccar only | Medium | Major epic | High | api | Later |
| Marketplace | Absent | Medium | Major epic | Very high | api, web | Defer |
| Webhook/API story | **Strong base** — polish | High | Polish | Medium | api, web, docs | Now |
| Partner-facing APIs | Same as product API | Medium | Polish | Medium | docs | Now |
| Integration management UX | Weak | High | Quick win | Medium | web | Now |
| Import/export maturity | Partial | High | Polish | Medium | api, web | Now |
| Ecosystem strategy | Undocumented | Low | Planning | Low | docs | Now |

### 8.9 Enterprise and admin maturity

| Item | Missing | Pressure | Type | Complexity | Repos | Timing |
|------|---------|----------|------|------------|-------|--------|
| SSO / SCIM ops | **Implemented** — staging proof | Medium | Polish | Low | ops | Now |
| Audit / governance | **done** — fine-grained export/immobilize + tenant break-glass + trust summary ([enterprise-governance-depth.md](features/enterprise-governance-depth.md)) | High | Medium build | Medium | api, web | ~~Next~~ **done** |
| Multi-org / cross-tenant admin | Deferred by design | Low | Major epic | Very high | api | Defer |
| Support / break-glass | **done** — tenant-scoped elevation (not cross-tenant impersonation) | Medium | Medium build | Medium | api, web | ~~Next~~ **done** |
| Permission model | **done** — export/immobilize keys on custom roles | High | Medium build | Medium | api, web | ~~Next~~ **done** |
| Deployment confidence | Staging A10/SLO open | High | Polish | Medium | ops | Now |

### 8.10 Customer-facing / commercial polish

| Item | Missing | Pressure | Type | Complexity | Repos | Timing |
|------|---------|----------|------|------------|-------|--------|
| Onboarding maturity | Checklist exists; completion metrics weak | High | Polish | Medium | api, web | Now |
| Billing lifecycle | Code done; live Stripe ops | High | Polish | Low | ops | Now |
| Invite / activation | Implemented; email UX polish | Medium | Polish | Low | web | Now |
| Reporting polish | Fragmented | High | Polish | Medium | web | Now |
| Public tracking polish | **Mostly done** — extend branding | Medium | Polish | Low | web | Now |
| Feature packaging | Entitlements exist; web labels improving | High | Polish | Medium | web | Now |
| Analytics UX | No BI hub | High | Polish | Medium | web | Now |

### 8.11 Hardware / physical operations

| Item | Missing | Pressure | Type | Complexity | Repos | Timing |
|------|---------|----------|------|------------|-------|--------|
| Sensor ecosystem | Temp/fuel/door via VCS; limited SKUs | Medium | Medium build | Medium | api | Next |
| Accessory support | Catalogue flags only | Medium | Polish | Low | api, web | Now |
| Trailer / asset / cold-chain extensibility | Hitch + cold channels exist | Low | Polish | Low | api | Now |
| Install + provisioning | **Implemented** — polish | Medium | Polish | Medium | web | Now |
| Device lifecycle | Partial | Medium | Medium build | Medium | api, web | Next |
| Hardware-health workflows | Reliability exists; ops loop weak | High | Polish | Medium | web | Now |

---

## 9. Execution backlog (IDs for tracking)

| ID | Wave | Priority | Item | Status today | Outcome | Effort |
|----|------|----------|------|--------------|---------|--------|
| COMP-01 | 1 | P0 | Maintenance ops v2 | **done** — [maintenance-ops-v2.md](features/maintenance-ops-v2.md) | Uptime + service history product | M |
| COMP-02 | 1 | P0 | Fuel reconciliation + idle cost | **done** — [fuel-reconciliation-v2.md](features/fuel-reconciliation-v2.md) | Fuel ROI dashboard | M |
| COMP-03 | 1 | P0 | Reliability → support loop | done — [reliability-support-loop.md](features/reliability-support-loop.md) | Trust + deflection | M |
| COMP-04 | 1 | P0 | Reporting hub polish | **done** — [reporting-hub.md](features/reporting-hub.md) | Executive-ready analytics | M |
| COMP-05 | 1 | P0 | Commercial SaaS sign-off | **Partial** — [commercial-saas-signoff.md](features/commercial-saas-signoff.md) | Public launch readiness | M |
| COMP-05a | 1 | P0 | ↳ Product + test-mode commercial | **done** — slices A–D | Demo-ready billing/onboarding | S–M |
| COMP-05b | 1 | P0 | ↳ Staging ops sign-off | **Blocked (VPS)** | Tier C launch evidence | S |
| COMP-06 | 1 | P0 | Integration admin UX | **done** — [integration-admin.md](features/integration-admin.md) | Partner-ready | S–M |
| COMP-07 | 1 | P1 | Safety coaching program | **done** — [driver-safety-scoring.md](features/driver-safety-scoring.md) | Credible safety upsell | M |
| COMP-08 | 2 | P1 | Diagnostic → WO intelligence | **done** — [diagnostic-wo-intelligence.md](features/diagnostic-wo-intelligence.md) | Reduced downtime story | L |
| COMP-09 | 2 | P1 | Fuel fraud / spend heuristics | **done** — [fuel-fraud-heuristics.md](features/fuel-fraud-heuristics.md) | Cost control | L |
| COMP-10 | 2 | P1 | Dispatch intel v2 | **done** — [dispatch-intel-v2.md](features/dispatch-intel-v2.md) | Better ETA + restrictions | L |
| COMP-10b | 2 | P1 | ↳ Job editor + multi-stop UX | **done** — [job-editor-multistop.md](features/job-editor-multistop.md) | Unlock multi-stop dispatch | M |
| COMP-10c | 2 | P1 | ↳ Job template multi-stop editor | **done** — [job-template-editor.md](features/job-template-editor.md) | Align templates with job editor | S |
| COMP-11 | 2 | P1 | Compliance workspace lite | **done** — [compliance-workspace-lite.md](features/compliance-workspace-lite.md) | Audit-ready | L |
| COMP-12 | 2 | P1 | Enterprise governance | **done** — [enterprise-governance-depth.md](features/enterprise-governance-depth.md) | Enterprise deals | M |
| COMP-13 | 2 | P2 | Portal + proof polish | **done** — [customer-portal-polish.md](features/customer-portal-polish.md) | Customer-visible value | M |
| COMP-14 | 2 | P2 | Hardware lifecycle analytics | **done** — [hardware-lifecycle-analytics.md](features/hardware-lifecycle-analytics.md) | Field-ops differentiator | M |
| COMP-15 | 3 | P2 | Video safety phase 3a–3c | Missing | Competitive parity (partial) | XL |
| COMP-16 | 3 | P3 | ELD/HOS stack | Missing | Regulated segment | XL |
| COMP-17 | 3 | P3 | EV platform | Missing | Sustainability segment | L |
| COMP-18 | 3 | P3 | Ops intelligence / benchmarks | Missing | Enterprise analytics | L |
| COMP-19 | 3 | P3 | Ecosystem / marketplace | Missing | Platform moat | XL |

---

## 10. Summary lists

### Top 10 next moves

1. Finish maintenance depth into uptime + service-history product (COMP-01)
2. Turn fuel analytics into reconciliation + exception workflow (COMP-02)
3. Deepen reliability into support/install operations center (COMP-03)
4. Tighten reporting into coherent executive analytics (COMP-04)
5. Complete commercial SaaS **05a** product polish (COMP-05a) — no VPS; then **05b** when VPS ready (COMP-05b)
6. ~~Harden integration admin + partner docs (COMP-06)~~ **done**
7. ~~Extend safety scoring into coaching program (COMP-07)~~ **done**
8. ~~Add diagnostic-driven maintenance triage (COMP-08)~~ **done**
9. ~~Fuel fraud / spend heuristics on import (COMP-09)~~ **done**
10. ~~Improve dispatch intelligence + routing provider strategy (COMP-10)~~ **done** / ~~job editor + multi-stop UX (COMP-10b)~~ **done** / ~~template multi-stop editor (COMP-10c)~~ **done** / ~~compliance workspace lite (COMP-11)~~ **done** / ~~enterprise governance (COMP-12)~~ **done** / ~~portal + proof polish (COMP-13)~~ **done**

### Top 5 quickest wins

1. Reporting and analytics polish (COMP-04) — **done**
2. Integration management UX (COMP-06) — **done**
3. ~~Commercial onboarding/billing packaging (COMP-05a)~~ **done** — no VPS
4. ~~Driver safety coaching refinement (COMP-07)~~ **done**
5. Staging ops sign-off (COMP-05b) — **when VPS ready** (do not skip)

### Top 5 highest-leverage medium builds

1. Maintenance operations v2 (COMP-01)
2. Fuel analytics + transaction matching (COMP-02)
3. ~~Diagnostic maintenance intelligence (COMP-08)~~ **done**
4. ~~Fuel fraud / spend heuristics (COMP-09)~~ **done**
5. ~~Dispatch intelligence v2 (COMP-10)~~ **done** / ~~enterprise governance (COMP-12)~~ **done**

### Top 3 major bets

1. AI video safety platform — phased, evidence-first (COMP-15)
2. Regulated compliance stack — segment-gated (COMP-16)
3. EV and sustainability platform — demand-gated (COMP-17)

### Top 5 explicit deferrals

1. Full dual-facing AI dashcam + in-cab coaching
2. Claims/exoneration suite before camera evidence pipeline
3. Full ELD/HOS/tachograph without regulated-market commitment
4. Advanced EV charging optimization + ESG reporting
5. Marketplace-scale partner ecosystem

---

## 11. Sequencing guardrails

1. **No new marketing claims** until partial systems are honest (see [incomplete-present-closure-plan.md](incomplete-present-closure-plan.md)).
2. **Extend `ostoul-api` packages** (`reliability`, `dispatch`, `fuelanalytics`, etc.) — avoid catalog god-package sprawl ([architecture.md](architecture.md)).
3. **Entitlement every commercial differentiator** — update [entitlement-matrix.md](api/entitlement-matrix.md) with each wave.
4. **Feature doc before code** for any COMP-08+ item — use [templates/FEATURE.md](templates/FEATURE.md).
5. **Mobile excluded** — backend may add endpoints; native UX is separate programs.

---

## 12. Success metrics (12-month)

| Metric | Target |
|--------|--------|
| Pilot → paid conversion | ≥60% after Wave 1 |
| Time-to-first-live-position (onboarding) | <24h median |
| Support tickets per 100 devices | ↓30% after reliability loop |
| Fuel variance detection adoption | ≥50% Pro+ tenants with import |
| WO completion tracking | ≥80% PM templates materialized on schedule |
| Enterprise security questionnaire pass rate | ≥90% without custom engineering |
| Churn citing "missing maintenance/fuel/reporting" | <10% of exits |

---

*This document is the execution source for competitive platform work. Update item status in [roadmap.md](roadmap.md) as COMP-* IDs land. Do not duplicate mobile app scope here.*
