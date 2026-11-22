#!/bin/sh
# Usage (inside container):
#   docker compose --profile tools run --rm backup              -> create backup
#   docker compose --profile tools run --rm backup restore FILE -> restore backup
set -eu
HOST=postgres; DB=infra3d; U=infra3d
mkdir -p /backups
if [ "${1:-}" = "restore" ]; then
  F="/backups/${2:?backup file name required}"
  [ -f "$F" ] || { echo "not found: $F"; exit 1; }
  echo "Restoring $F ..."
  psql -h $HOST -U $U -d $DB -v ON_ERROR_STOP=1 -c "SELECT timescaledb_pre_restore();"
  pg_restore -h $HOST -U $U -d $DB --clean --if-exists --no-owner -Fc "$F" || true
  psql -h $HOST -U $U -d $DB -v ON_ERROR_STOP=1 -c "SELECT timescaledb_post_restore();"
  echo "Restore done."
else
  F="/backups/infra3d-$(date +%Y%m%d-%H%M%S).dump"
  pg_dump -h $HOST -U $U -d $DB -Fc -f "$F"
  echo "Backup written: $F ($(du -h "$F" | cut -f1))"
  ls -1t /backups/infra3d-*.dump 2>/dev/null | tail -n +15 | xargs -r rm -f   # keep 14
fi
