.PHONY: run run-api run-ingest run-ingest-http run-worker test tidy lint compose-up compose-down compose-logs compose-sim compose-sim-heavy compose-sim-parked-heavy compose-sim-stress compose-prod-config compose-osrm fmt vet migrate seed seed-heavy bootstrap bootstrap-platform-operator purge-dev-seed simulate simulate-heavy simday simday-waste dlq reset-telemetry prune-telemetry test-integration check-boundaries smoke-traccar smoke-security smoke-pilot load-acceptance backup-restore-drill staging-a10 osrm-build osrm-build-truck osrm-build-bus osrm-up osrm-down

run: run-api

run-api:
	go run ./cmd/api

run-ingest:
	go run ./cmd/ingest

run-ingest-http:
	go run ./cmd/ingest-http

run-worker:
	go run ./cmd/worker

# DLQ operator tooling (list | replay | discard)
dlq:
	go run ./cmd/dlq $(ARGS)

# Clear trips/alerts/positions, outbox/DLQ tables, and Kafka topics/consumer lag.
# Keep fleets/vehicles/devices/geofences/rules. Stop ingest/worker first if running:
#   docker compose -f deploy/docker/docker-compose.yml stop ingest worker
reset-telemetry:
	go run ./cmd/reset-telemetry

# Delete aged positions / processed_events / webhook audit / published outbox /
# device_diagnostic_events / geofence_events / notifications in batches (TSO S0).
# Override retention with OSTOUL_RETAIN_* (days or Go duration). Compose one-shot:
#   docker compose -f deploy/docker/docker-compose.yml --profile ops run --rm prune-telemetry
prune-telemetry:
	go run ./cmd/prune-telemetry

# Live GPS simulator: OsmAnd → Traccar (same path as real OBD trackers).
# Pair with `make seed` (50 vehicles). Requires Postgres + Traccar :5055 + Traccar→API webhook.
# Optional road-follow: make osrm-build && make osrm-up, then OSTOUL_OSRM_URL=http://localhost:50000
# (or OSTOUL_SIM_OSRM_URL — falls back to OSTOUL_OSRM_URL)
simulate:
	go run ./cmd/simulate

# Load simulator for `make seed-heavy` (500 vehicles). Concurrent worker pool every 5s.
# Tune with OSTOUL_SIM_WORKERS (default 64).
simulate-heavy:
ifeq ($(OS),Windows_NT)
	powershell -Command "$$env:OSTOUL_SIM_HEAVY='1'; $$env:OSTOUL_SIM_INTERVAL='5s'; go run ./cmd/simulate"
else
	OSTOUL_SIM_HEAVY=1 OSTOUL_SIM_INTERVAL=5s go run ./cmd/simulate
endif

# Full-ops day: wipe+seed world fixtures, OsmAnd→Traccar, HTTP packs as real users.
# Requires: compose-up (api, ingest-http, worker, traccar, postgres). Watch ostoul-web.
# Packs: OSTOUL_SIMDAY_PACKS=dispatch,waste,cold,school,chaos (default all).
# Optional: OSTOUL_API_URL, OSTOUL_SIMDAY_DURATION, OSTOUL_SIM_OSRM_URL / OSTOUL_OSRM_URL.
simday:
	go run ./cmd/simday

simday-waste:
ifeq ($(OS),Windows_NT)
	powershell -Command "$$env:OSTOUL_SIMDAY_PACKS='waste,chaos'; go run ./cmd/simday"
else
	OSTOUL_SIMDAY_PACKS=waste,chaos go run ./cmd/simday
endif

# Build OSRM MLD graph from data/osm/morocco-*.osm.pbf (Docker; ~10–30+ min, multi-GB disk).
# Default profile: /opt/car.lua. Custom: make osrm-build-truck / osrm-build-bus (deploy/osrm/*.lua).
OSRM_STEM ?= morocco-260813
OSRM_IMG ?= ghcr.io/project-osrm/osrm-backend:v5.27.1
osrm-build:
ifeq ($(OS),Windows_NT)
	@if not exist data\osm\$(OSRM_STEM).osm.pbf (echo missing data/osm/$(OSRM_STEM).osm.pbf & exit /b 1)
	docker run --rm -t -v "$(CURDIR)/data/osm:/data" $(OSRM_IMG) osrm-extract -p /opt/car.lua /data/$(OSRM_STEM).osm.pbf
	docker run --rm -t -v "$(CURDIR)/data/osm:/data" $(OSRM_IMG) osrm-partition /data/$(OSRM_STEM).osrm
	docker run --rm -t -v "$(CURDIR)/data/osm:/data" $(OSRM_IMG) osrm-customize /data/$(OSRM_STEM).osrm
