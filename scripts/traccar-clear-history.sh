#!/usr/bin/env bash
# P0-3: bound Traccar position/event history. Ostoul remains the system of record
# (ADR-0001); Traccar history is a short debug / forward-retry buffer only.
#
# Default Compose uses embedded H2 → this script stops Traccar, deletes in
# batches (never removing a device's current positionId), optionally COMPACTs,
# then starts Traccar again. DELETE reduces logical inventory; COMPACT may
# reclaim filesystem bytes but is slow and I/O heavy.
#
# Preferred long-term: point Traccar at MySQL/Postgres and use online deletes
# (TRACCAR_BACKEND=mysql) without stopping ingest. See docs/deploy.md §9.4.
#
# Local:
#   bash scripts/traccar-clear-history.sh
#   TRACCAR_HISTORY_DAYS=2 TRACCAR_COMPACT=1 bash scripts/traccar-clear-history.sh
#   TRACCAR_DRY_RUN=1 bash scripts/traccar-clear-history.sh
#
# Production:
#   COMPOSE_FILE=deploy/docker/docker-compose.prod.yml \
#   COMPOSE_ENV_FILE=/opt/ostoul/.env \
#   bash scripts/traccar-clear-history.sh
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

COMPOSE_FILE="${COMPOSE_FILE:-deploy/docker/docker-compose.yml}"
COMPOSE_ENV_FILE="${COMPOSE_ENV_FILE:-.env}"
TRACCAR_BACKEND="${TRACCAR_BACKEND:-h2}"
TRACCAR_HISTORY_DAYS="${TRACCAR_HISTORY_DAYS:-2}"
TRACCAR_CLEAR_BATCH="${TRACCAR_CLEAR_BATCH:-10000}"
TRACCAR_COMPACT="${TRACCAR_COMPACT:-0}"
TRACCAR_CLEAR_LOGS="${TRACCAR_CLEAR_LOGS:-1}"
TRACCAR_DRY_RUN="${TRACCAR_DRY_RUN:-0}"
TRACCAR_MAX_BATCHES="${TRACCAR_MAX_BATCHES:-10000}"

TRACCAR_MYSQL_HOST="${TRACCAR_MYSQL_HOST:-}"
TRACCAR_MYSQL_PORT="${TRACCAR_MYSQL_PORT:-3306}"
TRACCAR_MYSQL_DB="${TRACCAR_MYSQL_DB:-traccar}"
TRACCAR_MYSQL_USER="${TRACCAR_MYSQL_USER:-root}"
TRACCAR_MYSQL_PASSWORD="${TRACCAR_MYSQL_PASSWORD:-}"

compose() {
  if [[ -n "$COMPOSE_ENV_FILE" && -f "$COMPOSE_ENV_FILE" ]]; then
    docker compose --env-file "$COMPOSE_ENV_FILE" -f "$COMPOSE_FILE" "$@"
  else
    docker compose -f "$COMPOSE_FILE" "$@"
  fi
}

die() {
  printf 'ERROR: %s\n' "$*" >&2
  exit 2
}

require_compose_file() {
  [[ -f "$COMPOSE_FILE" ]] || die "compose file not found: $COMPOSE_FILE"
}

require_positive_int() {
  local name="$1" value="$2"
  [[ "$value" =~ ^[1-9][0-9]*$ ]] || die "$name must be a positive integer (got '$value')"
}

section() {
  printf '\n===== %s =====\n' "$1"
}

measure_data_dir() {
  compose run --rm --no-deps --entrypoint sh traccar -c \
    'printf "data_dir="; du -sh /opt/traccar/data | awk "{print \$1}"; ls -lah /opt/traccar/data'
}

# Run SQL against the embedded H2 file. Traccar must be stopped (exclusive lock).
h2_sql() {
  local sql="$1"
  # Glob must expand; a quoted '/opt/traccar/lib/h2-*.jar' fails ClassNotFoundException.
  compose run --rm --no-deps --entrypoint sh traccar -c \
    "H2JAR=\$(ls /opt/traccar/lib/h2-*.jar | head -1)
     java -cp \"\$H2JAR\" org.h2.tools.Shell \
      -url 'jdbc:h2:/opt/traccar/data/database;ACCESS_MODE_DATA=rw' \
      -user sa -password '' \
      -sql \"$sql\""
}

# First integer token on a non-header line from H2 Shell output.
h2_count() {
  local sql="$1"
  local out
  out="$(h2_sql "$sql")"
  echo "$out" | awk '
    /^[[:space:]]*[0-9]+[[:space:]]*$/ { print $1; found=1; exit }
    /^[[:space:]]*[0-9]+[[:space:]]+[0-9]+/ { print $2; found=1; exit }
    END { if (!found) exit 1 }
  ' || {
    printf 'ERROR: could not parse H2 count from:\n%s\n' "$out" >&2
    exit 2
  }
}

