#!/bin/sh
set -eu

password=$(openssl rand -hex 16)
cid=$(docker run --rm -d -e POSTGRES_PASSWORD="$password" \
    -p 127.0.0.1::5432 postgres:16)
trap 'docker stop -t 2 "$cid" >/dev/null' EXIT
trap 'exit 1' INT TERM
port=$(docker port "$cid" 5432/tcp | cut -d: -f2)
