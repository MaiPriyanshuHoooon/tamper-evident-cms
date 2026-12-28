#!/usr/bin/env bash
# Starts a throwaway PostgreSQL 16 for tests and prints its admin URL.
# Uses Docker when a Docker daemon answers; otherwise a local PostgreSQL install
# (initdb in a temporary folder, Unix socket only, no TCP port).
#   tools/test-db.sh start   -> prints the URL for CMS_TEST_DB_URL
#   tools/test-db.sh stop
#   tools/test-db.sh bin     -> the folder of pg_dump and psql of the same version
set -euo pipefail
cmd=${1:-start}
dir=${CMS_TEST_PG_DIR:-${XDG_RUNTIME_DIR:-/tmp}/cms-test-pg-$(id -u)}
port=54329
name=cms-test-pg

# limit: the Docker test database trusts every sign-in on 127.0.0.1:$port, so on
# a shared machine any local user can use it; run tests on a personal machine.
if docker info >/dev/null 2>&1; then
  case $cmd in
    start)
      if ! docker ps --format '{{.Names}}' | grep -qx "$name"; then
        docker run -d --rm --name "$name" -p 127.0.0.1:$port:5432 \
          -e POSTGRES_HOST_AUTH_METHOD=trust postgres:16 -c max_connections=300 >/dev/null
        for _ in $(seq 60); do docker exec "$name" pg_isready -q -U postgres && break; sleep 1; done
        docker exec "$name" pg_isready -q -U postgres
      fi
      echo "postgres://postgres@127.0.0.1:$port/postgres?sslmode=disable" ;;
    stop) if docker ps --format '{{.Names}}' | grep -qx "$name"; then docker rm -f "$name" >/dev/null; fi ;;
    bin) dirname "$(command -v pg_dump)" ;;
    *) echo "usage: $0 start|stop|bin" >&2; exit 2 ;;
  esac
  exit 0
fi

export LC_ALL=C # PostgreSQL on macOS does not start without a locale
bin=
for d in "${PG_BIN:-}" /usr/lib/postgresql/16/bin /opt/homebrew/opt/postgresql@16/bin /usr/local/opt/postgresql@16/bin \
  "$(dirname "$(command -v initdb || echo /none/initdb)")"; do
  case $("$d/postgres" --version 2>/dev/null || true) in *"(PostgreSQL) 16"*) bin=$d; break ;; esac
done
[ -n "$bin" ] || { echo "test-db: PostgreSQL 16 is not found: install it, or set PG_BIN to the folder that holds initdb" >&2; exit 1; }
# st U|a <path>: owner or octal mode; GNU stat (Linux) or BSD stat (macOS).
st() { if stat -c %U / >/dev/null 2>&1; then stat -c "%$1" "$2"; else stat -f "%$([ "$1" = U ] && echo Su || echo Lp)" "$2"; fi; }
as_pg() { if [ "$(id -u)" = 0 ]; then runuser -u postgres -- "$@"; else "$@"; fi; }

case $cmd in
  start)
    # The test cluster trusts every local sign-in, so its folder must be private:
    # refuse a link or a folder someone else made (it could hold their settings).
    owner=$([ "$(id -u)" = 0 ] && echo postgres || id -un)
    if [ ! -e "$dir" ]; then
      mkdir -m 700 "$dir"
      [ "$(id -u)" = 0 ] && chown postgres "$dir"
    fi
    if [ -L "$dir" ] || [ ! -d "$dir" ] || [ "$(st U "$dir")" != "$owner" ] || [ "$(st a "$dir")" != 700 ]; then
      echo "test-db: $dir must be a folder of $owner with mode 700, not a link" >&2; exit 1
    fi
    if [ ! -f "$dir/data/PG_VERSION" ]; then
      as_pg "$bin/initdb" -D "$dir/data" -U postgres --auth=trust -E UTF8 --locale=C >/dev/null
    fi
    if ! as_pg "$bin/pg_ctl" -D "$dir/data" status >/dev/null 2>&1; then
      as_pg "$bin/pg_ctl" -D "$dir/data" -l "$dir/log" -w \
        -o "-c listen_addresses='' -c unix_socket_directories=$dir -c unix_socket_permissions=0700 -p $port -c fsync=off -c max_connections=300" start >/dev/null
    fi
    echo "postgres://postgres@/postgres?host=$dir&port=$port&sslmode=disable" ;;
  stop) if as_pg "$bin/pg_ctl" -D "$dir/data" status >/dev/null 2>&1; then as_pg "$bin/pg_ctl" -D "$dir/data" -m fast stop >/dev/null; fi ;;
  bin) echo "$bin" ;;
  *) echo "usage: $0 start|stop|bin" >&2; exit 2 ;;
esac
