#!/bin/sh
set -eu
cd "$(dirname "$0")"

password=$(openssl rand -hex 16)
cid=$(docker run --rm -d -e POSTGRES_PASSWORD="$password" \
    -p 127.0.0.1::5432 postgres:16)
trap 'docker stop -t 2 "$cid" >/dev/null' EXIT
trap 'exit 1' INT TERM
port=$(docker port "$cid" 5432/tcp | cut -d: -f2)
attempt=0
until docker exec "$cid" pg_isready -q -h 127.0.0.1 -U postgres; do
    attempt=$((attempt+1))
    if [ "$attempt" -ge 40 ]; then
        echo "PostgreSQL 启动超时" >&2
        exit 1
    fi
    sleep 0.5
done
export OUTBOX_TEST_DSN="postgres://postgres:$password@127.0.0.1:$port/postgres?sslmode=disable"
go test -v -count=1 -timeout=20s -run '^TestCreateOrder$' .
