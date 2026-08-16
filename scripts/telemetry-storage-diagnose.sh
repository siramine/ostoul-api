#!/usr/bin/env bash
# Read-only storage baseline for P0-0. It does not stop services, delete data,
# alter Kafka topics, vacuum PostgreSQL, or create/attach Docker volumes.
#
# Local:
#   bash scripts/telemetry-storage-diagnose.sh
#
# Production:
#   COMPOSE_FILE=deploy/docker/docker-compose.prod.yml \
#   COMPOSE_ENV_FILE=/opt/ostoul/.env \
#   bash scripts/telemetry-storage-diagnose.sh
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

COMPOSE_FILE="${COMPOSE_FILE:-deploy/docker/docker-compose.yml}"
COMPOSE_ENV_FILE="${COMPOSE_ENV_FILE:-.env}"
TOPICS="ostoul.positions.raw,ostoul.events,ostoul.positions.raw.dlq,ostoul.events.dlq"

compose() {
  if [[ -n "$COMPOSE_ENV_FILE" && -f "$COMPOSE_ENV_FILE" ]]; then
    docker compose --env-file "$COMPOSE_ENV_FILE" -f "$COMPOSE_FILE" "$@"
  else
    docker compose -f "$COMPOSE_FILE" "$@"
  fi
}

section() {
  printf '\n===== %s =====\n' "$1"
}

require_running() {
  local service="$1"
  local container_id
  container_id="$(compose ps -q "$service")"
  if [[ -z "$container_id" ]] || [[ "$(docker inspect --format '{{.State.Running}}' "$container_id")" != "true" ]]; then
    printf 'ERROR: compose service %s is not running under %s\n' "$service" "$COMPOSE_FILE" >&2
    exit 2
  fi
}

if [[ ! -f "$COMPOSE_FILE" ]]; then
  printf 'ERROR: compose file not found: %s\n' "$COMPOSE_FILE" >&2
  exit 2
fi

for service in postgres kafka traccar; do
  require_running "$service"
done

section "baseline identity"
printf 'captured_at_utc=%s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)"
printf 'host=%s\n' "$(hostname)"
printf 'compose_file=%s\n' "$COMPOSE_FILE"
if [[ -n "$COMPOSE_ENV_FILE" && -f "$COMPOSE_ENV_FILE" ]]; then
  printf 'compose_env_file=%s\n' "$COMPOSE_ENV_FILE"
else
  printf 'compose_env_file=<not used>\n'
fi
compose ps

section "host Docker disk inventory"
docker system df -v

section "actual service mounts"
for service in postgres kafka traccar; do
  printf '\n-- %s --\n' "$service"
  docker inspect "$(compose ps -q "$service")" \
    --format '{{range .Mounts}}{{printf "%s\t%s\t%s\t%s\n" .Type .Name .Source .Destination}}{{end}}'
done

section "mounted filesystem usage"
compose exec -T postgres sh -c "df -h /var/lib/postgresql/data; du -sh /var/lib/postgresql/data"
compose exec -T kafka sh -c "df -h /var/lib/kafka/data; du -sh /var/lib/kafka/data"
compose exec -T traccar sh -c "df -h /opt/traccar/data; du -sh /opt/traccar/data"

section "Kafka effective log.dirs (must be on named volume)"
# apache/kafka defaults to /tmp/kafka-logs when KAFKA_LOG_DIRS is unset; the
# ostoul_kafka mount at /var/lib/kafka/data then stays empty across restarts.
compose exec -T kafka sh -c '
  set -e
  echo "KAFKA_LOG_DIRS=${KAFKA_LOG_DIRS:-<unset>}"
  echo "-- runtime broker log.dirs --"
  /opt/kafka/bin/kafka-configs.sh --bootstrap-server kafka:29092 \
    --entity-type brokers --entity-name 1 --describe --all 2>/dev/null \
    | grep -E "^  log\\.dirs=" || true
  echo "-- path sizes --"
  for d in /var/lib/kafka/data /tmp/kafka-logs /tmp/kraft-combined-logs; do
    if [[ -d "$d" ]]; then
      du -sh "$d" 2>/dev/null || true
      ls -la "$d" 2>/dev/null | head -8 || true
    else
      echo "$d: <missing>"
    fi
  done
  mounted_bytes="$(du -sb /var/lib/kafka/data 2>/dev/null | cut -f1)"
  tmp_bytes=0
  for d in /tmp/kafka-logs /tmp/kraft-combined-logs; do
    if [[ -d "$d" ]]; then
      b="$(du -sb "$d" 2>/dev/null | cut -f1)"
      tmp_bytes=$((tmp_bytes + ${b:-0}))
    fi
  done
  if [[ "${KAFKA_LOG_DIRS:-}" != "/var/lib/kafka/data" ]]; then
    echo "WARN: KAFKA_LOG_DIRS should be /var/lib/kafka/data (got ${KAFKA_LOG_DIRS:-<unset>})" >&2
  fi
  if [[ "${mounted_bytes:-0}" -lt 4096 && "${tmp_bytes:-0}" -gt 1048576 ]]; then
    echo "WARN: named volume mount looks empty while /tmp kafka logs have data; broker is likely not using ostoul_kafka" >&2
  fi
