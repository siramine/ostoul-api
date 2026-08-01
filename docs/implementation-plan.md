# Implementation Plan — Close Gaps (post-I8 / O6)

Step-by-step backlog to finish intentional stubs, commercial skeletons, and web wiring holes after I0–I8 and O0–O6.

**Source of truth for status:** [roadmap.md](roadmap.md) (iteration headers).  
**This file:** ordered work, exit criteria, and per-step API / DB / UI notes.  
Update both when an iteration starts or finishes.

Related: [commercial](features/commercial.md) · [admin-real](features/admin-real.md) · [jwt-oidc-auth](features/jwt-oidc-auth.md) · [ops-exception-board](features/ops-exception-board.md) · web `src/lib/api/client.ts`

## Principles

1. One iteration = one outcome; do not mark `done` until **Exit** is true.
2. Prefer wiring existing API client methods before inventing new endpoints.
3. Keep stubs labeled in OpenAPI (`x-ostoul-status`) until side effects are real.
4. Commit I8 commercial files before starting I9 (untracked work is not “shipped”).
5. Feature docs under `docs/features/` for any iteration that adds tables, providers, or protocols.

## Dependency graph

```mermaid
flowchart LR
  P0[P0 CommitI8] --> I9[I9 TruthFresh]
  I9 --> I10[I10 OpsPolish]
  I9 --> I11[I11 NotifyOut]
  I10 --> I12[I12 OTAReal]
  I11 --> I12
  I9 --> I13[I13 IdentityEnt]
  I13 --> I14[I14 CommercialFull]
  I12 --> I15[I15 ScaleRealtime]
  I14 --> I15
```

---

## P0 — Commit & baseline `done`

**Goal:** Land I8 commercial work and a clean baseline before new iterations.

### Steps

1. **API:** Stage and commit untracked I8 files (`internal/billing`, `internal/gdpr`, `internal/auth/oidc.go`, `internal/auth/sso_login.go`, `commercial.go`, `000023_commercial_i8.sql`, catalog/SSO mutations, tests). ✅ `9c62373`
2. **Web:** Commit untracked billing / login / SSO / client / nav changes. ✅ `dd63f1b`
3. **Migrate:** Apply `000023_commercial_i8.sql` on local + CI Postgres; confirm GDPR worker starts with API. ✅ goose `version_id=23` on local Postgres
4. **Smoke:** Login password + SSO discover; `GET /billing/subscription`; create GDPR request → worker → `completed|held`. ✅ verified 2026-08-01 against docker stack
5. **Tag:** Confirm roadmap I8 Exit still holds; fix any broken wiring found in smoke. ✅ plan gate + GDPR terminal state

**Exit:** Both repos clean on mainline branch for I8; smoke passes; no commercial code left untracked.

---

## I9 — TruthFresh `done`

**Goal:** Docs and contracts match reality so stubs are honest and implementers do not rediscover drift.

**Workstream:** A (contracts & docs)

### Steps

1. **OpenAPI**
   - Retag SSO `POST …/test` and `…/sync` from `stub` → **implemented** (email-domain reconcile; not SCIM). ✅
   - Keep OTA lifecycle as `stub` with honest descriptions (status real; Traccar best-effort; ack → I12). ✅
   - Keep SCIM routes `planned`. ✅
   - Note poll-based nature on `/stream/alerts` and `/ws/fleet`. ✅
2. **`docs/api/implemented.md`**
   - Align OTA notes; add stream/alerts + ws/fleet rows; remaining-stubs table; SCIM → I13. ✅
   - Billing / SSO login / GDPR already listed from I8. ✅
3. **Stale prose**
   - `docs/architecture.md`: OIDC + Keycloak ADR-0009. ✅
   - `docs/api/overview.md`: OIDC/SSO implemented; stub list narrowed. ✅
   - `docs/features/live-ops.md`: stream/alerts + ws/fleet in scope (poll-based). ✅
   - `docs/features/admin-real.md`: Traccar command attempt vs ack stub. ✅
4. **CI check (optional):** skipped this iteration.

**Exit:** OpenAPI + `implemented.md` + architecture/overview/live-ops/admin-real agree with handlers; every remaining stub tagged.
---

