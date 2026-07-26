.PHONY: run run-api run-ingest run-worker test tidy lint compose-up compose-down compose-logs fmt vet migrate seed test-integration check-boundaries

run: run-api

run-api:
	go run ./cmd/api

run-ingest:
	go run ./cmd/ingest

run-worker:
	go run ./cmd/worker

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


compose-up:
	docker compose -f deploy/docker/docker-compose.yml up -d --build

compose-down:
	docker compose -f deploy/docker/docker-compose.yml down -v

compose-logs:
	docker compose -f deploy/docker/docker-compose.yml logs -f --tail=100