'

section "PostgreSQL relation and retention inventory"
compose exec -T postgres sh -c \
  'exec psql -X -U "$POSTGRES_USER" -d "$POSTGRES_DB" -v ON_ERROR_STOP=1' <<'SQL'
\pset pager off
\timing on

-- Parent/table pg_total_relation_size('positions') often under-reports hypertables
-- (chunks live as separate relations). Prefer hypertable_detailed_size below.
SELECT
  n.nspname AS schema,
  c.relname AS relation,
  pg_size_pretty(pg_total_relation_size(c.oid)) AS total,
  pg_size_pretty(pg_relation_size(c.oid)) AS heap,
  pg_size_pretty(pg_indexes_size(c.oid)) AS indexes,
  pg_size_pretty(
    pg_total_relation_size(c.oid)
    - pg_relation_size(c.oid)
    - pg_indexes_size(c.oid)
  ) AS toast_other
FROM pg_class c
JOIN pg_namespace n ON n.oid = c.relnamespace
WHERE n.nspname = 'public'
  AND c.relkind IN ('r', 'm', 'p')
ORDER BY pg_total_relation_size(c.oid) DESC
LIMIT 40;

-- Canonical positions footprint (parent + chunks + indexes + toast).
SELECT * FROM hypertable_detailed_size('positions');
SELECT chunk_name, pg_size_pretty(total_bytes) AS total
FROM chunks_detailed_size('positions')
ORDER BY total_bytes DESC
LIMIT 10;

SELECT
  count(*) FILTER (WHERE published_at IS NULL) AS unpublished,
  count(*) FILTER (WHERE published_at IS NOT NULL) AS published,
  count(*) AS total,
  pg_size_pretty(pg_total_relation_size('event_outbox')) AS total_size,
  min(created_at) AS oldest,
  max(created_at) AS newest
FROM event_outbox;

SELECT
  count(*) AS processed_rows,
  count(DISTINCT consumer_name) AS consumers,
  pg_size_pretty(pg_total_relation_size('processed_events')) AS total_size,
  min(processed_at) AS oldest,
  max(processed_at) AS newest
FROM processed_events;

SELECT consumer_name, count(*)
FROM processed_events
GROUP BY 1
ORDER BY 2 DESC;

SELECT relname, n_live_tup, n_dead_tup, last_autovacuum, last_vacuum
FROM pg_stat_user_tables
WHERE relname IN ('event_outbox', 'processed_events', 'traccar_webhook_audit')
ORDER BY relname;

-- P0-1: prune predicate plans (cutoff = now() - retain defaults)
EXPLAIN (COSTS OFF)
SELECT ctid FROM processed_events
WHERE processed_at < now() - interval '72 hours'
LIMIT 5000;

EXPLAIN (COSTS OFF)
SELECT ctid FROM traccar_webhook_audit
WHERE received_at < now() - interval '24 hours'
LIMIT 5000;

EXPLAIN (COSTS OFF)
SELECT ctid FROM event_outbox
WHERE published_at IS NOT NULL AND published_at < now() - interval '12 hours'
LIMIT 5000;

SELECT indexname, indexdef
FROM pg_indexes
WHERE tablename IN ('processed_events', 'event_outbox', 'traccar_webhook_audit')
ORDER BY tablename, indexname;
SQL

section "Kafka topic layout and bytes"
compose exec -T kafka \
  /opt/kafka/bin/kafka-topics.sh --bootstrap-server kafka:29092 --describe
compose exec -T kafka \
  /opt/kafka/bin/kafka-log-dirs.sh --bootstrap-server kafka:29092 \
  --describe --topic-list "$TOPICS"

section "Kafka effective topic retention"
for topic in ostoul.positions.raw ostoul.events ostoul.positions.raw.dlq ostoul.events.dlq; do
  compose exec -T kafka \
    /opt/kafka/bin/kafka-configs.sh --bootstrap-server kafka:29092 \
    --entity-type topics --entity-name "$topic" --describe
done

section "Kafka broker defaults"
compose exec -T kafka \
  /opt/kafka/bin/kafka-configs.sh --bootstrap-server kafka:29092 \
  --entity-type brokers --entity-name 1 --describe --all

printf '\nBASELINE_COMPLETE: no service, topic, database, or volume changes were made.\n'
