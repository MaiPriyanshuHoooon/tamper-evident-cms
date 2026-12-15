#!/usr/bin/env bash
# Starts a throwaway PostgreSQL 16 for tests and prints its admin URL.
# Uses Docker when a Docker daemon answers; otherwise a local PostgreSQL install
# (initdb in a temporary folder, Unix socket only, no TCP port).
#   tools/test-db.sh start   -> prints the URL for CMS_TEST_DB_URL
#   tools/test-db.sh stop
set -euo pipefail
cmd=${1:-start}
dir=${CMS_TEST_PG_DIR:-/tmp/cms-test-pg}
port=54329
name=cms-test-pg

if docker info >/dev/null 2>&1; then
  case $cmd in
    start)
      if ! docker ps --format '{{.Names}}' | grep -qx "$name"; then
        docker run -d --rm --name "$name" -p 127.0.0.1:$port:5432 \
          -e POSTGRES_HOST_AUTH_METHOD=trust postgres:16 >/dev/null
        for _ in $(seq 60); do docker exec "$name" pg_isready -q -U postgres && break; sleep 1; done
        docker exec "$name" pg_isready -q -U postgres
      fi
      echo "postgres://postgres@127.0.0.1:$port/postgres?sslmode=disable" ;;
    stop) if docker ps --format '{{.Names}}' | grep -qx "$name"; then docker rm -f "$name" >/dev/null; fi ;;
    *) echo "usage: $0 start|stop" >&2; exit 2 ;;
  esac
  exit 0
fi

bin=${PG_BIN:-$(ls -d /usr/lib/postgresql/16/bin 2>/dev/null || dirname "$(command -v initdb)")}
as_pg() { if [ "$(id -u)" = 0 ]; then runuser -u postgres -- "$@"; else "$@"; fi; }

case $cmd in
  start)
    if [ ! -f "$dir/data/PG_VERSION" ]; then
      mkdir -p "$dir"
      [ "$(id -u)" = 0 ] && chown postgres "$dir"
      as_pg "$bin/initdb" -D "$dir/data" -U postgres --auth=trust -E UTF8 --locale=C >/dev/null
    fi
    if ! as_pg "$bin/pg_ctl" -D "$dir/data" status >/dev/null 2>&1; then
      as_pg "$bin/pg_ctl" -D "$dir/data" -l "$dir/log" -w \
        -o "-c listen_addresses='' -c unix_socket_directories=$dir -p $port -c fsync=off" start >/dev/null
    fi
    echo "postgres://postgres@/postgres?host=$dir&port=$port&sslmode=disable" ;;
  stop) if as_pg "$bin/pg_ctl" -D "$dir/data" status >/dev/null 2>&1; then as_pg "$bin/pg_ctl" -D "$dir/data" -m fast stop >/dev/null; fi ;;
  *) echo "usage: $0 start|stop" >&2; exit 2 ;;
esac
