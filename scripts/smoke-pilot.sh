#!/usr/bin/env bash
# Pilot smoke §11.1. Usage: make smoke-pilot
set -euo pipefail

API_BASE="${OSTOUL_API_BASE:-http://localhost:8080}"
EMAIL="${OSTOUL_SMOKE_EMAIL:-}"
PASSWORD="${OSTOUL_SMOKE_PASSWORD:-}"
ORG_ID="${OSTOUL_SMOKE_ORG_ID:-}"
ALLOW_SEED="${OSTOUL_SMOKE_ALLOW_SEED:-0}"
failed=0
gaps=()

pass() { echo "PASS: $1"; }
fail() { echo "FAIL: $1"; failed=$((failed + 1)); }
gap() { echo "GAP: $1"; gaps+=("$1"); }

echo "==> pilot smoke against ${API_BASE}"

for path in /health /ready; do
  code=$(curl -sS -o /dev/null -w '%{http_code}' --max-time 10 "${API_BASE}${path}" || echo 000)
  if [[ "$code" == "200" ]]; then pass "${path} → 200"; else fail "${path} → ${code}"; fi
done

used_seed=0
if [[ -z "$EMAIL" || -z "$PASSWORD" ]]; then
  if [[ "$ALLOW_SEED" == "1" ]]; then
    EMAIL="dispatcher@atlas-transport.ma"
    PASSWORD="password"
    used_seed=1
    gap "OSTOUL_SMOKE_EMAIL/PASSWORD unset — using local seed dispatcher (not prod posture)"
  else
    fail "set OSTOUL_SMOKE_EMAIL and OSTOUL_SMOKE_PASSWORD (bootstrap Admin), or OSTOUL_SMOKE_ALLOW_SEED=1"
    exit 1
  fi
fi

echo "==> login as ${EMAIL}"
login_json=$(curl -sS --max-time 15 -X POST "${API_BASE}/api/v1/auth/login" \
  -H 'Content-Type: application/json' \
  -d "{\"email\":\"${EMAIL}\",\"password\":\"${PASSWORD}\"}")
token=$(echo "$login_json" | sed -n 's/.*"accessToken"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p')
if [[ -z "$token" ]]; then
  fail "login failed: ${login_json}"
  exit 1
fi
pass "login (accessToken present)"
[[ "$used_seed" == "1" ]] && gap "authenticated via make seed user — staging/prod must use bootstrap Admin"

auth=(-H "Authorization: Bearer ${token}")
if [[ -z "$ORG_ID" ]]; then
  me_json=$(curl -sS --max-time 10 "${auth[@]}" "${API_BASE}/api/v1/auth/me" || true)
  ORG_ID=$(echo "$me_json" | sed -n 's/.*"tenantId"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p')
fi
if [[ -n "$ORG_ID" ]]; then auth+=(-H "X-Org-Id: ${ORG_ID}"); fi

probe() {
  local path="$1" label="$2"
  local body code
  body=$(curl -sS --max-time 15 -w '\n%{http_code}' "${auth[@]}" "${API_BASE}${path}" || true)
  code=$(echo "$body" | tail -n1)
  body=$(echo "$body" | sed '$d')
  if [[ "$code" == "200" ]]; then
    pass "${label} → 200"
    echo "$body"
  else
    fail "${label} → ${code}"
    echo ""
  fi
}

pos=$(probe "/api/v1/vehicles/positions" "positions")
if [[ -n "$pos" ]] && ! echo "$pos" | grep -q '"lat"\|"latitude"\|"vehicleId"'; then
  gap "positions empty — map needs devices/telemetry (bootstrap Admin alone has no fleet)"
fi

trips=$(probe "/api/v1/trips?limit=5" "trips")
alerts=$(probe "/api/v1/alerts?limit=5" "alerts")
jobs=$(probe "/api/v1/jobs?limit=5" "jobs")
if [[ -n "$jobs" ]] && ! echo "$jobs" | grep -q '"id"'; then
  gap "jobs empty — PoD path needs a dispatch job"
fi

qcode=$(curl -sS -o /dev/null -w '%{http_code}' --max-time 10 \
  "${API_BASE}/api/v1/fleets?access_token=${token}" || echo 000)
if [[ "$qcode" == "401" ]]; then pass "query access_token on /fleets → 401"
else fail "query access_token on /fleets expected 401, got ${qcode}"; fi

echo ""
echo "=== pilot smoke summary ==="
if (( ${#gaps[@]} > 0 )); then
  echo "Gaps (${#gaps[@]}):"
  for g in "${gaps[@]}"; do echo "  - $g"; done
fi
if (( failed > 0 )); then
  echo "FAIL: ${failed} check(s)"
  exit 1
fi
echo "PASS: pilot smoke (see gaps above if any)"