else
	@if [ ! -f data/osm/$(OSRM_STEM).osm.pbf ]; then echo "missing data/osm/$(OSRM_STEM).osm.pbf"; exit 1; fi
	docker run --rm -t -v "$(CURDIR)/data/osm:/data" $(OSRM_IMG) osrm-extract -p /opt/car.lua /data/$(OSRM_STEM).osm.pbf
	docker run --rm -t -v "$(CURDIR)/data/osm:/data" $(OSRM_IMG) osrm-partition /data/$(OSRM_STEM).osrm
	docker run --rm -t -v "$(CURDIR)/data/osm:/data" $(OSRM_IMG) osrm-customize /data/$(OSRM_STEM).osrm
endif

# HGV dimensions (deploy/osrm/truck.lua). Keep OSTOUL_OSRM_PROFILE=driving after rebuild.
osrm-build-truck:
ifeq ($(OS),Windows_NT)
	@if not exist data\osm\$(OSRM_STEM).osm.pbf (echo missing data/osm/$(OSRM_STEM).osm.pbf & exit /b 1)
	docker run --rm -t -v "$(CURDIR)/data/osm:/data" -v "$(CURDIR)/deploy/osrm:/opt/ostoul" $(OSRM_IMG) osrm-extract -p /opt/ostoul/truck.lua /data/$(OSRM_STEM).osm.pbf
	docker run --rm -t -v "$(CURDIR)/data/osm:/data" $(OSRM_IMG) osrm-partition /data/$(OSRM_STEM).osrm
	docker run --rm -t -v "$(CURDIR)/data/osm:/data" $(OSRM_IMG) osrm-customize /data/$(OSRM_STEM).osrm
else
	@if [ ! -f data/osm/$(OSRM_STEM).osm.pbf ]; then echo "missing data/osm/$(OSRM_STEM).osm.pbf"; exit 1; fi
	docker run --rm -t -v "$(CURDIR)/data/osm:/data" -v "$(CURDIR)/deploy/osrm:/opt/ostoul" $(OSRM_IMG) osrm-extract -p /opt/ostoul/truck.lua /data/$(OSRM_STEM).osm.pbf
	docker run --rm -t -v "$(CURDIR)/data/osm:/data" $(OSRM_IMG) osrm-partition /data/$(OSRM_STEM).osrm
	docker run --rm -t -v "$(CURDIR)/data/osm:/data" $(OSRM_IMG) osrm-customize /data/$(OSRM_STEM).osrm
endif

# Bus / coach dimensions (deploy/osrm/bus.lua).
osrm-build-bus:
ifeq ($(OS),Windows_NT)
	@if not exist data\osm\$(OSRM_STEM).osm.pbf (echo missing data/osm/$(OSRM_STEM).osm.pbf & exit /b 1)
	docker run --rm -t -v "$(CURDIR)/data/osm:/data" -v "$(CURDIR)/deploy/osrm:/opt/ostoul" $(OSRM_IMG) osrm-extract -p /opt/ostoul/bus.lua /data/$(OSRM_STEM).osm.pbf
	docker run --rm -t -v "$(CURDIR)/data/osm:/data" $(OSRM_IMG) osrm-partition /data/$(OSRM_STEM).osrm
	docker run --rm -t -v "$(CURDIR)/data/osm:/data" $(OSRM_IMG) osrm-customize /data/$(OSRM_STEM).osrm
else
	@if [ ! -f data/osm/$(OSRM_STEM).osm.pbf ]; then echo "missing data/osm/$(OSRM_STEM).osm.pbf"; exit 1; fi
	docker run --rm -t -v "$(CURDIR)/data/osm:/data" -v "$(CURDIR)/deploy/osrm:/opt/ostoul" $(OSRM_IMG) osrm-extract -p /opt/ostoul/bus.lua /data/$(OSRM_STEM).osm.pbf
	docker run --rm -t -v "$(CURDIR)/data/osm:/data" $(OSRM_IMG) osrm-partition /data/$(OSRM_STEM).osrm
	docker run --rm -t -v "$(CURDIR)/data/osm:/data" $(OSRM_IMG) osrm-customize /data/$(OSRM_STEM).osrm
endif

osrm-up:
	docker compose --env-file .env -f deploy/docker/docker-compose.yml --profile osrm up -d osrm

