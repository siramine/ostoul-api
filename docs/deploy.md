# Ostoul production deploy (single VPS)

Step-by-step path from local repos (**ostoul-api** + **ostoul-web**) to a production (or private pilot) deployment on **one VPS**, with config that can later peel into a distributed layout.

Related: [go-live-plan](go-live-plan.md) · [go-live-feature-gaps](go-live-feature-gaps.md) · [architecture](architecture.md) · local compose `deploy/docker/docker-compose.yml`

**Hosting shape (v1):** Hardened Docker Compose on a VM. Same process split as local (`api`, `ingest-http`, `ingest`, `worker`, Timescale, Kafka, Traccar, web). Do **not** collapse binaries into one process.

**Status:** Production path is `deploy/docker/docker-compose.prod.yml` + `.env.production.example`. Copy the example to `/opt/ostoul/.env`, fill secrets, then follow §8.

---

## 0. What you pay for

| Item | Why | Typical cost (ballpark) |
|------|-----|-------------------------|
| **VPS** | Runs the full stack | ~$24–80/mo (4–8 vCPU, 16–32 GB RAM, 160+ GB SSD). Hetzner, DigitalOcean, Linode, Lightsail |
| **Domain** | e.g. `fleet.example.com` | ~$10–15/yr |
| **DNS** | Point domain at VPS | Often free (registrar or Cloudflare) |
| **TLS cert** | HTTPS | **Free** (Let’s Encrypt via Caddy or Certbot) |
| **Object storage** | POD photos, GDPR exports | Cloudflare R2 / Backblaze B2 / AWS S3 — often **&lt;$5/mo** early; or MinIO on-box (**$0**, weaker durability) |
| **Email SMTP** | Alerts / invites | Resend / Postmark / SES — free tier then ~$0–20/mo |
| **Map tiles** | Live map in web | MapTiler / Mapbox — free tier then paid; required for real prod maps |
| **VPS snapshots** | Disk restore | ~20% of VPS price |
| **Stripe** (if billing) | Checkout fees | % + fixed per charge; no required monthly fee |
| **Twilio** (optional SMS) | SMS alerts | Pay-as-you-go |
| **GitHub** | Private repos / Actions | Free for small private use |

**Skip on day one:** managed Kafka, managed Timescale, Redis, Kubernetes, Vault.

**Recommended VPS size:** 8 vCPU / 16–32 GB RAM / ~200 GB NVMe (Kafka + Timescale + Traccar need headroom).

---

## 1. Config management model

```text
Git (repos)     →  code + compose YAML + *.example   (NO secrets)
VPS disk        →  /opt/ostoul/.env                  (secrets, chmod 600)
                →  /opt/ostoul/docker-compose.yml    (prod compose)
Docker Compose  →  env_file: .env for app services
Caddy / host    →  TLS + reverse proxy (public domain only)
```

**Rules:**

