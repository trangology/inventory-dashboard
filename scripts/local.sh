#!/usr/bin/env bash
# Run with Homebrew PostgreSQL and Go. Keep data private to this project.
set -eu
cd "$(dirname "$0")/.."
command -v go >/dev/null || export PATH="$HOME/sdk/go1.27.5/bin:$PATH"
data="$PWD/.local-db"
if [ ! -f "$data/PG_VERSION" ]; then
  initdb -D "$data" -U inventory --auth-local=trust --auth-host=reject >/dev/null
fi
socket=$(mktemp -d /tmp/inventory.XXXXXXXX)
trap 'rmdir "$socket"' EXIT
pg_ctl -D "$data" -l "$data/server.log" -o "-k $socket -h ''" start
trap 'pg_ctl -D "$data" -m fast stop; rmdir "$socket"' EXIT
url="postgres://inventory@/postgres?host=$socket&sslmode=disable"
if [ "${1:-}" = test ]; then
  if ! psql "$url" -Atc "SELECT 1 FROM pg_database WHERE datname='inventory_test'" | grep -q 1; then
    psql "$url" -c 'CREATE DATABASE inventory_test'
  fi
  TEST_DATABASE_URL="postgres://inventory@/inventory_test?host=$socket&sslmode=disable" make test-local
else
  DATABASE_URL="$url" SEED_DEMO_DATA=true HTTP_ADDR=127.0.0.1:8080 go run ./cmd/server
fi