# Alias for ops docs / R0 checklist.
compose-osrm: osrm-up

osrm-down:
	docker compose --env-file .env -f deploy/docker/docker-compose.yml --profile osrm stop osrm

migrate:
	go run ./cmd/migrate

# First tenant + Admin for staging/prod (never use migration seed passwords).
# Example: make bootstrap ARGS='-tenant-name "Pilot Co" -email admin@pilot.ma -name "Ada" -password "…"'
bootstrap:
	go run ./cmd/bootstrap $(ARGS)

# First platform operator for ostoul-control (after migration 000106). No public signup.
# Example: make bootstrap-platform-operator ARGS='-email ops@ostoul.com -name "Ops" -password "…"'
bootstrap-platform-operator:
	go run ./cmd/bootstrap-platform-operator $(ARGS)

# Idempotent cutover helper (same deletes as migration 000040). Prefer `make migrate`.
purge-dev-seed:
	go run ./cmd/bootstrap -purge-dev-seed

# Insert demo fleets/vehicles/devices/drivers + related data (default 50 vehicles).
# Requires Postgres (compose or local) and migrations applied. Idempotent for seed_* rows.
# Recreates atlas demo logins (dispatcher/admin/viewer/driver) and ostoul-control dev operator
# (admin@ostoul.dev / password, no MFA when OSTOUL_ENV=development) after migration 000040 purge.
# Local/dev only — do not run in production.
seed:
	go run ./cmd/seed

# Full pilot fleet (500 vehicles + drivers + related data).
seed-heavy:
ifeq ($(OS),Windows_NT)
	powershell -Command "$$env:OSTOUL_SEED_COUNT='500'; go run ./cmd/seed"
else
	OSTOUL_SEED_COUNT=500 go run ./cmd/seed
endif

test:
	go test ./...

test-integration:
	go test -tags=integration ./test/integration/...

vet:
	go vet ./...

fmt:
	gofmt -w .

tidy:
	go mod tidy

lint:
	@command -v golangci-lint >/dev/null 2>&1 && golangci-lint run ./... || echo "golangci-lint not installed; skipping"

# Local Windows: PowerShell checker. CI (Linux) runs scripts/check-traccar-boundary.sh.
check-boundaries:
ifeq ($(OS),Windows_NT)
	powershell -ExecutionPolicy Bypass -File ./scripts/check-traccar-boundary.ps1
else
	bash ./scripts/check-traccar-boundary.sh
endif

# Requires API up (compose), seed applied, OSTOUL_TRACCAR_ENABLED=true on API.
smoke-traccar:
ifeq ($(OS),Windows_NT)
	powershell -ExecutionPolicy Bypass -File ./scripts/smoke-traccar.ps1
else
	bash ./scripts/smoke-traccar.sh
endif

# go-live §11.4 security smoke. Local seed harness: OSTOUL_SMOKE_ALLOW_SEED=1.
# Staging (no make seed): omit ALLOW_SEED so atlas password login must fail.
smoke-security:
ifeq ($(OS),Windows_NT)
	powershell -ExecutionPolicy Bypass -File ./scripts/smoke-security.ps1
else
	bash ./scripts/smoke-security.sh
endif

# go-live §11.1 pilot path. Prefer bootstrap Admin:
#   OSTOUL_SMOKE_EMAIL=… OSTOUL_SMOKE_PASSWORD=… make smoke-pilot
# Local only: OSTOUL_SMOKE_ALLOW_SEED=1 make smoke-pilot
smoke-pilot:
ifeq ($(OS),Windows_NT)
	powershell -ExecutionPolicy Bypass -File ./scripts/smoke-pilot.ps1
else
	bash ./scripts/smoke-pilot.sh
endif

compose-up:
	docker compose --env-file .env -f deploy/docker/docker-compose.yml up -d --build --scale worker=3

# Start / rebuild the device simulator profile (does not tear down the rest of the stack).
compose-sim:
	docker compose --env-file .env -f deploy/docker/docker-compose.yml --profile sim up -d --build simulate

# 500-device @ 5s load sim (pair with make seed-heavy). Wipe PG volume after Timescale image switch:
#   make compose-down && make compose-up && make seed-heavy && make compose-sim-heavy
compose-sim-heavy:
ifeq ($(OS),Windows_NT)
	powershell -Command "$$env:OSTOUL_SIM_HEAVY='1'; $$env:OSTOUL_SIM_INTERVAL='5s'; $$env:OSTOUL_SIM_WORKERS='64'; docker compose --env-file .env -f deploy/docker/docker-compose.yml --profile sim up -d --build --force-recreate simulate"