mysql_sql() {
  local sql="$1"
  [[ -n "$TRACCAR_MYSQL_HOST" ]] || die "TRACCAR_BACKEND=mysql requires TRACCAR_MYSQL_HOST"
  if command -v mysql >/dev/null 2>&1; then
    mysql -h "$TRACCAR_MYSQL_HOST" -P "$TRACCAR_MYSQL_PORT" -u "$TRACCAR_MYSQL_USER" \
      ${TRACCAR_MYSQL_PASSWORD:+-p"$TRACCAR_MYSQL_PASSWORD"} \
      -D "$TRACCAR_MYSQL_DB" -vve "$sql"
    return
  fi
  local network
  network="$(compose ps -q traccar 2>/dev/null | head -1)"
  if [[ -n "$network" ]]; then
    network="$(docker inspect -f '{{range $k,$v := .NetworkSettings.Networks}}{{println $k}}{{end}}' "$network" | head -1)"
  fi
  [[ -n "$network" ]] || network=docker_default
  docker run --rm --network "$network" mysql:8.0 \
    mysql -h "$TRACCAR_MYSQL_HOST" -P "$TRACCAR_MYSQL_PORT" -u "$TRACCAR_MYSQL_USER" \
      ${TRACCAR_MYSQL_PASSWORD:+-p"$TRACCAR_MYSQL_PASSWORD"} \
      -D "$TRACCAR_MYSQL_DB" -vve "$sql"
}

print_h2_inventory() {
  local label="$1"
  section "H2 logical inventory ($label)"
  local positions positions_old events events_old devices
  positions="$(h2_count 'SELECT COUNT(*) FROM tc_positions')"
  positions_old="$(h2_count "SELECT COUNT(*) FROM tc_positions
WHERE fixtime < DATEADD('DAY', -$TRACCAR_HISTORY_DAYS, CURRENT_TIMESTAMP)
  AND id NOT IN (SELECT positionid FROM tc_devices WHERE positionid IS NOT NULL)")"
  events="$(h2_count 'SELECT COUNT(*) FROM tc_events')"
  events_old="$(h2_count "SELECT COUNT(*) FROM tc_events
WHERE eventtime < DATEADD('DAY', -$TRACCAR_HISTORY_DAYS, CURRENT_TIMESTAMP)")"
  devices="$(h2_count 'SELECT COUNT(*) FROM tc_devices')"
  printf 'tc_positions=%s (deletable_old=%s)\n' "$positions" "$positions_old"
  printf 'tc_events=%s (deletable_old=%s)\n' "$events" "$events_old"
  printf 'tc_devices=%s\n' "$devices"
}

delete_h2_batches() {
  local table="$1"
  local count_sql="$2"
  local delete_sql="$3"
  local i=0
  local remaining
  while (( i < TRACCAR_MAX_BATCHES )); do
    i=$((i + 1))
    remaining="$(h2_count "$count_sql")"
    printf '%s remaining_old=%s batch=%s\n' "$table" "$remaining" "$i"
    if [[ "$remaining" == "0" ]]; then
      break
    fi
    h2_sql "$delete_sql" >/dev/null
  done
}

