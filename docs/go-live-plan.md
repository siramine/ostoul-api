# Ostoul go-live plan

Ordered engineering + ops checklist to take **ostoul-api** + **ostoul-web** from the current local/pilot stack to a production (or private pilot) deployment.

Related: [roadmap](roadmap.md) · [go-live feature gaps](go-live-feature-gaps.md) · [deploy](deploy.md) · [architecture](architecture.md) · [scale-500](features/scale-500.md) · [scale-hard](features/scale-hard.md) · [jwt-oidc-auth](features/jwt-oidc-auth.md) · web `README.md` · compose `deploy/docker/docker-compose.yml`

**Status of product code:** roadmap iterations **I0–I15** are `done`. This plan is about **shipping safely**, not building missing product surface. Product-vs-ops gap inventory (primary bar: Tier **C — Public SaaS**): [go-live-feature-gaps.md](go-live-feature-gaps.md).

**Current blockers (as of 2026-08-08):** **Public-SaaS Foundation (Tier C product) largely closed in code** — see [go-live-feature-gaps.md](go-live-feature-gaps.md) and [assessment §18.14](OSTOUL_FEATURE_PROGRESS_ASSESSMENT.md#1814-recommended-next-implementation-milestone). Remaining for **public launch go/no-go**: staging VPS TLS/HSTS + smokes, live Stripe keys/ops, SLO scrape/on-call, optional HttpOnly cookie migration (CSP + 401→login accepted interim). Pilot-Trust **A1–A10** closed on **local compose**; **API + web CI green**.

---

## 0. Decide the go-live tier

Do this first — scope and acceptance criteria differ.

| Tier | Audience | Minimum bar |
|------|----------|-------------|
| **A — Private pilot** | One known org, VPN / IP allowlist, operators you trust | Real secrets, no weak seed logins, TLS at edge, backups, health probes, green unit tests, smoke path |
| **B — Limited production** | Paying / real customers, small fleet (&lt;100 devices) | Tier A + green full CI, CORS/WS origin, rate limits on auth, monitoring/alerts, retention jobs, prod map tiles, incident runbook |
| **C — Public SaaS** | Self-serve signup, internet-facing | Tier B + hardened auth (prefer HttpOnly cookies or strict CSP), Stripe live mode, OIDC/SCIM as sold, load gate at target scale, SLOs, on-call |

**Exit (this phase):** Written decision: tier **A / B / C**, target device count, target region(s), cutover date, owner for each phase below.

---

## 1. Freeze scope and open a release branch

1. Tag current `master` on both repos (e.g. `pre-prod-baseline`).
2. Open `release/go-live` (or `release/v0.2.0`) on **ostoul-api** and **ostoul-web**; only go-live fixes merge in.
3. Stop merging feature work into the release branch until Phase 11 cutover.
4. Inventory open Deferred items (roadmap) and mark each **in** or **out** for this go-live:
   - Multi-cluster Kafka / schema registry → **out** (single broker OK for pilot)
   - Admin cross-tenant break-glass → **out** unless multi-tenant ops required
   - FCM/APNs push → **out** (email/SMS optional via I11)
   - Generated OpenAPI clients → **out**
   - Full a11y audit → **out** for Tier A; schedule for Tier C

**Exit:** Release branches exist; Deferred in/out list agreed; no new feature PRs on release.

---

## 2. Make CI green (blocking)

API CI on `master` has been failing: **lint**, **integration**, **boundaries** (unit `test` job passes). Web CI is green (typecheck → test → build).

### 2.1 Integration job — Timescale, not plain Postgres

`.github/workflows/ci.yml` uses `postgres:16-alpine`. App migrations require Timescale (`000030_positions_hypertable.sql`, compose image `timescale/timescaledb:2.17.2-pg16`).

- [x] Change the `integration` service image to `timescale/timescaledb:2.17.2-pg16` (or pin the same major as compose).
- [x] Pass `shared_preload_libraries=timescaledb` if the image does not set it by default under GitHub Actions options. *(Timescale image entrypoint sets this; CI image matched compose.)*
- [x] Confirm `go test -tags=integration ./test/integration/...` passes locally against Timescale. *(CI integration job green 2026-08-08 with absolute `OSTOUL_MIGRATIONS_DIR`)*

### 2.2 Boundaries — allow `cmd/ingest-http`

`scripts/check-traccar-boundary.sh` allows Traccar imports from `cmd/api`, `cmd/ingest-http`, `cmd/seed`, `cmd/simulate`. Production webhook path is `cmd/ingest-http`, which legitimately wires `internal/traccar`. The script also fails if `/internal/traccar/webhook` is mux-registered outside `cmd/ingest-http`.

- [x] Add `! -path '*/cmd/ingest-http/*'` (and any other approved composition roots) to the cmd exclusion list.
- [x] Re-run `make check-boundaries` / CI job until green.

### 2.3 Lint

- [x] Run `golangci-lint` locally (same as CI: `golangci/golangci-lint-action` latest).
- [x] Fix `errcheck` / `ineffassign` (and any other reported issues) on the release branch — do not disable linters wholesale. *(2026-08-08: green on master; restored default excludes + fixed real Rollback/ineffassign/shadowed-err)*
- [ ] Optionally pin golangci-lint version in CI so “latest” does not break the release window.

### 2.4 Web CI stay green

- [x] `npm run typecheck && npm test && npm run build` on release branch. *(CI sets `VITE_API_BASE` / `VITE_API_BASE_URL` for production Vite guard — green 2026-08-08)*
- [x] Keep web workflow as gate on PR merge.

### 2.5 Optional but recommended before Tier B+

- [ ] Add a minimal smoke workflow or make target that hits `/health` + login after compose-up (even if manual for Tier A).
- [ ] Consider ESLint on web (currently none) before Tier C.

**Exit:** Latest GitHub Actions run on both repos is **success** for all jobs on the release branch.

---

## 3. Remove or gate demo data from production migrations

**Risk:** Migrations insert known accounts with bcrypt for password `password`:

| Migration | What it seeds |
|-----------|----------------|
| `migrations/000004_seed.sql` | Tenant `org_atlas`, `dispatcher@atlas-transport.ma` |
| `migrations/000011_scale_hard_i7.sql` | `viewer@…`, `admin@…` (+ org_users rows) |
| `migrations/000012_phase4.sql` | SSO seed row tied to dispatcher email |
| `migrations/000020_dispatch_jobs.sql` | Demo jobs `job_demo_*` for atlas org |

`cmd/seed` / `make seed` / `make seed-heavy` are **fine** for local/load — they must **not** run in prod. The problem is **goose Up on every fresh DB**.

### 3.1 Required code/data changes

Pick one strategy (prefer A):

**A — Split seeds out of schema migrations (recommended)**

- [x] New migration (or rewrite strategy for fresh installs): keep schema; move INSERTs for atlas users/demo jobs into `cmd/seed` only (or `migrations/dev/` never applied in prod).
  - Forward-only: `000040_purge_dev_seed_logins.sql` deletes known seed IDs after historic Ups; `cmd/seed` recreates local demo logins.
- [x] For **already-applied** DBs: ship a forward migration that **deletes** seed users/memberships/demo jobs — plus one-shot `scripts/purge-dev-seed.sql` / `make purge-dev-seed` / `ostoul-bootstrap -purge-dev-seed`.
- [x] Document: production bootstrap creates the first Admin via a controlled path (see Phase 10), never via migration.

**B — Env-gated seed (acceptable for Tier A if migrate is controlled)**

- [ ] Ensure production never applies seed SQL (separate migrate path / omit seed files from the prod image). *(superseded by A forward purge for Pilot-Trust Gate A1)*
- [x] Verify `deploy/docker/Dockerfile.api` does not need `ostoul-simulate` in the **prod** image (`prod` target omits it; `dev` target + compose profile `sim` keep it).

### 3.2 Demo tooling must not run in prod

- [ ] Do not run `make seed`, `make seed-heavy`, `make simulate*`, compose profile `sim`.
- [ ] Disable Traccar `DATABASE_REGISTER_UNKNOWN=true` in prod (compose sets this for local sim — devices must be explicit).
- [ ] Remove Kafka UI (`kafka-ui` service) from prod compose/deploy, or bind to private network only.
- [ ] Keycloak compose profile uses `start-dev` + admin/admin — **do not** use that for prod IdP (use managed Keycloak/Auth0/Entra).

**Exit:** Fresh migrate on an empty DB with prod settings creates **zero** loginable seed users; purge script documented for existing DBs; simulate binary absent from prod image.

---

## 4. Secrets, config, and environment contract

### 4.1 Strengthen production config guards

Today `config.Load` rejects weak JWT when `OSTOUL_ENV=production`, and rejects empty/`dev-webhook-secret` Traccar webhook secrets when Traccar is enabled and `OSTOUL_ENV != development` (A2). Remaining guards below.

- [x] Set `OSTOUL_ENV=production` on **all** runtime processes: `api`, `ingest-http`, `ingest`, `worker` (prod compose).
- [x] Extend remaining production guards (recommended):
  - [x] Reject empty / short JWT secret (e.g. &lt; 32 bytes).
  - [x] Reject `OSTOUL_TRACCAR_WEBHOOK_SECRET` empty or equal to `dev-webhook-secret` when Traccar enabled and `OSTOUL_ENV != development`.
  - [x] Reject `sslmode=disable` in `OSTOUL_DATABASE_URL` (or require `OSTOUL_ALLOW_INSECURE_DB=true` break-glass).
  - [x] Prefer `OSTOUL_AUTO_MIGRATE=false` in production; migrate via `ostoul-migrate` / Job before rollout (rejects `true` unless `OSTOUL_ALLOW_AUTO_MIGRATE=true`).
  - [x] Default log level `info` (not `debug`) in production (debug coerced to info).
- [x] Document every env var in a **prod** `.env.production.example` (do not commit secrets). Sync gaps from `.env.example` (Stripe vars exist in code but are missing from `.env.example`).

### 4.2 Required secrets checklist (generate unique values)

| Secret / config | Used by | Notes |
|-----------------|---------|--------|
| `OSTOUL_JWT_SECRET` | api | Cryptographically random; rotate plan documented |
| `OSTOUL_DATABASE_URL` | api, ingest-http, ingest, worker, migrate | TLS (`sslmode=require` or verify-full); strong DB password; not `ostoul:ostoul` |
| `OSTOUL_TRACCAR_WEBHOOK_SECRET` | ingest-http + Traccar `FORWARD_HEADER` | Must match exactly |
| `OSTOUL_TRACCAR_API_TOKEN` (or email/password mint) | api / OTA / backfill / device commands | No default admin/admin in prod |
| Kafka credentials / mTLS | all eventbus clients | If broker is not private-network-only PLAINTEXT |
| `OSTOUL_EMAIL_*` | worker notifications | Required if email alerts sold |
| `OSTOUL_SMS_TWILIO_*` / `OSTOUL_SMS_FROM` | worker | Optional; unset → SMS stays failed/noop |
| `OSTOUL_VAPID_PUBLIC_KEY` / `OSTOUL_VAPID_PRIVATE_KEY` / `OSTOUL_VAPID_SUBJECT` | api + worker | Optional Web Push; unset → in_app/email only (IPC W8) |
| `OSTOUL_S3_*` | POD / GDPR / uploads | Prefer S3 over local disk in prod |
| `OSTOUL_STRIPE_SECRET_KEY` / webhook secret / price IDs / success-cancel-portal URLs | api billing | Live keys only for Tier C; URLs must be **prod web origin**, not `localhost:5173` |
| `OSTOUL_OIDC_ISSUER` / `OSTOUL_OIDC_AUDIENCE` | api SSO | Empty = local JWT only; set for enterprise SSO |
| Web `VITE_MAP_STYLE_URL` | web build-time | Commercial/self-hosted tiles for Tier B+ |
| Web `VITE_API_BASE` | web | Prefer `/api/v1` behind same-origin nginx |
| Web `VITE_API_BASE_URL` | SCIM URL helper in `App.tsx` | **Must** be set in prod build — otherwise falls back to `http://localhost:8080/api/v1` |

### 4.3 Process topology (do not collapse for prod)

Production needs the same roles as compose:

| Process | Role | Ports (typical) |
|---------|------|-----------------|
| `ostoul-api` | Product HTTP API, SSE/WS; metrics on `OSTOUL_METRICS_ADDR` | `:8080`, metrics `:2112` |
| `ostoul-ingest-http` | Traccar webhook + raw Kafka consumers + Bridge | `:8083`, metrics `:2113` |
| `ostoul-ingest` | Outbox → Kafka relay | metrics `:2114` |
| `ostoul-worker` | Domain consumers (scale replicas) | metrics `:2115` |
| `ostoul-migrate` | One-shot schema apply | — |
| Timescale Postgres | System of record + hypertables | `:5432` private |
| Kafka | `ostoul.events`, `.dlq`, `ostoul.positions.raw`, `.raw.dlq` | private |
| Traccar | Protocol/ingest only | device ports + admin private |
| `ostoul-web` (nginx) | SPA + `/api/` reverse proxy | `:80`/`:443` |

Topics must exist before traffic (compose `kafka-init` creates them — replicate in prod with equivalent partitions; local uses 24 for events/raw).

**Exit:** Secret store populated (Vault / cloud SM / sealed `.env` on host); prod config guards merged; `.env.production.example` reviewed; Stripe/OIDC/S3 URLs point at prod hosts.

---

## 5. Build the production deploy path

There is **no** k8s/Helm/Terraform and no `DEPLOY.md` today — only `deploy/docker/`.

### 5.1 Choose hosting shape

Pick one and document it in [`docs/deploy.md`](deploy.md) (VPS runbook exists; finish prod compose + `.env.production.example`):

1. **Hardened Docker Compose on a VM** (fastest for Tier A; **chosen default** in [deploy.md](deploy.md)) — `deploy/docker/docker-compose.prod.yml`: no seed/sim/kafka-ui, prod env files, no published DB/Kafka ports to public internet, Traefik/Caddy/nginx TLS terminator in front of `web`.
2. **Container platform** (ECS/Cloud Run/Fly/K8s) — same images, managed Postgres (Timescale-compatible), managed Kafka or Redpanda, object storage for uploads.

### 5.2 Images

- [x] Prod API Dockerfile target: build `api`, `ingest`, `ingest-http`, `worker`, `migrate`, `bootstrap` — **omit** `ostoul-simulate` (`prod` default; `dev` target for sim).
- [ ] Web: existing multi-stage `ostoul-web/Dockerfile` (Node 22 build → `nginx:1.27-alpine`).
- [ ] Pin image digests / tags for Postgres (`timescale/timescaledb:2.17.2-pg16`), Kafka, Traccar, nginx.
- [ ] Never bake secrets into images; pass at runtime.

### 5.3 Networking & TLS

- [ ] Public: HTTPS to web (and optionally API if split). Terminate TLS at edge (Caddy/nginx/ALB).
- [ ] Private: Postgres, Kafka, Traccar admin, metrics ports, ingest-http webhook path.
- [ ] Expose Traccar device protocol ports only as needed (or via VPN/private link).
- [ ] Traccar `FORWARD_URL` → internal `http://ingest-http:8083/internal/traccar/webhook` with matching secret header.
- [ ] Web nginx already proxies `/api/` → `api:8080` and `/health` → API; keep **same-origin** API to avoid CORS for the SPA.

### 5.4 Health, readiness, restarts

| Endpoint | Service | Use |
|----------|---------|-----|
| `GET /health` or `GET /api/v1/health` | api | Liveness |
| `GET /ready` or `GET /api/v1/ready` | api | Postgres ping — **use for API deploy readiness** |
| `GET /health` | ingest-http | Liveness |
| `GET /ready` | ingest-http | Postgres + Kafka dial — **use for ingest readiness** |
| `GET /metrics` | api `:2112`, ingest-http `:2113`, ingest `:2114`, worker `:2115` | Prometheus scrape (**private** `OSTOUL_METRICS_ADDR`; not on public API mux) |

Gaps to close:

- [x] Add API `/ready` (DB) — Pilot-Trust A3.
- [ ] Configure orchestrator: restart policies, depends_on/healthchecks equivalent to compose.
- [ ] Do not route public traffic to ingest-http except Traccar (prefer network policy / private DNS).
- [ ] Keep metrics ports off the public internet (private network / security group).

### 5.5 Migrations in deploy

- [x] Job/init container: `ostoul-migrate` (or `make migrate`) **before** starting api/workers (`migrate` service + `depends_on` in prod compose).
- [x] `OSTOUL_AUTO_MIGRATE=false` on long-running processes.
- [ ] Backup DB **before** migrate on existing environments.

**Exit:** `docs/deploy.md` exists with exact commands; `docker-compose.prod.yml` (or platform manifests) reviewed; TLS cert issued; private ports not world-reachable; migrate-before-start verified on a staging VM.

---

## 6. Security hardening (application)

### 6.1 API

- [x] **CORS:** Allowlist via `OSTOUL_CORS_ALLOWED_ORIGINS` (defaults to `OSTOUL_WS_ALLOWED_ORIGINS`). Empty list emits no CORS headers (same-origin nginx). Split-origin pilots must set prod web origin(s).
- [x] **WebSocket origin:** `OriginPatterns` from allowlist; `InsecureSkipVerify` removed. Production requires `OSTOUL_WS_ALLOWED_ORIGINS`.
- [x] **Rate limits:** Public tracking links (`PublicTrackLimiter`: 60/min) + login/SSO (`AuthLoginLimiter`, default 10/min → 429). Login rejects non-`active` `users.status`.
- [ ] **JWT denylist** already exists (I13) — verify logout path in smoke tests.
- [ ] Confirm RBAC: Viewer cannot mutate; Admin/Dispatcher paths match sold roles.
- [ ] API keys: hashed at rest; rotate procedure documented.
- [x] Webhook secret required when Traccar enabled outside development (A2).

### 6.2 Web

- [x] Add **ErrorBoundary** around `<App />` in `src/main.tsx` (uncaught render → recovery UI, not white screen).
- [x] nginx security headers in `nginx.conf` (or edge): `Content-Security-Policy` (allow MapLibre/map tile hosts), `X-Frame-Options` / `frame-ancestors`, `Referrer-Policy`, `X-Content-Type-Options`, HSTS at TLS terminator.
- [x] Fix SCIM / API base: production Vite build **requires** `VITE_API_BASE` + `VITE_API_BASE_URL` (Dockerfile build-args; `vite.config.ts` fails build if unset in `mode===production`). Optional `VITE_MAP_STYLE_URL`.
- [ ] Update i18n/form placeholders that advertise `localhost` SCIM/OIDC URLs (`src/i18n/locales/*.json`, `src/lib/forms/specs.ts`) to prod examples or generic placeholders.
- [x] JWT query string: API accepts `?access_token=` **only** on SSE `/stream/*` and `/ws/fleet` (A6). JWT in `localStorage` remains acceptable for Tier A; Tier C needs HttpOnly cookies or strict CSP + XSS review.
- [ ] Public tracking pages (`/t/:token`): set sensible meta robots if pages are customer-facing; ensure rate limit + token entropy adequate.
- [ ] Remove or quarantine prototype leftovers (`Ostoul.dc.html`, `support.js`) from prod build context if still shipped.

### 6.3 Traccar

- [ ] Change default Traccar admin credentials.
- [ ] `DATABASE_REGISTER_UNKNOWN=false` (or tight regex) in production.
- [ ] Restrict Traccar UI to private network / VPN.
- [ ] Confirm forward retry settings sized for outage budget (compose has retry limit 3000 for ~100 pos/s).

**Exit:** Security items for the chosen tier checked off; WS origin allowlist merged; login rate limit merged; nginx headers live on staging.

---

## 7. Data durability, retention, and backups

### 7.1 Postgres / Timescale

- [x] Automated backups (snapshots + logical) with tested restore — **script + local compose drill recorded** in [deploy.md](deploy.md) §9; keep provider weekly snapshots + cron on VPS.
- [ ] Retention: positions hypertable retains **90d** (mig `000030`) — confirm product/compliance needs; adjust if contracts differ.
- [x] Repo schedule path for `prune-telemetry`: Compose profile `ops` one-shot + hourly cron/systemd in [deploy.md](deploy.md) §9.2; defaults published outbox **12h**, `processed_events` **72h** (≥ `ostoul.events` 24h + lag), webhook audit **24h**; age indexes in mig `000094`.
- [ ] On the target VPS, install the hourly host timer/cron, confirm one successful run, and alert on non-zero exit or ops-table age past retain + 6h (see `deploy/prometheus/alerts.yml`).
- [ ] Monitor disk: hypertables + Kafka topic bytes/free space. Compose now uses a 24h / 1 GiB-per-partition broker fallback; topic-specific limits are in §7.3.
- [x] `synchronous_commit=on` (compose already uses prod-like durability for load gates).

### 7.1b Traccar history (P0-3)

- [x] Repo: pin `traccar/traccar:6.6` (local + prod); `scripts/traccar-clear-history.sh` for H2 stop/purge/(optional compact) and MySQL online mode; default retain **2 days**; docs in [deploy.md](deploy.md) §9.4.
- [ ] On the target VPS, run a dry-run inventory, then a real purge in a quiet window; install daily cron; record logical rows vs `du` before/after (DELETE ≠ file shrink on H2 without COMPACT).

**Backup / restore drill (staging — document result in deploy log):**

```bash
# Preferred: runnable script (local compose or prod compose)
make backup-restore-drill
# COMPOSE_FILE=deploy/docker/docker-compose.prod.yml COMPOSE_ENV_FILE=/opt/ostoul/.env \
#   bash scripts/backup-restore-drill.sh

# Manual equivalent:
STAMP=$(date -u +%Y%m%dT%H%M%SZ)
docker compose exec -T postgres pg_dump -U ostoul ostoul | gzip > "/opt/ostoul/backups/ostoul-$STAMP.sql.gz"
createdb -U ostoul ostoul_restore_drill
gunzip -c "/opt/ostoul/backups/ostoul-$STAMP.sql.gz" | psql -U ostoul ostoul_restore_drill
# Smoke: SELECT count(*) FROM tenants; SELECT email FROM users LIMIT 5;
# Drop scratch; keep dump ≥14d + weekly VPS snapshot.
```

Record: dump path, restore duration, who signed off, any migration drift notes. See also [deploy.md](deploy.md) §9 backups (restore drill log table).

### 7.2 Object storage

- [ ] POD photos, GDPR export artifacts: configure `OSTOUL_S3_*` (not only `OSTOUL_STORAGE_LOCAL_DIR`).
- [ ] Bucket policies: private; lifecycle rules for exports if required.
- [ ] Backup strategy for S3 (versioning / cross-region) per compliance.

### 7.3 Kafka

- [x] Repo config bounds existing/new topics through `kafka-init`: raw **12h / 1 GiB per partition**, events **24h / 1 GiB per partition**, each DLQ **7d / 512 MiB per partition**. At 24/24/6/6 partitions the nominal topic inventory budget is **54 GiB**, plus active/internal segments and headroom.
- [ ] On the target VPS, run `kafka-init`, capture `kafka-configs --describe` for all four topics and `kafka-log-dirs` on **`kafka:29092`**, then confirm aged segments are reclaimed. Repo configuration alone does not prove the live broker was updated.
- [ ] Disk alerts on broker.
- [ ] DLQ operator path known: Admin API `GET/POST /api/v1/admin/dlq` and `cmd/dlq` (`list|replay|discard`) — document who may replay.
- [ ] Replication: single-node KRaft is OK for Tier A only; Tier B+ needs multi-broker or managed Kafka.

**Exit:** Backup + restore drill completed once (local compose recorded 2026-08-08; re-run on staging VPS before cutover); P0-0 baseline captured; live Kafka retention verified; prune job scheduled; retention numbers written into `docs/deploy.md`.

---

## 8. Observability and on-call

- [ ] Scrape Prometheus metrics from api / ingest-http / ingest / worker (private network).
- [ ] Dashboards for gates from [scale-500](features/scale-500.md):
  - `ostoul_raw_webhook_processed_total`
  - `ostoul_raw_webhook_consumer_lag`
  - `ostoul_traccar_webhook_enqueue_duration`
  - `ostoul_position_pipeline_delay`
  - `ostoul_ingest_outbox_pending`
  - `ostoul_worker_consumer_lag`
  - stage durations `ostoul_ingest_stage_duration`
- [x] Alerts (minimum) — **stubs shipped:** [`deploy/prometheus/alerts.yml`](../deploy/prometheus/alerts.yml) (ready/up, lag, outbox, DLQ/errors, disk, cert). Wire + fire in chaos test still open (VPS).
  - ingest-http `/ready` failing
  - consumer lag above gate thresholds for N minutes
  - DLQ depth growing
  - API 5xx rate
  - Postgres disk / connections
  - certificate expiry
- [ ] Centralized logs (JSON) with request trace ids (I7).
- [ ] Error monitoring on web (Sentry or equivalent) — recommended Tier B+.
- [ ] Uptime check on public HTTPS + `/health`.

**Exit:** Staging scrape works; at least one alert fires in a chaos test (stop Kafka briefly, confirm lag alert); on-call contact listed in `docs/deploy.md`. Stub rules + runbook pointers: [deploy.md](deploy.md) §13.1.

---

## 9. Integrations to configure before traffic

Complete only what the tier sells.

| Integration | Config | Smoke test |
|-------------|--------|------------|
| **Traccar → Ostoul** | Enabled + secret + forward URL | Device fix appears in `vehicle_current_state` / live map within ~1–5s |
| **Email** | SMTP host/port/user/pass/from | Trigger overspeed (or test notify) → inbox |
| **SMS** | Twilio SID/token/from | Explicit send or documented “SMS off” |
| **OIDC/SSO** | Issuer + audience; IdP client redirect URIs = prod web | Discover → start → callback → `/auth/me` |
| **SCIM** | Base URL = prod API; bearer/API key as designed | Create user appears in org |
| **Stripe** | Live/test keys, webhook endpoint URL, price IDs, success/cancel/portal URLs | Checkout + webhook updates plan **or** admin `PATCH /billing/plan` for Tier A |
| **S3** | Bucket + credentials | Upload POD / download GDPR artifact |
| **Map tiles** | `VITE_MAP_STYLE_URL` at **build** time | Map renders without OpenFreeMap if policy requires |
| **Reports / schedules** | Worker running; timezone known | Scheduled report job runs or manual export downloads |

**Exit:** Integration matrix filled with pass/fail; failures either fixed or explicitly deselected for this go-live.

---

## 10. First-tenant bootstrap (no seed users)

Replace atlas seed with a controlled bootstrap:

1. [x] Migrate empty DB (no seed logins) — `000040_purge_dev_seed_logins.sql`.
2. [x] Create first tenant + Admin user via agreed path:
   - [x] one-shot operator CLI: `cmd/bootstrap` / `make bootstrap` (also `ostoul-bootstrap` in API image),
   - temporary break-glass bootstrap flag removed after first user, **or**
   - SSO JIT with a pre-created tenant row.
3. [ ] Set plan entitlement (`Enterprise` / sold plan) via admin billing path or Stripe. *(CLI `-plan` sets initial plan)*
4. [ ] Invite operators (Dispatcher/Viewer) — do not share a shared password.
5. [ ] **Password reset:** not implemented for Pilot-Trust. Controlled pilots are **Admin-provisioned** (`make bootstrap` / `ostoul-bootstrap`, then UI invite with empty password + Admin sets credentials, or operator issues a known temporary password out-of-band). Self-serve forgot-password is Tier C (D2).
6. [ ] Run product **Onboarding** checklist in UI (`OnboardingView` / `GET /api/v1/onboarding`):
   - org profile → vehicles → drivers → devices → assign → verify positions → alert rules → sites/geofences → invite users → reports → go-live score.
7. [ ] Install real devices (Install workflow) — Traccar unique IDs mapped; `DATABASE_REGISTER_UNKNOWN` off.
8. [ ] Confirm live map SSE/WS (LISTEN/NOTIFY wake, I15) with poll fallback.
9. [ ] Configure alert rules, geofences, notification channels.
10. [ ] Rotate any bootstrap credentials; disable bootstrap path.

**Exit:** At least one real Admin can log in; onboarding `ready` (or consciously dismissed); ≥1 vehicle showing a fresh position from a real (or approved pilot) device.

---

## 11. Pre-production validation

### 11.1 Functional smoke (staging, prod-like config)

**Pilot-Trust minimum path (login → live position → trip → alert → job PoD):**

```bash
# Health / ready
curl -fsS http://localhost:8080/health
curl -fsS http://localhost:8080/ready

# Login (Admin-provisioned or local seed user)
TOKEN=$(curl -fsS -X POST http://localhost:8080/api/v1/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"email":"…","password":"…"}' | jq -r .accessToken)

# Live positions
curl -fsS -H "Authorization: Bearer $TOKEN" http://localhost:8080/api/v1/vehicles/positions | jq '.items|length'

# Trips + alerts (expect 200; empty list OK if no telemetry yet)
curl -fsS -H "Authorization: Bearer $TOKEN" 'http://localhost:8080/api/v1/trips?limit=5' | jq .
curl -fsS -H "Authorization: Bearer $TOKEN" 'http://localhost:8080/api/v1/alerts?limit=5' | jq .

# Jobs / PoD path: list jobs; open one with stops; confirm POD upload endpoint reachable for assigned driver/dispatcher
curl -fsS -H "Authorization: Bearer $TOKEN" 'http://localhost:8080/api/v1/jobs?limit=5' | jq .
```

UI checklist: Login → Live Map (SSE/WS) → Trips playback → Alerts ack → Jobs → stop PoD.

**Local compose smoke (2026-08-08):** `make smoke-pilot` with bootstrap Admin `admin@pilot-trust.ma` → health/ready/login/positions/trips/alerts/jobs **PASS** (empty fleet gaps expected). Atlas seed path (`dispatcher@` after `make seed-heavy`) → positions **500**, trips/alerts/jobs **200**, query-token on `/fleets` → **401**. Scripts: `scripts/smoke-pilot.ps1` / `.sh`.

**Local compose smoke (2026-08-07):** `/health` + `/ready` OK; login as `driver@atlas-transport.ma`; positions/trips/alerts/jobs 200; job PoD POST 201; `?access_token=` on `/fleets` → 401. *(Running container may lag behind uncommitted A7 middleware until api image rebuild.)*

Checklist:

- [ ] Login / logout / `/auth/me` restore
- [ ] Org switch / RBAC (Viewer 403 on mutation)
- [ ] Live map positions + history deep links
- [ ] Trip list / playback
- [ ] Alert create → ack/resolve + email if configured
- [ ] Dispatch job assign → POD upload
- [ ] Device command (reboot/configure) when Traccar token set
- [ ] Webhook delivery log (outbound) if used
- [ ] Public tracking link open + rate limit
- [ ] GDPR export request reaches downloadable artifact (if sold)
- [ ] i18n: en / fr / ar smoke on login + one ops screen
- [ ] Billing: status badge honest; `past_due`/canceled cannot hit core APIs; checkout `?checkout=success|cancel` notice

### 11.2 Scale gate (if Tier B+ or pilot ≥ ~100 devices)

Follow [scale-500](features/scale-500.md) on **staging** (never against prod customer DB with `seed-heavy`):

```text
make staging-a10
# or EXECUTE on staging host:
# OSTOUL_STAGING_A10_EXECUTE=1 make staging-a10
# = compose-down → compose-up → seed-heavy → compose-sim-heavy → make load-acceptance
# Uses local/dev compose + sim profile (prod compose has no simulate binary).
```

Gates (steady state): ≥100 pos/s processed, 0 process/DLQ/enqueue errors, lag/outbox under documented thresholds, pipeline delay avg &lt; 5s.

**Local A10 (2026-08-08):** **PASS** — 900s window, rate **100.0/s**, errors/dlq **0**, enqueue_avg **42.2ms**, lag **0**, outbox **0**, worker_lag **2**, pipeline_delay_avg **4172.8ms**. Evidence: [scale-500](features/scale-500.md).

**Staging A10:** **OPEN** — runbook + `make staging-a10` shipped; mark Done only after a real PASS on a disposable staging stack (append snapshot to scale-500.md). Required before cutover for Tier B ≥100 devices.

For smaller pilots, run a reduced seed and record the observed rate as the accepted capacity.

### 11.3 Failure drills

- [ ] Stop Kafka 2–5 minutes → Traccar retries / lag recovers → DLQ empty or operable
- [ ] Restart `worker` replicas → consumers resume
- [ ] Restore DB from backup to a scratch instance
- [x] Rotate `OSTOUL_JWT_SECRET` procedure (expect all sessions invalid) documented — [deploy.md](deploy.md) §10.1 (hard cutover; no dual-secret). Execute once on staging and log result before Tier B+.

### 11.4 Security smoke

Automated: `make smoke-security` (`scripts/smoke-security.ps1` / `.sh`). Staging without seed: omit `OSTOUL_SMOKE_ALLOW_SEED` so atlas `password` login must fail. Local harness: `OSTOUL_SMOKE_ALLOW_SEED=1`. Point at any host via `OSTOUL_API_BASE` / `OSTOUL_INGEST_HTTP_BASE`.

**Local compose (2026-08-08):** `/ready` PASS; `/metrics` → 404; webhook without secret → 401; CORS evil origin no ACAO; WS evil Origin → 401; seed login SKIP (ALLOW_SEED=1); HTTP→HTTPS / HSTS **SKIP** (TLS edge is staging VPS only).

**Staging VPS gate:** with `OSTOUL_API_BASE=https://…`, `http-https-redirect` and `hsts` must **PASS** (FAIL if missing — Caddyfile in [deploy.md](deploy.md) §7). Not marked Done until run against a real HTTPS origin.

- [x] Seed emails cannot log in with `password` after migrate `000040` (A1) — unit/migrate path; staging: run smoke without ALLOW_SEED
- [ ] HTTP→HTTPS redirect; HSTS present *(staging VPS / Caddy only — script enforces PASS on https bases)*
- [x] Metrics and DB ports not public (`/metrics` absent on `:8080`; scrape `:2112`+ privately) (A3)
- [x] Webhook without secret rejected (A2)
- [x] Disallowed WS/CORS origin rejected; login returns 429 after rate limit; disabled user cannot login (A4–A5)
- [x] API `/ready` returns 200 when Postgres is up (A3)
- [x] `?access_token=` rejected on non-stream routes (A6)
- [x] Nil billing in production → 503 on core APIs; `past_due` → 403 on core APIs; billing routes still readable (A7)

**Exit:** Signed-off smoke checklist; load gate result attached (or N/A for small Tier A); drills logged.

---

## 12. Cutover

Ordered runbook (adapt hostnames):

1. [ ] Announce maintenance window (if migrating from another system).
2. [ ] Final backup of any existing data store.
3. [ ] Deploy infra (Postgres, Kafka, Traccar) — healthy.
4. [ ] Run `ostoul-migrate`; verify goose version.
5. [ ] Deploy `ingest-http`, `ingest`, `worker` (n replicas), `api`.
6. [ ] Confirm API `/ready` = 200 and ingest-http `/ready` = 200.
7. [ ] Point Traccar forward URL + secret at ingest-http; enable forward.
8. [ ] Deploy web image (built with prod `VITE_*`); TLS live.
9. [ ] Bootstrap first Admin (Phase 10) if empty DB.
10. [ ] DNS cutover / load balancer target switch.
11. [ ] Smoke login + one live position end-to-end.
12. [ ] Enable monitoring alerts (were muted during deploy).
13. [ ] Watch lag/error metrics for 30–60 minutes.
14. [ ] Hand off to on-call; open incident channel.

**Rollback:** Keep previous web/api image tags; revert LB; Traccar forward can point back; DB restore only if migrate/data corruption (tested in Phase 7).

**Exit:** Production URL serves login; one real position path green; on-call acknowledges.

---

## 13. Day-2 / first week

- [ ] Daily check: lag, DLQ, disk, backup success, cert.
- [ ] Tune `OSTOUL_RAW_WEBHOOK_CONSUMER_CONCURRENCY`, batch size/wait if lag under load.
- [ ] Review audit log for unexpected admin actions.
- [ ] Customer onboarding completion; collect device install issues.
- [ ] Schedule JWT/webhook secret rotation calendar.
- [ ] File follow-ups for Deferred items explicitly skipped (push, break-glass, multi-broker).
- [ ] Bump web `package.json` version from `0.1.0` when tagging the release.
- [ ] Update roadmap Baseline paragraph: seed logins **must not** be described as production credentials.

---

## 14. Ordered work breakdown (execution sequence)

Use this as the engineering backlog order — do not parallelize past dependencies carelessly.

| Step | Phase | Owner focus | Blocking? |
|------|-------|-------------|-----------|
| 1 | 0 Tier decision | Product + eng | Yes |
| 2 | 1 Release branch / freeze | Eng | Yes |
| 3 | 2 CI green (Timescale + boundaries + lint) | API | Yes |
| 4 | 3 Purge/gate migration seeds + prod image without simulate | API | Yes |
| 5 | 4 Prod config guards + secret inventory + `.env.production.example` | API | Yes |
| 6 | 5 `docs/deploy.md` + prod compose/manifests + TLS | Ops | Yes |
| 7 | 6 CORS / WS origin / login rate limit / nginx headers / ErrorBoundary / VITE prod URLs | API + web | Yes for Tier B+; WS+secrets min for A |
| 8 | 7 Backups + prune cron + S3 | Ops | Yes |
| 9 | 8 Metrics + alerts | Ops | Yes for B+; basic uptime for A |
| 10 | 9 Integrations matrix | Eng + customer success | Per sold features |
| 11 | 10 Bootstrap + onboarding | Ops + customer | Yes |
| 12 | 11 Staging smoke + load + drills | Eng | Yes |
| 13 | 12 Cutover | Ops | — |
| 14 | 13 Day-2 | On-call | — |
| 15 | **Public-SaaS Foundation (D1–D6 + gaps)** | API + web | Yes for Tier C public claim |

### 14.1 Public-SaaS Foundation checklist (Tier C product)

Evidence as of 2026-08-08 code closeout (staging/ops still parallel):

- [x] **D1** Self-serve signup + tenant/Admin create — `POST /api/v1/auth/signup`, `LoginView` signup mode, `OSTOUL_SIGNUP_ENABLED`, starter plan (`bootstrap.PublicSignup`)
- [x] **D2** Email verify + forgot/reset + change-password — migration `000041`, SMTP via `OSTOUL_EMAIL_*`, `OSTOUL_WEB_BASE_URL`; verify required when SMTP configured
- [x] **D6** Terms / Privacy / consent links — `/legal/terms`, `/legal/privacy`, footers on login + `/t/:token` + auth actions
- [x] **D3** Session posture (accepted interim) — tightened CSP in `nginx.conf`; `onUnauthorized` → login shell; JWT remains localStorage (HttpOnly cookies deferred); query JWT SSE/WS-only (A6)
- [x] **Gap #15** Invite accept tokens — `auth_tokens` purpose `invite`; email on user create when SMTP set; `/auth/accept-invite`
- [x] **D5 / gap #11** Billing lifecycle — plan seats/vehicle/device caps; `invoice.payment_succeeded` → active; prod rejects localhost Stripe URLs
- [x] **Gap #13** GDPR depth — `tenant:` erase + `POST /api/v1/orgs/offboard`
- [x] **Gap #7** Shared rate limits — Postgres `rate_limit_hits` (`000042`) for login + public track (no Redis)

**Still ops-parallel (do not block feature merge):** staging VPS TLS/HSTS, live Stripe keys, Prometheus scrape+alerts, public launch go/no-go writeup.

---

## 15. Definition of Done (go-live)

All must be true for the chosen tier:

- [ ] API and web CI green on the release commit
- [ ] No default `password` seed users reachable in the production database
- [ ] `OSTOUL_ENV=production` with non-dev JWT and webhook secrets on all services
- [ ] TLS on the public web origin; DB/Kafka/metrics not public
- [ ] Migrate-before-start; auto-migrate off on app processes
- [ ] Backups verified by a restore drill
- [ ] Traccar → ingest-http → map path proven with a real or approved pilot device
- [ ] On-call + runbook (`docs/deploy.md`) + rollback known
- [x] Tier B API: WS origin allowlist, login rate limit, private `/metrics`, API `/ready` (A3–A5); query-token restriction + billing fail-closed/`past_due` (A6–A7). Web: ErrorBoundary + nginx headers + Vite prod build-args. Remaining Tier B+: monitoring alerts, map tile policy.
- [ ] Tier C+: public SaaS auth/XSS posture, Stripe live, load gate at marketed scale

---

## Appendix A — Seed credentials to eliminate

These exist for **local/dev only** via `make seed` (never via production migrate — purged by `000040`). They must not work in production:

| Email | Role | Password |
|-------|------|----------|
| `dispatcher@atlas-transport.ma` | Dispatcher | `password` |
| `viewer@atlas-transport.ma` | Viewer | `password` |
| `admin@atlas-transport.ma` | Admin | `password` |

Production first Admin: `make bootstrap` / `ostoul-bootstrap` (see §10).

---

## Appendix B — Key file references

| Area | Path |
|------|------|
| Local compose (dev secrets) | `deploy/docker/docker-compose.yml` |
| API image | `deploy/docker/Dockerfile.api` |
| Env example | `.env.example` |
| Config + prod JWT guard | `internal/platform/config/config.go` |
| CI | `.github/workflows/ci.yml` |
| Traccar boundary script | `scripts/check-traccar-boundary.sh` |
| Seed migrations | `migrations/000004_seed.sql`, `000011_scale_hard_i7.sql`, `000020_dispatch_jobs.sql` |
| WS insecure origin | `internal/transport/http/v1/phase4.go` |
| Public track rate limit | `cmd/api/main.go` (`PublicTrackLimiter`) |
| Scale gates | `docs/features/scale-500.md` |
| Web nginx proxy | `ostoul-web/nginx.conf` |
| Web Dockerfile | `ostoul-web/Dockerfile` |
| Web API client / token storage | `ostoul-web/src/lib/api/client.ts` |
| SCIM localhost fallback | `ostoul-web/src/App.tsx` (~SCIM base URL) |
| Map style | `ostoul-web/src/lib/map/config.ts`, `ostoul-web/.env.example` |

---

## Appendix C — Explicitly out of scope until pulled from Deferred

- Multi-cluster Kafka / schema registry  
- Admin cross-tenant break-glass  
- FCM/APNs push providers  
- Generated clients under `api/`  
- Partner public API versioning beyond `/api/v1`  
- HOS/ELD, route optimization, dedicated reporting hub (commercial expansion epics)

These do **not** block Tier A. Revisit for Tier C marketing claims.
