#!/bin/sh
set -eu
: "${DATABASE_URL:?Set DATABASE_URL}"
GOOSE_DRIVER=postgres GOOSE_DBSTRING="$DATABASE_URL" /app/goose -dir /app/migrations up
exec /app/ledger