clear_h2() {
  section "filesystem inventory (before, via volume)"
  measure_data_dir

  section "stop traccar (H2 requires exclusive access)"
  compose stop traccar

  print_h2_inventory before

  if [[ "$TRACCAR_DRY_RUN" == "1" ]]; then
    printf 'DRY_RUN=1 — no DELETE/COMPACT; restarting traccar.\n'
    compose start traccar
    return 0
  fi

  section "delete aged tc_positions (keep current device positionId)"
  delete_h2_batches tc_positions \
    "SELECT COUNT(*) FROM tc_positions
WHERE fixtime < DATEADD('DAY', -$TRACCAR_HISTORY_DAYS, CURRENT_TIMESTAMP)
  AND id NOT IN (SELECT positionid FROM tc_devices WHERE positionid IS NOT NULL)" \
    "DELETE FROM tc_positions
WHERE fixtime < DATEADD('DAY', -$TRACCAR_HISTORY_DAYS, CURRENT_TIMESTAMP)
  AND id NOT IN (SELECT positionid FROM tc_devices WHERE positionid IS NOT NULL)
LIMIT $TRACCAR_CLEAR_BATCH"

  section "delete aged tc_events"
  delete_h2_batches tc_events \
    "SELECT COUNT(*) FROM tc_events
WHERE eventtime < DATEADD('DAY', -$TRACCAR_HISTORY_DAYS, CURRENT_TIMESTAMP)" \
    "DELETE FROM tc_events
WHERE eventtime < DATEADD('DAY', -$TRACCAR_HISTORY_DAYS, CURRENT_TIMESTAMP)
LIMIT $TRACCAR_CLEAR_BATCH"

  if [[ "$TRACCAR_COMPACT" == "1" ]]; then
    section "H2 SHUTDOWN COMPACT (may take long; reclaim is best-effort)"
    h2_sql 'SHUTDOWN COMPACT;' || true
  fi

  if [[ "$TRACCAR_CLEAR_LOGS" == "1" ]]; then
    section "clear Traccar logs older than ${TRACCAR_HISTORY_DAYS} days"
    compose run --rm --no-deps --entrypoint sh traccar -c \
      "find /opt/traccar/logs -type f -mtime +$TRACCAR_HISTORY_DAYS -print -delete 2>/dev/null || true"
  fi

  print_h2_inventory after

  section "start traccar"
  compose start traccar
  sleep 2

  section "filesystem inventory (after)"
  measure_data_dir || true

  printf '\nCLEAR_HISTORY_COMPLETE backend=h2 days=%s compact=%s\n' \
    "$TRACCAR_HISTORY_DAYS" "$TRACCAR_COMPACT"
  printf 'Note: logical row counts should drop; H2 .mv.db size often shrinks only after COMPACT.\n'
}

clear_mysql() {
  section "MySQL online clear (Traccar can stay up)"
  if [[ "$TRACCAR_DRY_RUN" == "1" ]]; then
    mysql_sql "SELECT COUNT(*) AS positions FROM tc_positions;
SELECT COUNT(*) AS positions_old FROM tc_positions
 WHERE fixTime < DATE(DATE_ADD(NOW(), INTERVAL -$TRACCAR_HISTORY_DAYS DAY))
   AND id NOT IN (SELECT positionId FROM tc_devices WHERE positionId IS NOT NULL);
SELECT COUNT(*) AS events FROM tc_events;
SELECT COUNT(*) AS events_old FROM tc_events
 WHERE eventTime < DATE(DATE_ADD(NOW(), INTERVAL -$TRACCAR_HISTORY_DAYS DAY));"
    printf 'DRY_RUN=1 — no DELETE performed.\n'
    return 0
  fi

  local result=""
  while [[ "$result" != *" 0 rows affected"* ]]; do
    result="$(mysql_sql "DELETE FROM tc_positions
WHERE fixTime < DATE(DATE_ADD(NOW(), INTERVAL -$TRACCAR_HISTORY_DAYS DAY))
  AND id NOT IN (SELECT positionId FROM tc_devices WHERE positionId IS NOT NULL)
LIMIT $TRACCAR_CLEAR_BATCH" 2>&1 || true)"
    printf '%s\n' "$result"
    sleep 1
  done

  result=""
  while [[ "$result" != *" 0 rows affected"* ]]; do
    result="$(mysql_sql "DELETE FROM tc_events
WHERE eventTime < DATE(DATE_ADD(NOW(), INTERVAL -$TRACCAR_HISTORY_DAYS DAY))
LIMIT $TRACCAR_CLEAR_BATCH" 2>&1 || true)"
    printf '%s\n' "$result"
    sleep 1
  done

  printf '\nCLEAR_HISTORY_COMPLETE backend=mysql days=%s\n' "$TRACCAR_HISTORY_DAYS"
}

require_compose_file
require_positive_int TRACCAR_HISTORY_DAYS "$TRACCAR_HISTORY_DAYS"
require_positive_int TRACCAR_CLEAR_BATCH "$TRACCAR_CLEAR_BATCH"
(( TRACCAR_HISTORY_DAYS <= 14 )) || die "TRACCAR_HISTORY_DAYS=$TRACCAR_HISTORY_DAYS looks high for P0-3 (use 1–3)"

section "baseline identity"
printf 'captured_at_utc=%s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)"
printf 'compose_file=%s\n' "$COMPOSE_FILE"
printf 'backend=%s history_days=%s batch=%s compact=%s dry_run=%s\n' \
  "$TRACCAR_BACKEND" "$TRACCAR_HISTORY_DAYS" "$TRACCAR_CLEAR_BATCH" \
  "$TRACCAR_COMPACT" "$TRACCAR_DRY_RUN"

case "$TRACCAR_BACKEND" in
  h2) clear_h2 ;;
  mysql) clear_mysql ;;
  *) die "unsupported TRACCAR_BACKEND=$TRACCAR_BACKEND (h2|mysql)" ;;
esac
