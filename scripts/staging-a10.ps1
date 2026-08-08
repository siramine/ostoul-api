# Staging A10 load gate: seed-heavy -> compose-sim-heavy -> make load-acceptance
# NEVER run against a customer production database.
#
# Usage (on the staging host / laptop with disposable stack):
#   make staging-a10                          # print runbook + refuse Done
#   OSTOUL_STAGING_A10_EXECUTE=1 make staging-a10
#
# Prerequisites: Docker Compose, repo checkout, .env for *local/dev* compose
# (sim profile). Prod compose omits ostoul-simulate -- use docker-compose.yml
# for the load gate on a disposable staging box, not docker-compose.prod.yml.
#
# Evidence: append a Validation snapshot to docs/features/scale-500.md only
# after a real PASS. A10 staging stays open until then.

$ErrorActionPreference = "Stop"

Write-Host "=== Ostoul staging A10 (scale-500) ==="
Write-Host "NEVER: customer prod DB, make seed on customer data, or marketing Done without PASS."
Write-Host ""
Write-Host "Target stack: local/dev compose (deploy/docker/docker-compose.yml) + sim profile"
Write-Host "  - mirrors the 2026-08-08 local A10 PASS path."
Write-Host "  - do NOT use docker-compose.prod.yml for this gate (no simulate binary)."
Write-Host ""
Write-Host "Sequence:"
Write-Host "  1) make compose-down"
Write-Host "  2) make compose-up"
Write-Host "  3) make seed-heavy          # 500 vehicles"
Write-Host "  4) make compose-sim-heavy   # 500@5s ~= 100 pos/s"
Write-Host "  5) wait until ingest-http processed_ok rate is steady (~>=100/s)"
Write-Host "  6) make load-acceptance     # default 900s; override OSTOUL_LOAD_WINDOW_SEC"
Write-Host "  7) record metrics in docs/features/scale-500.md (staging snapshot table)"
Write-Host ""
Write-Host "Gates: rate >=100/s, errors/dlq/enqueue_errors = 0, lag/outbox/worker under"
Write-Host "thresholds, pipeline_delay_avg < 5s -- see docs/features/scale-500.md."
Write-Host "After PASS on staging VPS only: mark A10 staging Done in go-live docs."

if ($env:OSTOUL_STAGING_A10_EXECUTE -ne "1") {
  Write-Host ""
  Write-Host "A10 staging: NOT EXECUTED (print-only). Set OSTOUL_STAGING_A10_EXECUTE=1 on the staging host to run."
  Write-Host "A10 staging status: OPEN (needs real PASS evidence)."
  exit 0
}

if ($env:OSTOUL_STAGING_A10_ALLOW_PROD -eq "1") {
  Write-Host "REFUSING: OSTOUL_STAGING_A10_ALLOW_PROD is set. This gate must not target customer prod."
  exit 2
}

Write-Host ""
Write-Host "==> EXECUTE: compose-down"
make compose-down
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
Write-Host "==> EXECUTE: compose-up"
make compose-up
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
Write-Host "==> EXECUTE: seed-heavy"
make seed-heavy
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
Write-Host "==> EXECUTE: compose-sim-heavy"
make compose-sim-heavy
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
Write-Host "==> waiting 90s for sim steady-state before load-acceptance"
Start-Sleep -Seconds 90
Write-Host "==> EXECUTE: load-acceptance"
make load-acceptance
$code = $LASTEXITCODE
if ($code -ne 0) {
  Write-Host "A10 staging: FAIL (load-acceptance exit $code). Do not mark Done."
  exit $code
}
Write-Host "A10 staging: load-acceptance PASS -- append evidence to docs/features/scale-500.md before marking Done."
exit 0
