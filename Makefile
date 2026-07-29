.PHONY: run run-api run-ingest run-worker test tidy lint compose-up compose-down compose-logs compose-sim fmt vet migrate seed test-integration check-boundaries smoke-traccar simulate dlq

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

# Live GPS simulator for seed_* vehicles (OsmAnd + Ostoul webhook).
# Requires Postgres + API (webhook enabled) + optional Traccar on :5055.
simulate:
	go run ./cmd/simulate

migrate:
	go run ./cmd/migrate

# Insert demo fleets/vehicles/devices/positions/alerts/trips/geofences for UI testing.
# Requires Postgres (compose or local) and migrations applied. Idempotent for seed_* rows.
seed:
	go run ./cmd/seed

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
	docker compose -f deploy/docker/docker-compose.yml up -d --build

# Start / rebuild the device simulator profile (does not tear down the rest of the stack).
compose-sim:
	docker compose -f deploy/docker/docker-compose.yml --profile sim up -d --build simulate

compose-down:
	docker compose -f deploy/docker/docker-compose.yml --profile sim down -v

compose-logs:
	docker compose -f deploy/docker/docker-compose.yml logs -f --tail=100
