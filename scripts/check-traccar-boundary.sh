#!/usr/bin/env bash
# Fails if packages outside internal/traccar import the traccar package.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
IMPORT='github.com/ostoul/ostoul-api/internal/traccar'
tmp="$(mktemp)"
trap 'rm -f "$tmp"' EXIT

# internal/ except internal/traccar — ignore comment-only lines
find "$ROOT/internal" -type f -name '*.go' ! -path '*/traccar/*' \
  -exec grep -nH -F "$IMPORT" {} + 2>/dev/null \
  | grep -vE ':[0-9]+:[[:space:]]*//' >>"$tmp" || true

# cmd/ except cmd/api (api may wire the webhook adapter)
find "$ROOT/cmd" -type f -name '*.go' ! -path '*/cmd/api/*' \
  -exec grep -nH -F "$IMPORT" {} + 2>/dev/null \
  | grep -vE ':[0-9]+:[[:space:]]*//' >>"$tmp" || true

if [[ -s "$tmp" ]]; then
  echo "Traccar boundary violation:"
  cat "$tmp"
  exit 1
fi

echo "Traccar boundary OK"
