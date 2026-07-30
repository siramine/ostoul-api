.PHONY: run run-api run-ingest run-worker test tidy lint compose-up compose-down compose-logs compose-sim fmt vet migrate seed seed-light simulate simulate-heavy dlq reset-telemetry prune-telemetry test-integration check-boundaries smoke-traccar

run: run-api

run-api:
	go run ./cmd/api

run-ingest:
	go run ./cmd/ingest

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

# Delete aged positions / processed_events / webhook audit / published outbox in batches.
# Override retention with OSTOUL_RETAIN_POSITIONS (days or Go duration), etc.
prune-telemetry:
	go run ./cmd/prune-telemetry

# Live GPS simulator for seed_* vehicles (default: OsmAnd → Traccar, like real OBDs).
# Requires Postgres + Traccar on :5055 + API webhook from Traccar.
# OSTOUL_SIM_MODE=webhook|both to bypass or dual-path.
simulate:
	go run ./cmd/simulate

# Fire all seeded devices every 5s with a concurrent worker pool (pilot load).
# Pair with `make seed` (500 vehicles). Tune with OSTOUL_SIM_WORKERS (default 64).
simulate-heavy:
ifeq ($(OS),Windows_NT)
	powershell -Command "$$env:OSTOUL_SIM_HEAVY='1'; $$env:OSTOUL_SIM_INTERVAL='5s'; go run ./cmd/simulate"
else
	OSTOUL_SIM_HEAVY=1 OSTOUL_SIM_INTERVAL=5s go run ./cmd/simulate
endif

migrate:
	go run ./cmd/migrate

# Insert demo fleets/vehicles/devices/positions (default OSTOUL_SEED_COUNT=500).
# Requires Postgres (compose or local) and migrations applied. Idempotent for seed_* rows.
seed:
	go run ./cmd/seed

# Small curated fleet (8 vehicles) for quick UI demos.
seed-light:
ifeq ($(OS),Windows_NT)
	powershell -Command "$$env:OSTOUL_SEED_COUNT='8'; go run ./cmd/seed"
else
	OSTOUL_SEED_COUNT=8 go run ./cmd/seed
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

compose-up:
	docker compose -f deploy/docker/docker-compose.yml up -d --build --scale worker=3

# Start / rebuild the device simulator profile (does not tear down the rest of the stack).
compose-sim:
	docker compose -f deploy/docker/docker-compose.yml --profile sim up -d --build simulate

compose-down:
	docker compose -f deploy/docker/docker-compose.yml --profile sim down -v

compose-logs:
	docker compose -f deploy/docker/docker-compose.yml logs -f --tail=100
