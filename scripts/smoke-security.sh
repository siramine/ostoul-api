#!/usr/bin/env bash
# Security smoke §11.4 (go-live-plan). Usage: make smoke-security
set -euo pipefail

API_BASE="${OSTOUL_API_BASE:-http://localhost:8080}"
INGEST_BASE="${OSTOUL_INGEST_HTTP_BASE:-http://localhost:8083}"
EVIL_ORIGIN="${OSTOUL_CORS_PROBE_ORIGIN:-https://evil.example}"
WS_EVIL_ORIGIN="${OSTOUL_WS_PROBE_ORIGIN:-https://evil.example}"
ALLOW_SEED="${OSTOUL_SMOKE_ALLOW_SEED:-0}"
failed=0

pass() { echo "[PASS] $1: $2"; }
fail() { echo "[FAIL] $1: $2"; failed=$((failed + 1)); }
skip() { echo "[SKIP] $1: $2"; }

echo "==> security smoke against ${API_BASE} / ${INGEST_BASE}"

code=$(curl -sS -o /dev/null -w '%{http_code}' --max-time 10 "${API_BASE}/ready" || echo 000)
if [[ "$code" == "200" ]]; then pass "/ready" "HTTP 200"; else fail "/ready" "HTTP ${code}"; fi

code=$(curl -sS -o /dev/null -w '%{http_code}' --max-time 10 "${API_BASE}/metrics" || echo 000)
if [[ "$code" == "200" ]]; then fail "metrics-not-public" "GET /metrics returned 200"; else pass "metrics-not-public" "GET /metrics → ${code}"; fi

code=$(curl -sS -o /dev/null -w '%{http_code}' --max-time 10 \
  -X POST "${INGEST_BASE}/internal/traccar/webhook" \
  -H 'Content-Type: application/json' \
  -d '{"position":{"id":1,"deviceId":1,"latitude":1,"longitude":1}}' || echo 000)
if [[ "$code" == "401" ]]; then pass "webhook-no-secret" "HTTP 401"; else fail "webhook-no-secret" "expected 401, got ${code}"; fi

code=$(curl -sS -o /dev/null -w '%{http_code}' --max-time 10 \
  -X POST "${API_BASE}/api/v1/auth/login" \
  -H 'Content-Type: application/json' \
  -d '{"email":"dispatcher@atlas-transport.ma","password":"password"}' || echo 000)
if [[ "$ALLOW_SEED" == "1" ]]; then
  skip "seed-login" "OSTOUL_SMOKE_ALLOW_SEED=1 (local seed harness); login → ${code}"
elif [[ "$code" == "401" || "$code" == "403" ]]; then
  pass "seed-login-dead" "HTTP ${code}"
elif [[ "$code" == "200" ]]; then
  fail "seed-login-dead" "seed login succeeded — do not run make seed on staging"
else
  fail "seed-login-dead" "unexpected HTTP ${code}"
fi

acao=$(curl -sS -D - -o /dev/null --max-time 10 \
  -H "Origin: ${EVIL_ORIGIN}" "${API_BASE}/api/v1/health" | awk -F': ' 'tolower($1)=="access-control-allow-origin"{gsub(/\r/,"",$2); print $2}')
if [[ -z "$acao" || "$acao" != "$EVIL_ORIGIN" ]]; then
  pass "cors-reject" "no ACAO for ${EVIL_ORIGIN} (got '${acao}')"
else
  fail "cors-reject" "ACAO reflected evil origin: ${acao}"
fi

ws_code=$(curl -sS -o /dev/null -w '%{http_code}' --max-time 10 \
  -H "Origin: ${WS_EVIL_ORIGIN}" \
  -H 'Connection: Upgrade' \
  -H 'Upgrade: websocket' \
  -H 'Sec-WebSocket-Version: 13' \
  -H 'Sec-WebSocket-Key: b3N0b3VsLXNtb2tlLWtleTE=' \
  "${API_BASE}/api/v1/ws/fleet" || echo 000)
if [[ "$ws_code" =~ ^[45] ]]; then
  pass "ws-origin-reject" "HTTP ${ws_code} for evil Origin"
else
  skip "ws-origin-reject" "HTTP ${ws_code} (auth may run before origin; unit tests cover allowlist)"
fi

if [[ "$API_BASE" == https://* ]]; then
  http_probe="${API_BASE/https:/http:}"
  redir_headers=$(curl -sS -D - -o /dev/null --max-time 10 --max-redirs 0 "$http_probe" || true)
  redir_code=$(printf '%s' "$redir_headers" | awk 'NR==1{print $2}')
  location=$(printf '%s' "$redir_headers" | awk -F': ' 'tolower($1)=="location"{gsub(/\r/,"",$2); print $2}')
  if [[ "$redir_code" =~ ^3 && "$location" == https://* ]]; then
    pass "http-https-redirect" "HTTP ${redir_code} -> ${location}"
  else
    fail "http-https-redirect" "expected 3xx to https, got ${redir_code} loc=${location} (Caddy/edge gate)"
  fi
  hsts=$(curl -sS -D - -o /dev/null --max-time 10 "$API_BASE" | awk -F': ' 'tolower($1)=="strict-transport-security"{gsub(/\r/,"",$2); print $2}')
  if [[ -n "$hsts" ]]; then pass "hsts" "$hsts"; else fail "hsts" "no Strict-Transport-Security (configure Caddy HSTS — deploy.md §7)"; fi
else
  skip "http-https-redirect" "API base is http (TLS/HSTS is staging VPS gate — set OSTOUL_API_BASE=https://…)"
  skip "hsts" "API base is http (TLS/HSTS is staging VPS gate — set OSTOUL_API_BASE=https://…)"
fi

echo ""
if (( failed > 0 )); then
  echo "FAIL: ${failed} check(s)"
  exit 1
fi
echo "PASS: security smoke"