## I10 — OpsPolish `done`

**Goal:** Close web holes where the API already exists; no new product surface.

**Workstreams:** O (web shell), K (catalog depth), H (alerts)

### Steps

#### 1. Job deep links & loading
- **Web routing** (`src/app/routing.ts`): add `/jobs/:id` → view `job` + `selectedJobId`. ✅
- **App:** while `job` loading, show spinner/skeleton instead of blank `content`. ✅
- **Nav:** add `job → jobs` to `PARENT_VIEW_LOOKUP`. ✅
- **History:** shareable job URL updates on open/close. ✅

#### 2. Exceptions → alert
- **Web:** `onOpenAlert(alertId)` navigates to alerts with `?alert=` (reuse existing alerts deep link). ✅

#### 3. Webhook delivery inspector
- **Web:** wire `api.listWebhookDeliveries(id)` into webhook list expand or detail drawer (API already exists). ✅

#### 4. DVIR template picker
- **Web:** call `api.listDVIRTemplates()` in DVIR form; replace free-text `templateId` with select (keep manual override only if needed). ✅
- **API (only if missing):** ensure list templates returns id + name for org. ✅ already present

#### 5. Alert rules & notes
- **Web:** wire `api.deleteAlertRule`; edit rule form if PATCH exists, else delete + recreate. ✅
- **API + Web:** persist alert notes (new `alert_notes` table or `alerts.notes` jsonb) — replace `listPrefs` localStorage notes. ✅
- Migration: `000024_alert_notes.sql` (or column on alerts). ✅

#### 6. Assign preflight & map fit
- **Web:** before assign, call `api.canAssign`; surface blockers in UI (reuse CanAssign payload). ✅
- **Web:** implement `MapView` `onFit` (fit bounds to filtered vehicles). ✅

#### 7. Small consistency fixes
- **SSO admin:** stop hardcoding “SCIM provisioning enabled”; show real `scim_base_url` / protocol fields. ✅
- **Geofences:** remove dead modal create path that throws, or redirect to map-draw CTA. ✅
- **Compliance:** remove or implement “Action is not available yet” fallbacks. ✅

**Exit:** `/jobs/:id` opens detail; exception row opens alert; webhook deliveries visible; DVIR uses templates; alert notes survive refresh; `canAssign` blocks bad assigns in UI; map fit works.

**Feature doc:** [ops-polish](features/ops-polish.md)

---

## I11 — NotifyOut `todo`

**Goal:** Outbound notification channels leave “noop / recorded” and deliver for real (email first, SMS second).

**Workstreams:** L (product domains), H (alerts)

### Steps

#### 1. Provider interfaces
- Implement `notifications.Sender` with:
  - `EmailSender` (SMTP or transactional API: Resend/Postmark/SES — pick one in feature doc).
  - `SMSSender` (Twilio or equivalent) — optional behind env.
- Config: `OSTOUL_EMAIL_*`, `OSTOUL_SMS_*`; unset → keep Noop + honest status.

#### 2. Wire into API process
- Inject Sender in `cmd/api/main.go` (or worker process if fan-out stays there).
- Notification worker: on alert/geofence/trip events, create in-app row **and** call Sender when user prefs / org settings request email.
- Driver messages: `channel=sms` → send via SMSSender; status `sent|failed` (not only `recorded`).

#### 3. Preferences (minimal)
- Table or columns: per-user `notify_email`, `notify_sms` (or org-level defaults).
- API: GET/PATCH prefs on `/auth/me` or `/users/{id}/notification-prefs`.

#### 4. Web
- Settings or profile: toggle email notifications.
- Inbox/job message: SMS option only if SMS configured (hide or disable with tooltip).
- Toast copy: remove “recorded until provider wired” when provider configured.

#### 5. Tests
- Unit: Sender mock; worker calls Sender on overspeed path.
- Integration: with Noop, status stays in-app only; with fake SMTP, message queued/sent.

**Exit:** Creating an overspeed alert can email a subscribed user when SMTP configured; SMS driver message reaches provider or fails with explicit error (not silent `recorded`).

