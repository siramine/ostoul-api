#!/usr/bin/env bash
# Smoke: Traccar-shaped position → Ostoul webhook → /vehicles/positions
set -euo pipefail

API_BASE="${OSTOUL_API_BASE:-http://localhost:8080}"
INGEST_BASE="${OSTOUL_INGEST_HTTP_BASE:-http://localhost:8083}"
SECRET="${OSTOUL_TRACCAR_WEBHOOK_SECRET:-dev-webhook-secret}"
EMAIL="${OSTOUL_SMOKE_EMAIL:-dispatcher@atlas-transport.ma}"
PASSWORD="${OSTOUL_SMOKE_PASSWORD:-password}"

POS_ID="${SMOKE_POS_ID:-$((RANDOM + 900000))}"
LAT="33.5801"
LNG="-7.5912"
FIX_TIME="$(date -u +%Y-%m-%dT%H:%M:%SZ)"

echo "==> POST ${INGEST_BASE}/internal/traccar/webhook (deviceId=1001)"
curl -sfS -X POST "${INGEST_BASE}/internal/traccar/webhook" \
  -H "Content-Type: application/json" \
  -H "X-Ostoul-Webhook-Secret: ${SECRET}" \
  -d "{
    \"position\": {
      \"id\": ${POS_ID},
      \"deviceId\": 1001,
      \"latitude\": ${LAT},
      \"longitude\": ${LNG},
      \"speed\": 12.5,
      \"course\": 90,
      \"fixTime\": \"${FIX_TIME}\",
      \"attributes\": { \"ignition\": true, \"smoke\": true }
    }
  }" >/dev/null

echo "==> login"
LOGIN_JSON=$(curl -sfS -X POST "${API_BASE}/api/v1/auth/login" \
  -H "Content-Type: application/json" \
  -d "{\"email\":\"${EMAIL}\",\"password\":\"${PASSWORD}\"}")
TOKEN=$(printf '%s' "${LOGIN_JSON}" | sed -n 's/.*"accessToken"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p')
if [[ -z "${TOKEN}" ]]; then
  echo "login failed (empty token): ${LOGIN_JSON}" >&2
  exit 1
fi

echo "==> GET /api/v1/vehicles/positions"
BODY=$(curl -sfS "${API_BASE}/api/v1/vehicles/positions" \
  -H "Authorization: Bearer ${TOKEN}" \
  -H "X-Org-Id: org_atlas")

echo "${BODY}" | grep -q "traccar:1001:${POS_ID}" || {
  echo "expected position id traccar:1001:${POS_ID} not found in:" >&2
  echo "${BODY}" >&2
  exit 1
}
echo "${BODY}" | grep -q "seed_veh_1" || {
  echo "expected vehicleId seed_veh_1 not found" >&2
  echo "${BODY}" >&2
  exit 1
}
echo "${BODY}" | grep -q "${LAT}" || {
  echo "expected lat ${LAT} not found" >&2
  echo "${BODY}" >&2
  exit 1
}

echo "OK: Traccar position ingested with vehicleId"
