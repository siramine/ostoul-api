#!/usr/bin/env bash
# Backup + restore-to-scratch smoke (A9).
# Usage (repo root, local compose stack up):
#   bash scripts/backup-restore-drill.sh
# Or against prod compose on a VPS:
#   COMPOSE_FILE=deploy/docker/docker-compose.prod.yml \
#   COMPOSE_ENV_FILE=/opt/ostoul/.env \
#   BACKUP_DIR=/opt/ostoul/backups \
#   bash scripts/backup-restore-drill.sh
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

COMPOSE_FILE="${COMPOSE_FILE:-deploy/docker/docker-compose.yml}"
COMPOSE_ENV_FILE="${COMPOSE_ENV_FILE:-.env}"
BACKUP_DIR="${BACKUP_DIR:-$ROOT/data/backups}"
PG_USER="${POSTGRES_USER:-ostoul}"
PG_DB="${POSTGRES_DB:-ostoul}"
SCRATCH_DB="${OSTOUL_RESTORE_SCRATCH_DB:-ostoul_restore_drill}"
STAMP="$(date -u +%Y%m%dT%H%M%SZ)"
DUMP="$BACKUP_DIR/ostoul-$STAMP.sql.gz"

mkdir -p "$BACKUP_DIR"

compose() {
  if [[ -f "$COMPOSE_ENV_FILE" ]]; then
    docker compose --env-file "$COMPOSE_ENV_FILE" -f "$COMPOSE_FILE" "$@"
  else
    docker compose -f "$COMPOSE_FILE" "$@"
  fi
}

echo "==> dump $PG_DB → $DUMP"
START="$(date +%s)"
compose exec -T postgres pg_dump -U "$PG_USER" "$PG_DB" | gzip > "$DUMP"
DUMP_SEC=$(( $(date +%s) - START ))
echo "    dump ok (${DUMP_SEC}s, $(wc -c < "$DUMP" | tr -d ' ') bytes)"

echo "==> recreate scratch DB $SCRATCH_DB"
compose exec -T postgres psql -U "$PG_USER" -d postgres -v ON_ERROR_STOP=1 <<SQL
SELECT pg_terminate_backend(pid) FROM pg_stat_activity
  WHERE datname = '$SCRATCH_DB' AND pid <> pg_backend_pid();
DROP DATABASE IF EXISTS $SCRATCH_DB;
CREATE DATABASE $SCRATCH_DB OWNER $PG_USER;
SQL

echo "==> restore into $SCRATCH_DB"
START="$(date +%s)"
gunzip -c "$DUMP" | compose exec -T postgres psql -U "$PG_USER" -d "$SCRATCH_DB" -v ON_ERROR_STOP=1 >/dev/null
RESTORE_SEC=$(( $(date +%s) - START ))
echo "    restore ok (${RESTORE_SEC}s)"

echo "==> smoke counts"
compose exec -T postgres psql -U "$PG_USER" -d "$SCRATCH_DB" -v ON_ERROR_STOP=1 <<'SQL'
SELECT 'tenants' AS rel, count(*)::text AS n FROM tenants
UNION ALL SELECT 'users', count(*)::text FROM users
UNION ALL SELECT 'tenant_memberships', count(*)::text FROM tenant_memberships;
SQL

echo "==> drop scratch DB"
compose exec -T postgres psql -U "$PG_USER" -d postgres -v ON_ERROR_STOP=1 \
  -c "DROP DATABASE IF EXISTS $SCRATCH_DB;"

echo
echo "RESTORE_DRILL_OK stamp=$STAMP dump=$DUMP dump_sec=$DUMP_SEC restore_sec=$RESTORE_SEC"
echo "Record these values in docs/deploy.md §9 / go-live-plan §7.1"