**Out of scope:** push provider matrix (FCM/APNs) — defer to I15 or later.

**Feature doc:** [notify-out](features/notify-out.md).

---

## I12 — OTAReal `todo`

**Goal:** OTA campaign lifecycle drives real device firmware commands and progress, or is honestly scoped to Traccar custom commands with ack tracking.

**Workstreams:** K (catalog), E (devices)

### Steps

#### 1. Protocol decision (ADR)
- Write ADR: Traccar `custom` command as v1 firmware channel **vs** wait for native protocol.
- Document success criteria: device row transitions `pending → sent → succeeded|failed`.

#### 2. Campaign device state machine
- On start/resume/retry: enqueue per-device commands (existing `pushOtaFirmware` path).
- Persist command id / Traccar response on `ota_campaign_devices`.
- Pause/cancel: stop enqueueing; mark remaining `cancelled` (best-effort; cannot recall in-flight device flash).

#### 3. Progress ingest
- Consume Traccar webhook / command result events (or poll command status if webhook lacks it).
- Update device rows + campaign aggregate progress %.
- On all terminal: campaign `completed` / `failed`.

#### 4. Catalog honesty
- Remove “stub: no firmware push” from `mutations.go` once push + ack path is real.
- OpenAPI: retag OTA lifecycle `implemented`.

#### 5. Web
- OtaDetailView: remove stub empty-state copy; show per-device status from API.
- Disable start when plan lacks `ota` (already gated server-side; mirror in UI via billing entitlements).

**Exit:** Start campaign with Traccar token set → device rows leave `pending`; at least one success/fail path updates from device/command feedback; OpenAPI no longer marks OTA as stub.

**Feature doc:** [ota-real](features/ota-real.md) · ADR (new).

---

## I13 — IdentityEnt `todo`

**Goal:** Enterprise identity edges beyond OIDC browser login.

**Workstreams:** B (auth), K (catalog), C (tenancy)

### Steps

#### 1. JIT provisioning on SSO callback
- If IdP email maps to no `users` row: create user + `org_users` from connection defaults (role from claim or connection default).
- Audit log entry on provision.
- Feature flag / plan: Enterprise only.

#### 2. SCIM 2.0 (Users)
- Implement `GET/POST/PUT/PATCH/DELETE /scim/v2/Users` (Bearer token = org SCIM token).
- Map to `users` + `org_users`; deactivate on DELETE.
- OpenAPI: `planned` → `implemented`.
- Web: SSO admin — show SCIM base URL + generate/rotate token; drop false “enabled” copy (done in I10 if not already).

#### 3. Feature flags runtime
- Middleware or domain helper: `flags.Enabled(ctx, org, key)`.
- Gate at least 2 surfaces (e.g. OTA UI + experimental WS) from `feature_flags` table.
- Admin CRUD already exists; document key naming.

#### 4. Optional: SAML browser login
- Only if a tenant requires it; otherwise leave `protocol=saml` rejected with clear 400.
- If in scope: ACS endpoint + assertion parse library; ADR.

#### 5. Token denylist (lightweight)
- Redis-or-Postgres denylist for logout / revoke-all; check in JWT middleware.
- Prefer Postgres if Redis stays removed (I7 decision).

**Exit:** New SSO user can land without pre-seeded row; SCIM create user visible in Users list; at least one runtime feature flag gates a handler; logout invalidates token before expiry.

**Feature doc:** [identity-ent](features/identity-ent.md) · ADR if SAML chosen.

---

## I14 — CommercialFull `todo`

**Goal:** Billing and GDPR leave skeleton depth.

**Workstreams:** L (billing), K (GDPR)

### Steps

#### 1. Billing provider
- ADR: Stripe (Checkout + Customer Portal) vs manual plan admin only.
- Tables: `subscriptions` already exists — add `provider_customer_id`, `provider_subscription_id`, period ends.
- Webhooks: `POST /billing/stripe/webhook` (signature verify) → sync plan on tenant.
- APIs: `POST /billing/checkout-session`, `POST /billing/portal-session` (or admin `PATCH /tenants/{id}/plan` for manual ops).

