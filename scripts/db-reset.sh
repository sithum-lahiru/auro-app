#!/usr/bin/env bash
# Rebuilds the local database (AURO-67): recreate it, run the bootstrap, create the
# two service logins, migrate, then load the Northwind seed. Laptop databases are
# disposable (ADR-004). Needs the local stack up (make up) and .env at the repo
# root.
# Usage: scripts/db-reset.sh
set -euo pipefail

cd "$(git rev-parse --show-toplevel)"
if [ ! -f .env ]; then
  echo "No .env at the repo root. Copy deploy/.env.example to .env and set the values." >&2
  exit 1
fi
compose=(docker compose --env-file .env -f deploy/compose/compose.yaml)

# .env read the way Compose reads it, so it has one format. Sourcing it would run
# it as shell code. The values stay in variables and are never printed.
environment=$("${compose[@]}" config --environment)
value() { printf '%s\n' "$environment" | sed -n "s/^$1=//p" | tail -n 1; }
for name in AURO_MIGRATE_DATABASE_URL AURO_REGISTRY_LOGIN_PASSWORD AURO_AUTHORIZER_LOGIN_PASSWORD; do
  export "$name=$(value "$name")"
  [ -n "${!name}" ] || { echo "$name is not set. Copy it from deploy/.env.example to .env" >&2; exit 1; }
done
# The demo tenant's values for the seed (AURO-76) are optional. Unset, each is
# empty, and the seed adds no Microsoft identity or label mapping.
for name in AURO_SEED_MICROSOFT_TENANT AURO_SEED_MICROSOFT_LABELS AURO_SEED_MICROSOFT_PEOPLE; do
  export "$name=$(value "$name")"
done
db=$(value POSTGRES_DB)
db=${db:-auro}
user=$(value POSTGRES_USER)
user=${user:-postgres}

# psql runs inside the Compose Postgres, so a laptop needs no client of its own.
# The passwords go in by name, which keeps their values off the command line.
psql() {
  "${compose[@]}" exec -T \
    -e AURO_REGISTRY_LOGIN_PASSWORD -e AURO_AUTHORIZER_LOGIN_PASSWORD \
    -e AURO_SEED_MICROSOFT_TENANT -e AURO_SEED_MICROSOFT_LABELS -e AURO_SEED_MICROSOFT_PEOPLE \
    postgres psql --quiet -v ON_ERROR_STOP=1 -U "$user" "$@"
}

echo "==> recreate the $db database"
psql -d postgres -v db="$db" <<'SQL'
DROP DATABASE IF EXISTS :"db" WITH (FORCE);
CREATE DATABASE :"db";
SQL

echo "==> bootstrap"
psql -d "$db" <internal/db/bootstrap.sql

# Login users belong to the environment, never to a migration. Roles outlive the
# database, so the logins are made again with the passwords .env holds now.
echo "==> logins"
psql -d "$db" <<'SQL'
\getenv registry_password AURO_REGISTRY_LOGIN_PASSWORD
\getenv authorizer_password AURO_AUTHORIZER_LOGIN_PASSWORD
SET client_min_messages = warning;
DROP ROLE IF EXISTS auro_registry_login, auro_authorizer_login;
CREATE ROLE auro_registry_login LOGIN PASSWORD :'registry_password' IN ROLE auro_registry;
CREATE ROLE auro_authorizer_login LOGIN PASSWORD :'authorizer_password' IN ROLE auro_authorizer;
SQL

echo "==> migrate"
go run ./cmd/registry -migrate

# The tenant values reach the seed by name, through \getenv and :'name', so none
# is on a command line or printed. A drop and recreate loses any ALTER DATABASE
# SET, so they're session SETs here.
echo "==> seed"
{
  cat <<'SQL'
\getenv seed_tenant AURO_SEED_MICROSOFT_TENANT
\getenv seed_labels AURO_SEED_MICROSOFT_LABELS
\getenv seed_people AURO_SEED_MICROSOFT_PEOPLE
SET auro.seed_microsoft_tenant = :'seed_tenant';
SET auro.seed_microsoft_labels = :'seed_labels';
SET auro.seed_microsoft_people = :'seed_people';
SET ROLE auro_migrate;
SQL
  cat demo/northwind/seed.sql
} | psql -d "$db" --single-transaction

echo "The $db database is ready."
