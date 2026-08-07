#!/usr/bin/env bash
# Fails if packages outside internal/traccar import the traccar package.
# Composition roots (cmd/api, cmd/ingest-http, cmd/seed, cmd/simulate) may wire the adapter.
# Also fails if /internal/traccar/webhook is mux-registered outside cmd/ingest-http.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
IMPORT='github.com/ostoul/ostoul-api/internal/traccar'
WEBHOOK_PATH='/internal/traccar/webhook'
tmp="$(mktemp)"
trap 'rm -f "$tmp"' EXIT

# internal/ except internal/traccar — ignore comment-only lines
find "$ROOT/internal" -type f -name '*.go' ! -path '*/traccar/*' \
  -exec grep -nH -F "$IMPORT" {} + 2>/dev/null \
  | grep -vE ':[0-9]+:[[:space:]]*//' >>"$tmp" || true

# cmd/ except composition roots that wire the Traccar adapter
find "$ROOT/cmd" -type f -name '*.go' \
  ! -path '*/cmd/api/*' ! -path '*/cmd/ingest-http/*' ! -path '*/cmd/seed/*' ! -path '*/cmd/simulate/*' \
  -exec grep -nH -F "$IMPORT" {} + 2>/dev/null \
  | grep -vE ':[0-9]+:[[:space:]]*//' >>"$tmp" || true

if [[ -s "$tmp" ]]; then
  echo "Traccar boundary violation:"
  cat "$tmp"
  exit 1
fi

# Webhook HTTP route must only be mounted on ingest-http (not public API).
# Match mux Handle/HandleFunc registrations; ignore tests and docs.
webhook_hits="$(mktemp)"
trap 'rm -f "$tmp" "$webhook_hits"' EXIT
find "$ROOT/cmd" "$ROOT/internal" -type f -name '*.go' ! -name '*_test.go' \
  ! -path '*/cmd/ingest-http/*' \
  -exec grep -nH -E 'Handle(Func)?\([^)]*'"${WEBHOOK_PATH}" {} + 2>/dev/null >>"$webhook_hits" || true

if [[ -s "$webhook_hits" ]]; then
  echo "Traccar webhook route registered outside cmd/ingest-http:"
  cat "$webhook_hits"
  exit 1
fi

echo "Traccar boundary OK"