#### 2. Web billing
- BillingView: Upgrade / Manage billing CTAs when Stripe configured.
- Show period end, cancel-at-period-end, entitlement list (existing).
- Hide CTAs when provider unset (ops sets plan in DB).

#### 3. GDPR export artifact
- Export: zip or JSON file in object storage (`internal/platform/storage`); store path on request.
- `GET /gdpr/requests/{id}/download` (admin, once completed).
- Erase: expand anonymization to drivers, positions PII fields, messages as listed in feature doc (legal review checklist).
- Web: GDPR list row → download when `completed`.

#### 4. Entitlement consistency
- Gate SSO **login** discover/start for orgs without `sso` plan (today only admin CRUD create is gated) — product decision: allow login if connection exists vs hard gate.
- Document decision in commercial feature doc.

**Exit:** Tenant can change plan via provider or documented admin path; GDPR completed request yields downloadable export; erase covers agreed tables.

**Feature doc:** update [commercial](features/commercial.md) or add [commercial-full](features/commercial-full.md).

---

## I15 — ScaleRealtime `todo` (optional / later)

**Goal:** Production-scale telemetry and notify push; pull from Deferred only what ops needs.

**Workstreams:** F, M, L

### Steps (pick subset per release)

1. **True push fan-out:** Kafka (or LISTEN/NOTIFY) → SSE/WS subscribers; stop 2–3s poll loops for positions/alerts.
2. **Traccar position backfill:** poll `GET /api/positions` for gap fill ([traccar-position-ingestion](features/traccar-position-ingestion.md)).
3. **TimescaleDB:** execute ADR-0008 migration path if position volume requires it.
4. **Push notifications:** FCM/APNs provider behind `notifications.Sender`.
5. **Generated clients:** OpenAPI → `api/` packages.
6. **Break-glass admin:** cross-tenant support role (security review required).

**Exit:** Per chosen subset — e.g. SSE subscribers receive position events within 1s of ingest without polling; or Timescale cutover runbook executed on staging.

**Feature docs:** per subset.

---

## Suggested build order (summary)

| Order | ID | Outcome | Effort (relative) |
|-------|-----|---------|-------------------|
| 0 | P0 | Commit I8 baseline | S | **done** |
| 1 | I9 | Docs/OpenAPI truth | S | **done** |
| 2 | I10 | Web polish on existing APIs | M | **done** |
| 3 | I11 | Email (+ SMS) delivery | M |
| 4 | I12 | OTA ack lifecycle | L |
| 5 | I13 | SCIM + JIT + flags + denylist | L |
| 6 | I14 | Stripe + GDPR files | L |
| 7 | I15 | Realtime / Timescale / push | XL |

S ≈ days · M ≈ ~1 week · L ≈ multi-week · XL ≈ program.

---

## Per-iteration checklist (definition of done)

Copy into the PR:

- [ ] Roadmap iteration tag → `doing` then `done`
- [ ] Feature doc status ≥ `implemented` (if required)
- [ ] OpenAPI + `implemented.md` updated; stubs retagged
- [ ] Migration numbered and reversible down where practical
- [ ] API tests and/or web smoke for Exit criteria
- [ ] No Traccar imports outside `internal/traccar`
- [ ] Web: no new localStorage-only persistence for server entities
- [ ] This plan: step notes updated if scope changed

---

## Explicitly not in this plan

Remains in roadmap **Deferred** unless pulled into I15:

- Multi-cluster Kafka / schema registry
- Partner public API versioning policy beyond `/api/v1`
- Full i18n / a11y audit
- HOS/ELD, route optimization solver, dedicated reporting hub (new product — separate roadmap epic if needed)

---

## Tracking

| Iteration | Feature doc | ADR |
|-----------|-------------|-----|
| P0 | — | — (**done**) |
| I9 | — | — (**done**) |
| I10 | `features/ops-polish.md` | — |
| I11 | `features/notify-out.md` | optional provider ADR |
| I12 | `features/ota-real.md` | OTA/Traccar channel |
| I13 | `features/identity-ent.md` | SAML if pursued |
| I14 | `features/commercial-full.md` | billing provider |
| I15 | per subset | Timescale if executing |
