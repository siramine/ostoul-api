#!/usr/bin/env bash
# Staging A10 load gate: seed-heavy → compose-sim-heavy → make load-acceptance
# NEVER run against a customer production database.
#
# Usage:
#   make staging-a10
#   OSTOUL_STAGING_A10_EXECUTE=1 make staging-a10
#
# Use local/dev compose (sim profile), not docker-compose.prod.yml.
# Record PASS evidence in docs/features/scale-500.md before marking Done.

set -euo pipefail

cat <<'EOF'
=== Ostoul staging A10 (scale-500) ===
NEVER: customer prod DB, make seed on customer data, or marketing Done without PASS.

Target stack: local/dev compose (deploy/docker/docker-compose.yml) + sim profile
  — mirrors the 2026-08-08 local A10 PASS path.
  — do NOT use docker-compose.prod.yml for this gate (no simulate binary).

Sequence:
  1) make compose-down
  2) make compose-up
  3) make seed-heavy
  4) make compose-sim-heavy
  5) wait until ingest-http processed_ok rate is steady (~≥100/s)
  6) make load-acceptance
  7) record metrics in docs/features/scale-500.md (staging snapshot table)

Gates: see docs/features/scale-500.md.
After PASS on staging VPS only: mark A10 staging Done in go-live docs.
EOF

if [[ "${OSTOUL_STAGING_A10_EXECUTE:-0}" != "1" ]]; then
  echo ""
  echo "A10 staging: NOT EXECUTED (print-only). Set OSTOUL_STAGING_A10_EXECUTE=1 on the staging host to run."
  echo "A10 staging status: OPEN (needs real PASS evidence)."
  exit 0
fi

if [[ "${OSTOUL_STAGING_A10_ALLOW_PROD:-0}" == "1" ]]; then
  echo "REFUSING: OSTOUL_STAGING_A10_ALLOW_PROD is set. This gate must not target customer prod."
  exit 2
fi

echo ""
echo "==> EXECUTE: compose-down"
make compose-down
echo "==> EXECUTE: compose-up"
make compose-up
echo "==> EXECUTE: seed-heavy"
make seed-heavy
echo "==> EXECUTE: compose-sim-heavy"
make compose-sim-heavy
echo "==> waiting 90s for sim steady-state before load-acceptance"
sleep 90
echo "==> EXECUTE: load-acceptance"
make load-acceptance
echo "A10 staging: load-acceptance PASS — append evidence to docs/features/scale-500.md before marking Done in go-live docs."