- One sealed file: `/opt/ostoul/.env` for all `OSTOUL_*` (and Postgres) secrets
- Never commit `.env`; only `.env.production.example` / `.env.example` in git
- `chmod 600`; owner `root` or deploy user
- Rotate by editing `.env` then `docker compose up -d` (recreate affected services)
- Optional later: encrypt with [SOPS](https://github.com/getsops/sops) + age and decrypt on deploy

Do **not** start with HashiCorp Vault on a single VPS.

---

## 2. Prep on your laptop (before the VPS)

### 2.1 Decide identity

- Domain: e.g. `fleet.example.com`
- SSH keypair (ed25519)
- Go-live tier: **A** private pilot / **B** limited prod / **C** public SaaS ([go-live-plan](go-live-plan.md) §0)

### 2.2 Must not ship as-is

Close these before calling the box production ([feature gaps](go-live-feature-gaps.md)):

1. Prod compose — no sim, no public kafka-ui, no seed, no published DB/Kafka ports
2. Migration seed passwords (`password`) purged / not applied in prod
3. Web build bakes `VITE_API_BASE=/api/v1` and `VITE_API_BASE_URL=https://fleet.example.com/api/v1` (and map style URL)
4. Release tags on **ostoul-api** and **ostoul-web**

### 2.3 Process topology (do not collapse)

| Process | Role | Ports (typical) |
|---------|------|-----------------|
| `ostoul-api` | Product HTTP API, SSE/WS | `:8080` |
| `ostoul-ingest-http` | Traccar webhook + raw Kafka consumers | `:8083`, metrics `:2113` |
| `ostoul-ingest` | Outbox → Kafka relay | metrics `:2114` |
| `ostoul-worker` | Domain consumers (scale replicas) | metrics `:2115` |
| `ostoul-migrate` | One-shot schema apply | — |
| Timescale Postgres | System of record | `:5432` **private** |
| Kafka | `ostoul.events`, `.dlq`, `ostoul.positions.raw`, `.raw.dlq` | **private** |
| Traccar | Protocol / ingest only | device ports as needed; admin **private** |
| `ostoul-web` (nginx) | SPA + `/api/` reverse proxy | behind Caddy `:443` |

Topics must exist before traffic (compose `kafka-init` or equivalent; local uses 24 partitions for events/raw).

### 2.4 API image targets

[`deploy/docker/Dockerfile.api`](../deploy/docker/Dockerfile.api) has named stages:

- **`prod`** (default) — `api`, `ingest`, `ingest-http`, `worker`, `migrate`, `bootstrap` — **no** `ostoul-simulate`
- **`dev`** — same plus `ostoul-simulate` (compose profile `sim` only)

**Full-ops day (preferred):** `make simday` — wipe+seed world fixtures, OsmAnd→Traccar, HTTP packs as real users. See [features/simday.md](features/simday.md).

Telemetry-only / load: `make simulate` / `make simulate-heavy` (`go run ./cmd/simulate`). World seed alone: `make seed`.

### 2.5 OSRM road routing (optional)

Morocco MLD graph used by API/worker (`internal/routing`), `cmd/simday`, and `cmd/simulate`. Empty `OSTOUL_OSRM_URL` disables routing (instant rollback to haversine / crow-flies). Browser never talks to OSRM.

```bash
# Build graph once (slow; needs data/osm/morocco-*.osm.pbf)
make osrm-build

# Run router — host :50000 → container :5000 (avoids Traccar 5000–5150)
make osrm-up
# alias: make compose-osrm

# Soft health: GET /ready includes routing.configured / routing.healthy (never fails ready if OSRM is down)
curl -sS http://localhost:8080/ready

# API / worker
OSTOUL_OSRM_URL=http://localhost:50000
# OSTOUL_OSRM_TIMEOUT=2s
# OSTOUL_OSRM_PROFILE=driving

# Simday / simulate (compat): prefer OSTOUL_SIM_OSRM_URL, else falls back to OSTOUL_OSRM_URL
OSTOUL_SIM_OSRM_URL=http://localhost:50000 make simday
OSTOUL_SIM_OSRM_URL=http://localhost:50000 make simulate
# compose sim + osrm: OSTOUL_OSRM_URL=http://osrm:5000 (or OSTOUL_SIM_OSRM_URL)
```

Compose service: `deploy/docker/docker-compose.yml` → `osrm` under `--profile osrm`. Staging checklist: volume with built `.osrm*` artifacts, memory headroom for MLD, restart policy; API start must not block on OSRM cold start.

**Extract refresh / truck-bus profiles:** [ops/osrm-extract-refresh.md](ops/osrm-extract-refresh.md) — Geofabrik Morocco → `make osrm-build` (or `osrm-build-truck` / `osrm-build-bus`) → swap stem → `make osrm-up`. Custom Lua under `deploy/osrm/`.

See [osrm-integration-plan.md](osrm-integration-plan.md) and [features/osrm-routing.md](features/osrm-routing.md).

---

## 3. Buy and harden the VPS

1. Create VPS near customers; attach SSH key; disable password login if the panel allows
2. DNS **A record** `fleet.example.com` → VPS public IP
3. SSH in as root (or provider default user)
4. Create deploy user + firewall + Docker:

```bash
adduser ostoul
# Install Docker Engine + Compose plugin (official docs for your distro)
usermod -aG sudo,docker ostoul

ufw allow OpenSSH
ufw allow 80/tcp
ufw allow 443/tcp
# Only open device protocol ports you need, e.g.:
# ufw allow 5055/tcp
ufw enable
```

5. Enable provider **weekly snapshots** (paid) — emergency restore

---

## 4. Layout on the VPS

```bash
sudo mkdir -p /opt/ostoul /opt/ostoul/backups
sudo chown ostoul:ostoul /opt/ostoul /opt/ostoul/backups
cd /opt/ostoul
```

```text
/opt/ostoul/
  .env                    # secrets (not in git)
  docker-compose.yml      # prod compose
  api/                    # ostoul-api checkout
  web/                    # ostoul-web checkout
  backups/                # pg_dump copies
  Caddyfile               # TLS edge
```

Clone (use deploy key or `gh auth` for private repos):

```bash
git clone git@github.com:YOU/ostoul-api.git api
git clone git@github.com:YOU/ostoul-web.git web
```

Point Compose `build.context` at `/opt/ostoul/api` and `/opt/ostoul/web` (local compose uses relative paths that assume a laptop layout).

---

## 5. Create `/opt/ostoul/.env`

```bash
nano /opt/ostoul/.env
chmod 600 /opt/ostoul/.env
```

Generate secrets:

```bash
openssl rand -base64 48   # JWT
openssl rand -hex 32      # webhook secret
openssl rand -base64 24   # DB password
```

### Example production env

Prefer copying [`.env.production.example`](../.env.production.example) and filling secrets. Summary:

```bash
# --- core ---
OSTOUL_ENV=production
OSTOUL_LOG_LEVEL=info
OSTOUL_JWT_SECRET=<paste-48+-byte-secret>   # ≥32 chars required
OSTOUL_JWT_TTL=1h                           # access-token TTL; default 1h outside development
OSTOUL_JWT_REFRESH_TTL=720h                 # refresh-token TTL (D2 JSON body); default 30d
# Push (FCM/APNs): optional — register works without credentials; send no-ops when unset (M0)
# OSTOUL_FCM_CREDENTIALS_JSON=...  OSTOUL_APNS_KEY_ID=...  OSTOUL_APNS_TEAM_ID=...  OSTOUL_APNS_KEY_PEM=...
OSTOUL_STORE=postgres
OSTOUL_AUTO_MIGRATE=false                   # migrate Job only; rejected if true
OSTOUL_MIGRATIONS_DIR=/app/migrations

# Same Docker network: do not publish 5432 to the internet.
# sslmode=disable requires OSTOUL_ALLOW_INSECURE_DB=true (private-network break-glass).
POSTGRES_USER=ostoul
POSTGRES_PASSWORD=<strong-db-password>
POSTGRES_DB=ostoul
OSTOUL_ALLOW_INSECURE_DB=true
OSTOUL_DATABASE_URL=postgres://ostoul:<strong-db-password>@postgres:5432/ostoul?sslmode=disable

OSTOUL_WS_ALLOWED_ORIGINS=https://fleet.example.com
OSTOUL_CORS_ALLOWED_ORIGINS=https://fleet.example.com
```

Full template (Stripe, S3, email, Traccar): `.env.production.example`.

Keep `POSTGRES_PASSWORD` and the password inside `OSTOUL_DATABASE_URL` identical.

Wire Compose:

```yaml
services:
  api:
    env_file: [/opt/ostoul/.env]
    environment:
      OSTOUL_HTTP_ADDR: ":8080"
```

Or use the checked-in file:

```bash
docker compose --env-file /opt/ostoul/.env -f api/deploy/docker/docker-compose.prod.yml up -d
```

---

## 6. Paid external services (once)

### 6.1 Object storage

1. Create R2 / B2 / S3 bucket `ostoul-prod`
2. Create access key with read/write on that bucket
3. Fill `OSTOUL_S3_*` in `.env`

Prefer this over `OSTOUL_STORAGE_LOCAL_DIR` so uploads survive VPS rebuilds and future multi-API hosts.

### 6.2 Email

1. Verify domain SPF/DKIM at Resend / Postmark / SES
2. API key → SMTP vars in `.env`

### 6.3 Map tiles (web **build** time)

1. MapTiler or Mapbox account + style URL (Tier B+)
2. Bake into the web image (`VITE_MAP_STYLE_URL`, plus `VITE_API_BASE` / `VITE_API_BASE_URL`)
3. Local `docker-compose.yml` defaults `VITE_ALLOW_DEFAULT_MAP_TILES=true` (OpenFreeMap). Prod compose stays fail-closed unless you set `VITE_MAP_STYLE_URL` or the same break-glass flag.

### 6.4 Stripe (only if you bill)

1. Live mode products/prices → price IDs in `.env`
2. Webhook URL on the prod API path → signing secret
3. Success/cancel/portal URLs must be the **prod** origin (not `localhost:5173`)

---

## 7. Edge TLS (Caddy)

Install Caddy on the host (or as a Compose service). Example Caddyfile with HSTS (required for staging/prod security smoke when `OSTOUL_API_BASE` is `https://…`):

```caddy
fleet.example.com {
    encode gzip
    header {
        Strict-Transport-Security "max-age=31536000; includeSubDomains"
        # nginx already sets CSP/XFO on the SPA; edge HSTS is the VPS gate.
    }
    reverse_proxy 127.0.0.1:3000
}
```

Bind web in Compose as `"127.0.0.1:3000:80"` — not `0.0.0.0:3000`.

Caddy obtains Let’s Encrypt certificates automatically and redirects HTTP→HTTPS by default. Keep Postgres, Kafka, Traccar UI, metrics, and ingest-http off the public internet. Publish Traccar **device** ports only if trackers dial your public IP.

**VPS gate:** `make smoke-security` with `OSTOUL_API_BASE=https://fleet.example.com` must **PASS** `http-https-redirect` and `hsts` (FAIL if missing — not SKIP).

---

## 8. First deploy sequence (staging / private pilot VPS)

Exact bring-up from a fresh hardened VPS (after §3–§5). Substitute `fleet.example.com` and paths as needed.

### 8.0 Laptop preflight (no VPS required)

```bash
# From ostoul-api repo root — proves prod compose YAML + example env substitute.
make compose-prod-config
# Expect: compose-prod-config: OK

# Bootstrap CLI usage (no DB write):
go run ./cmd/bootstrap
# Expect: usage text, exit 2
```

### 8.1 On the VPS — clone + secrets

```bash
sudo mkdir -p /opt/ostoul /opt/ostoul/backups
sudo chown ostoul:ostoul /opt/ostoul /opt/ostoul/backups
cd /opt/ostoul

git clone git@github.com:YOU/ostoul-api.git api
git clone git@github.com:YOU/ostoul-web.git web

cp /opt/ostoul/api/.env.production.example /opt/ostoul/.env
chmod 600 /opt/ostoul/.env
# Fill REPLACE_* secrets; set OSTOUL_WS_ALLOWED_ORIGINS / CORS to https://fleet.example.com
# Keep POSTGRES_PASSWORD identical inside OSTOUL_DATABASE_URL

# Optional: absolute env_file for compose services
# export OSTOUL_ENV_FILE=/opt/ostoul/.env
# export OSTOUL_WEB_CONTEXT=/opt/ostoul/web
```

### 8.2 Build + data plane + migrate + apps

```bash
cd /opt/ostoul
COMPOSE="docker compose --env-file /opt/ostoul/.env -f /opt/ostoul/api/deploy/docker/docker-compose.prod.yml"

# Pin release tags (recommended)
cd api && git fetch && git checkout <release-tag>
cd ../web && git fetch && git checkout <release-tag>
cd /opt/ostoul

$COMPOSE build
$COMPOSE up -d postgres kafka
$COMPOSE run --rm kafka-init
$COMPOSE run --rm migrate
$COMPOSE up -d
```

### 8.3 Caddy TLS

```bash
# Install Caddy (distro packages or official repo), place Caddyfile from §7 at
# /etc/caddy/Caddyfile (or /opt/ostoul/Caddyfile), then:
sudo systemctl enable --now caddy
sudo systemctl reload caddy
# Confirm: curl -fsSI https://fleet.example.com | grep -i strict-transport
```

### 8.4 Bootstrap first Admin

Do **not** use migration seed users with password `password` (purged by `000040_purge_dev_seed_logins.sql`).

```bash
$COMPOSE run --rm api ostoul-bootstrap \
  -tenant-name "Pilot Co" \
  -email admin@pilot.ma \
  -name "Ada Admin" \
  -password 'choose-a-long-secret'

# Host-side equivalent (needs OSTOUL_DATABASE_URL reachable from laptop/SSH tunnel):
# make bootstrap ARGS='-tenant-name "Pilot Co" -email admin@pilot.ma -name "Ada Admin" -password "…"'
```

Store the password in a password manager; invite additional operators from the UI; rotate after first login.

**Local/dev only:** `make seed` recreates atlas demo logins. Never run `make seed` / `make seed-heavy` against a customer production DB.

**Existing DBs already past migrate:** `make purge-dev-seed` or `psql "$OSTOUL_DATABASE_URL" -f scripts/purge-dev-seed.sql`.

### 8.5 Traccar

1. Admin UI only via SSH tunnel: `ssh -L 8082:127.0.0.1:8082 ostoul@VPS`
2. Change admin password; `DATABASE_REGISTER_UNKNOWN=false` (prod compose already sets this)
3. Forward URL is wired in compose to `http://ingest-http:8083/internal/traccar/webhook` with `OSTOUL_TRACCAR_WEBHOOK_SECRET`
4. Mint API token → `OSTOUL_TRACCAR_API_TOKEN` in `.env` → `$COMPOSE up -d api worker`

### 8.6 Smoke (point scripts at the public origin)

```bash
curl -fsS https://fleet.example.com/health
curl -fsS https://fleet.example.com/ready
curl -fsS https://fleet.example.com/api/v1/health

# From a machine that can reach the public URL (and ingest-http privately or via tunnel):
# Staging: omit OSTOUL_SMOKE_ALLOW_SEED so atlas password login must fail.
OSTOUL_API_BASE=https://fleet.example.com \
  OSTOUL_INGEST_HTTP_BASE=http://127.0.0.1:8083 \
  make smoke-security

OSTOUL_API_BASE=https://fleet.example.com \
  OSTOUL_SMOKE_EMAIL=admin@pilot.ma OSTOUL_SMOKE_PASSWORD='…' \
  make smoke-pilot

# Manual Pilot-Trust path:
TOKEN=$(curl -fsS -X POST https://fleet.example.com/api/v1/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"email":"admin@pilot.ma","password":"…"}' | jq -r .accessToken)
curl -fsS -H "Authorization: Bearer $TOKEN" https://fleet.example.com/api/v1/vehicles/positions
curl -fsS -H "Authorization: Bearer $TOKEN" 'https://fleet.example.com/api/v1/trips?limit=5'
curl -fsS -H "Authorization: Bearer $TOKEN" 'https://fleet.example.com/api/v1/alerts?limit=5'
curl -fsS -H "Authorization: Bearer $TOKEN" 'https://fleet.example.com/api/v1/jobs?limit=5'
```

Full checklist: [go-live-plan.md](go-live-plan.md) §11.1. Security: §11.4. Scale: [scale-500](features/scale-500.md) (A10 local PASS 2026-08-08; staging A10 via `make staging-a10`).

**Blocked without VPS:** TLS/HSTS PASS, staging `smoke-security`/`smoke-pilot` against the real hostname, staging A10 Done, cutover §12.

---

## 9. Backups and retention

### 9.1 Logical dump (cron)

```bash
#!/bin/bash
set -euo pipefail
STAMP=$(date -u +%Y%m%dT%H%M%SZ)
docker compose --env-file /opt/ostoul/.env -f /opt/ostoul/api/deploy/docker/docker-compose.prod.yml \
  exec -T postgres pg_dump -U ostoul ostoul | gzip > /opt/ostoul/backups/ostoul-$STAMP.sql.gz
find /opt/ostoul/backups -mtime +14 -delete
# Also copy to R2/S3 (rclone / aws cli)
```

**Runnable drill (preferred):** from ostoul-api repo root with any compose stack whose `postgres` is healthy:

```bash
make backup-restore-drill
# or: bash scripts/backup-restore-drill.sh
# Windows: powershell -ExecutionPolicy Bypass -File .\scripts\backup-restore-drill.ps1
```

Plus provider **weekly snapshot**. **Restore drill (once per staging/prod before cutover):**

1. Take `pg_dump` as above into `/opt/ostoul/backups/` (or let `make backup-restore-drill` write `data/backups/`).
2. Create scratch DB `ostoul_restore_drill`; restore dump into it.
3. Confirm `tenants` / `users` / `tenant_memberships` row counts.
4. Optionally point a throwaway API at the restore URL and complete login.
5. Drop scratch DB; keep dumps ≥14 days + weekly VPS snapshot.
6. Log stamp, duration, and operator below.

See go-live-plan §7.1 for the same checklist.

#### Restore drill log

| Date (UTC) | Env | Stamp | Dump path | Dump sec | Restore sec | Operator | Result |
|------------|-----|-------|-----------|----------|-------------|----------|--------|
| 2026-08-08 | local compose (`docker-compose.yml`) | `20260808T140134Z` | `data/backups/ostoul-20260808T140134Z.sql.gz` (76 223 bytes) | 1 | 4 | agent (Pilot-Trust A9) | **PASS** — scratch restore; counts tenants=4 users=3 memberships=2; scratch dropped. Note: `pg_dump` emits Timescale circular-FK warnings (hypertable/chunk); restore still succeeded. |

### 9.2 Retention (TSO S0 / S6)

| Knob | Default | Notes |
|------|---------|-------|
| Timescale compress | **7 days** (`000030`) | Hot window stays full-resolution |
| Timescale retain / drop | **Removed in `000111`** | Prune-driven only so legal hold is honest (plan Q1 still **90d** product default) |
| Chunk interval | **1 day** (`000109`) | Safer compress/drop at ≥100 pos/s |
| CAGG `positions_1min` | **`000111`** | 1 sample/min cold history; policy refresh 8d→1m |
| `OSTOUL_HISTORY_TIERED` | **1** | History unions CAGG; prune drops raw after hot window |
| `OSTOUL_HISTORY_HOT_WINDOW` | **7d** | Full-resolution raw retain when tiered |
| `OSTOUL_RETAIN_POSITIONS` | 90d | Per-tenant override + legal-hold skip via prune (raw when untiered; CAGG always) |
| `OSTOUL_RETAIN_PROCESSED_EVENTS` | 3d | Idempotency claims |
| `OSTOUL_RETAIN_EVENT_OUTBOX` | 3d | Published rows only |
| `OSTOUL_RETAIN_WEBHOOK_AUDIT` | 1d | Sampled Traccar audit |
| `OSTOUL_RETAIN_DEVICE_DIAGNOSTIC_EVENTS` | 90d | Reliability timeline |
| `OSTOUL_RETAIN_GEOFENCE_EVENTS` | 90d | Enter/exit history |
| `OSTOUL_RETAIN_NOTIFICATIONS` | 30d | In-app notifications |

**Product default retain:** **90 days** (not 45d) unless ops shortens via env / tenant settings.

**Legal hold:** `tenant_retention_settings.legal_hold=true` → `prune-telemetry` skips that tenant’s raw `positions` and `positions_1min`. There is **no** Timescale global drop after `000111`, so hold tenants keep history indefinitely until hold is cleared.

**TSO write-path flags (defaults ON):**

| Flag | Default | Effect |
|------|---------|--------|
| `OSTOUL_POSITION_EVENT_SLIM` | **1** | Allowlisted attrs on `position.received` |
| `OSTOUL_ATTR_ALLOWLIST` | **1** | Drop unknown keys at Traccar normalize |
| `OSTOUL_GEOFENCE_TRANSITION_UPSERT` | **1** | Geofence state write on transition only |
| `OSTOUL_HISTORY_SIGNIFICANT_CHANGE` | **1** | Parked history gate + heartbeat; cold/trip full-rate |
| `OSTOUL_VERTICAL_FANOUT_FILTER` | **1** | Skip irrelevant vertical consumers |

**Expected storage (500@5s local compose, 2026-08-25):** parked-heavy 60% → hot write **~6.3 GB/day (−62% vs pre-TSO ~16.8)**. At ~1,500 devices with similar parked mix, plan target **~0.25–0.45 TB** steady positions-related disk (90d) vs ~1.5–2 TB class. See [telemetry-storage-optimization-plan.md](telemetry-storage-optimization-plan.md) measured sections + [scale-500.md](features/scale-500.md).

**Schedule prune daily** (not weekly):

```bash
# Compose one-shot (prod)
docker compose --env-file /opt/ostoul/.env -f /opt/ostoul/api/deploy/docker/docker-compose.prod.yml run --rm prune-telemetry

# Host cron wrapper
# 15 3 * * * /opt/ostoul/api/scripts/cron/prune-telemetry.example >>/var/log/ostoul-prune.log 2>&1

# Local
make prune-telemetry
# or: docker compose -f deploy/docker/docker-compose.yml --profile ops run --rm prune-telemetry
```

**Disk alerts:** Prometheus stub `OstoulPostgresDiskLow` (`deploy/prometheus/alerts.yml`) — page when Docker filesystem &lt;15% free. Also watch prune lag (oldest `processed_events.processed_at` age ≫ retain+1d) and hypertable size growth vs ingest ok/s (see [telemetry-storage-optimization-plan.md](telemetry-storage-optimization-plan.md) §8).

---

## 10. Day-2 updates (local → prod)

On laptop: merge → tag → push.

On VPS:

```bash
cd /opt/ostoul/api && git pull && git checkout vX.Y.Z
cd /opt/ostoul/web && git pull && git checkout vX.Y.Z
# edit .env only if new vars are required
docker compose build
# snapshot / pg_dump first
docker compose run --rm migrate
docker compose up -d
```

Config-only change: edit `/opt/ostoul/.env` → `docker compose up -d <service>`.

### 10.1 JWT secret rotate drill (go-live §11.3)

Ostoul verifies HS256 with a **single** `OSTOUL_JWT_SECRET` — no dual-secret grace window. Rotation is a hard cutover: every existing access token becomes invalid immediately.

```bash
# 1) Announce short maintenance / force re-login for operators
# 2) Generate and set the new secret (≥32 chars; prefer 48+ base64)
openssl rand -base64 48
# edit /opt/ostoul/.env → OSTOUL_JWT_SECRET=<new>

# 3) Recreate every process that verifies JWTs (api is mandatory)
COMPOSE="docker compose --env-file /opt/ostoul/.env -f /opt/ostoul/api/deploy/docker/docker-compose.prod.yml"
$COMPOSE up -d --force-recreate api

# 4) Expect: old Bearer tokens → 401; fresh login → 200 + new token
# 5) Optional: POST /api/v1/auth/revoke-all before rotate is belt-and-suspenders
#    (denylist/revocation watermark); rotate still invalidates all signatures.
# 6) Log date, operator, and that re-login succeeded
```

Also rotate `OSTOUL_TRACCAR_WEBHOOK_SECRET` the same way (update `.env` **and** Traccar `FORWARD_HEADER` via compose recreate of `traccar` + `ingest-http`). Schedule both on the day-2 calendar (go-live §13).

### Rollback

1. `git checkout` previous release tags on api/web
2. Rebuild / recreate containers
3. If migrate was forward-only and incompatible: restore DB from dump/snapshot taken **before** migrate, then redeploy previous images

---

## 11. Production checklist

| Check | Done |
|-------|------|
| Only 22 / 80 / 443 (+ needed device ports) open | |
| `.env` mode 600, not in git | |
| `OSTOUL_ENV=production`, strong JWT, no `dev-webhook-secret` | |
| DB / Kafka not published publicly | |
| `AUTO_MIGRATE=false`; migrate job used | |
| S3 configured for uploads | |
| HTTPS works; SPA uses same-origin `/api/v1` | |
| No seed `password` logins | |
| Snapshot + `pg_dump` cron + one restore drill | |
| Domain SPF/DKIM if sending mail | |
| Map style URL is commercial / self-hosted | |

---

## 12. Expansion later (not day one)

When one VPS is not enough, peel in this order:

1. Bigger VPS / more `worker` replicas  
2. Managed Postgres (+ backups), then managed Kafka  
3. Multiple API / ingest-http / worker hosts behind a load balancer  
4. Dedicated Traccar / ingest node if device traffic dominates  

Code gaps for multi-replica (shared rate limiter, job leases, force S3) are inventoried in [go-live-feature-gaps](go-live-feature-gaps.md) and discussed in go-live plan §5 / §7.

---

## 13. On-call / ops contacts

| Role | Contact | Notes |
|------|---------|-------|
| Primary on-call | _(fill name + phone/Signal before Tier B go-live)_ | Required for Tier B+; see go-live-plan §11 |
| Backup | _(fill name + phone/Signal before Tier B go-live)_ | Must be a different person than Primary |
| Provider status | VPS / DNS / R2 dashboards | |

Incident starting points: API `/health` + `/ready`, ingest-http `/ready`, Kafka consumer lag metrics (`:2112`–`:2115`), Postgres disk, Traccar forward failures.

### 13.0 Tenant governance (product-facing)

Enterprise tenants with `custom_roles` can manage least-privilege and audited emergency access in ostoul-web **Administration → Governance** (see [enterprise-governance-depth.md](features/enterprise-governance-depth.md)):

| Topic | Operator action |
|-------|-----------------|
| Fine-grained export / immobilize | Assign `exports.create` / `exports.download` and `immobilize.request` / `.approve` / `.restore` / `.policy` on custom roles (`GET /permissions`) |
| Support break-glass | Admin grants time-boxed Admin-equivalent elevation to an **org member** (`POST /governance/break-glass`); reason + TTL required; revoke early; audit `governance.break_glass.*` and elevated mutations tagged `breakGlass=` |
| Trust summary | `GET /governance/trust-summary` — 24h export / immobilize / break-glass / audit counts only (**not** Kafka lag or platform SLO) |
| Review trail | Administration → Audit Log |

**Out of scope here:** Silent tenant JWT impersonation (rejected — Phase 7 uses support sessions + scoped proxies only; see [platform-control.md](features/platform-control.md)), staging VPS evidence (COMP-05b), Prometheus/Grafana product UI.

### 13.0.1 Platform control (`ostoul-control`)

SaaS-owner operator UI — **separate hostname** from fleet web (e.g. `control.example.com`). Spec: [features/platform-control.md](features/platform-control.md), ADR: [0016-platform-operator-trust-boundary.md](adr/0016-platform-operator-trust-boundary.md). Client deploy notes: [ostoul-control/docs/deploy.md](../../ostoul-control/docs/deploy.md). Post-MVP UI gaps: [ostoul-control/docs/product-gaps.md](../../ostoul-control/docs/product-gaps.md).

| Topic | Operator action |
|-------|-----------------|
| Enable API routes | `OSTOUL_PLATFORM_ENABLED=true` |
| CORS | `OSTOUL_PLATFORM_CORS_ORIGINS=https://control.example.com` only (also enforces Origin on `/platform/*` + requires `X-Ostoul-App: ostoul-control/<semver>`) |
| IP allowlist (optional) | `OSTOUL_PLATFORM_IP_ALLOWLIST` — CIDR/IP list checked in platform middleware |
| Login rate limit | 5/min per IP + email (`platform-login:` shared limiter) |
| First operator | `go run ./cmd/bootstrap-platform-operator` (after migration) — no public signup |
| Additional operators | Control **Operators** UI (`POST /platform/operators`) or CLI emergency |
| Platform audit | Control **Audit** (`GET /platform/audit`) |
| Support sessions | Control **Support** (`/platform/support/sessions`); persistent banner while active; scoped GET proxies only — never mint tenant JWTs |
| Tenant onboarding | Use control **Provision tenant** — retire manual `cmd/bootstrap` for production |
| Kafka lag / Prometheus | Still ops-only (`§13.1`); platform health MVP uses DB aggregates + `/ready` |
| Local compose UI | `docker compose -f deploy/docker/docker-compose.yml up -d control` → http://localhost:5174 |
| Prod compose UI | `control` service in `docker-compose.prod.yml` — bind `127.0.0.1:5174:80` |
| TLS edge | Caddy `reverse_proxy 127.0.0.1:5174` on `control.example.com` (not fleet hostname) |
| Image build | `ostoul-control/Dockerfile`; context `OSTOUL_CONTROL_CONTEXT` in prod compose |
| CI hardening | `platform_auth_boundary_test.go` + `platform_phase6_test.go` + `platform_phase7_test.go` (support sessions / scoped proxies / no tenant JWT) |

**Local stack (dev compose):** `control` nginx proxies `/api/` → `api:8080` (same-origin SPA). API defaults `OSTOUL_PLATFORM_ENABLED=true` and CORS for `http://localhost:5174`.

**Production edge (second vhost):**

```caddy
control.example.com {
    encode gzip
    header {
        Strict-Transport-Security "max-age=31536000; includeSubDomains"
    }
    reverse_proxy 127.0.0.1:5174
}
```

Do **not** serve ostoul-control from `fleet.example.com` or share localStorage with ostoul-web.

**Out of scope:** shared session with ostoul-web; tenant JWT on platform routes; SQL from control UI.

### 13.1 Prometheus scrape + alert stubs (go-live §8)

Metrics stay on the **private** Docker network (`OSTOUL_METRICS_ADDR`):

| Job | Port | Notes |
|-----|------|-------|
| `ostoul-api` | `:2112` | Not on public API mux |
| `ostoul-ingest-http` | `:2113` | Scale-500 primary |
| `ostoul-ingest` | `:2114` | Outbox |
| `ostoul-worker` | `:2115` | Domain consumers |

Alert rule stubs (lag, DLQ, `/ready`/up, disk, cert): [`deploy/prometheus/alerts.yml`](../deploy/prometheus/alerts.yml). Wire into Prometheus / Grafana Alloy on the VPS; do not publish scrape ports. Chaos check: stop Kafka briefly → expect lag alert → recover.

### 13.2 OpenTelemetry traces (optional, IPC W11)

Traces export via **OTLP/HTTP** when `OSTOUL_OTEL_ENDPOINT` is set (api / worker / ingest-http). Unset = no export (D11).

Local collector (not in default compose):

```bash
cd deploy/docker
docker compose --profile otel up -d
# Compose services: OSTOUL_OTEL_ENDPOINT=http://jaeger:4318
# Host `go run`: OSTOUL_OTEL_ENDPOINT=http://localhost:4318
# UI: http://localhost:16686 — login should show HTTP → db.query spans
```

See [features/otel-tracing.md](features/otel-tracing.md).

---

## Related deliverables still to add in-repo

- [x] Controlled first-admin bootstrap (replace seed-user path) — `cmd/bootstrap` / `make bootstrap`
- [x] `deploy/docker/docker-compose.prod.yml`
- [x] `.env.production.example` (committed template; no secrets)
- [x] Web Dockerfile build-args for `VITE_*` prod values
- [x] Backup/restore drill script — `make backup-restore-drill`
- [x] Staging bring-up commands + Caddy HSTS — this file §7–§8
- [x] `make smoke-security` / `make smoke-pilot` with `OSTOUL_API_BASE`
- [x] `make staging-a10` runbook driver (A10 staging Done only after real PASS)
- [x] Prometheus alert stubs — `deploy/prometheus/alerts.yml`
- [x] JWT rotate drill — §10.1
- [x] ostoul-control Dockerfile + compose `control` service + [ostoul-control/docs/deploy.md](../../ostoul-control/docs/deploy.md)
- [ ] Staging VPS evidence: TLS/HSTS smoke PASS, staging A10 PASS, on-call contacts
