#!/usr/bin/env bash
# Runs the registry on this machine with the values in .env (AURO-71), so the
# console signs in against the local Keycloak. Needs the local stack up (make up)
# and the database built (make db-reset), which makes the registry's login.
# Usage: scripts/run-registry.sh
set -euo pipefail

cd "$(git rev-parse --show-toplevel)"
if [ ! -f .env ]; then
  echo "No .env at the repo root. Copy deploy/.env.example to .env and set the values." >&2
  exit 1
fi

# .env read the way Compose reads it, as scripts/db-reset.sh does, so it is never
# run as shell code. Only the names the registry and config/identity/issuers.yaml
# read are passed on; add a name here when the issuer file gains one. A missing
# value is left to the registry, which names it and stops.
environment=$(docker compose --env-file .env -f deploy/compose/compose.yaml config --environment)
value() { printf '%s\n' "$environment" | sed -n "s/^$1=//p" | tail -n 1; }
for name in AURO_PUBLIC_URL AURO_ISSUERS_FILE DATABASE_URL KEYCLOAK_PUBLIC_URL KEYCLOAK_AURO_CLIENT_SECRET AURO_EVIDENCE_DIR; do
  export "$name=$(value "$name")"
done

exec go run ./cmd/registry