else
	OSTOUL_SIM_HEAVY=1 OSTOUL_SIM_INTERVAL=5s OSTOUL_SIM_WORKERS=64 docker compose --env-file .env -f deploy/docker/docker-compose.yml --profile sim up -d --build --force-recreate simulate
endif

# 500@5s with ~60% parked (TSO S5 storage proof). Pair with seed-heavy + TSO flags on.
compose-sim-parked-heavy:
ifeq ($(OS),Windows_NT)
	powershell -Command "$$env:OSTOUL_SIM_HEAVY='1'; $$env:OSTOUL_SIM_INTERVAL='5s'; $$env:OSTOUL_SIM_WORKERS='64'; $$env:OSTOUL_SIM_PARKED_RATIO='0.6'; docker compose --env-file .env -f deploy/docker/docker-compose.yml --profile sim up -d --build --force-recreate simulate"
else
	OSTOUL_SIM_HEAVY=1 OSTOUL_SIM_INTERVAL=5s OSTOUL_SIM_WORKERS=64 OSTOUL_SIM_PARKED_RATIO=0.6 docker compose --env-file .env -f deploy/docker/docker-compose.yml --profile sim up -d --build --force-recreate simulate
endif

# Stress past ~100 pos/s: 500 devices @ 1s (~500/s target). Pair with seed-heavy.
compose-sim-stress:
ifeq ($(OS),Windows_NT)
	powershell -Command "$$env:OSTOUL_SIM_HEAVY='1'; $$env:OSTOUL_SIM_INTERVAL='1s'; $$env:OSTOUL_SIM_WORKERS='128'; docker compose --env-file .env -f deploy/docker/docker-compose.yml --profile sim up -d --build --force-recreate simulate"
else
	OSTOUL_SIM_HEAVY=1 OSTOUL_SIM_INTERVAL=1s OSTOUL_SIM_WORKERS=128 docker compose --env-file .env -f deploy/docker/docker-compose.yml --profile sim up -d --build --force-recreate simulate
endif

# 15m steady-state gate after seed-heavy + compose-sim-heavy (override with OSTOUL_LOAD_WINDOW_SEC).
# Optional Kafka interruption: OSTOUL_LOAD_KAFKA_PAUSE=1
# Staging notes: docs/features/scale-500.md; A10 is not closed until this passes on staging.
load-acceptance:
ifeq ($(OS),Windows_NT)
	powershell -ExecutionPolicy Bypass -File ./scripts/load-acceptance.ps1
else
	bash ./scripts/load-acceptance.sh
endif

# A9: pg_dump → restore to scratch DB → smoke counts → drop scratch (stack must be up).
backup-restore-drill:
ifeq ($(OS),Windows_NT)
	powershell -ExecutionPolicy Bypass -File ./scripts/backup-restore-drill.ps1
else
	bash ./scripts/backup-restore-drill.sh
endif

# Validate prod compose file parses (does not start the stack).
# OSTOUL_ENV_FILE points env_file at the example so local .env secrets are not required.
compose-prod-config:
ifeq ($(OS),Windows_NT)
	powershell -NoProfile -Command "$$env:OSTOUL_ENV_FILE='../../.env.production.example'; docker compose --env-file .env.production.example -f deploy/docker/docker-compose.prod.yml config | Out-Null; if ($$LASTEXITCODE -ne 0) { exit $$LASTEXITCODE }; Write-Host 'compose-prod-config: OK'"
else
	OSTOUL_ENV_FILE=../../.env.production.example docker compose --env-file .env.production.example -f deploy/docker/docker-compose.prod.yml config >/dev/null && echo "compose-prod-config: OK"
endif

# Staging A10 runbook driver (never customer prod DB). See docs/features/scale-500.md §Staging.
# Print-only by default; set OSTOUL_STAGING_A10_EXECUTE=1 to run the sequence on the staging host.
staging-a10:
ifeq ($(OS),Windows_NT)
	powershell -ExecutionPolicy Bypass -File ./scripts/staging-a10.ps1
else
	bash ./scripts/staging-a10.sh
endif

compose-down:
	docker compose --env-file .env -f deploy/docker/docker-compose.yml --profile sim down -v

compose-logs:
	docker compose --env-file .env -f deploy/docker/docker-compose.yml logs -f --tail=100
