#!/usr/bin/env bash
# Runs every generator and fails if any generated file changed as a result:
# a hand edit, or a source change that was never regenerated. Generated files
# are never edited by hand (CLAUDE.md): change the source, run `make generate`
# and commit what it writes.
set -euo pipefail

paths=(
  api/openapi
  api/jsonschema
  internal/api/generated
  internal/generated
  console/src/shared/api
  console/src/generated
  python/models/src/auro_models/generated
)

# Each area's sqlc output is found afresh, so a new area's is checked too.
snapshot() {
  { find "${paths[@]}" -type f 2>/dev/null; find internal -path '*/internal/queries/*' -type f; } |
    sort | while IFS= read -r file; do
    printf '%s  %s\n' "$(git hash-object "$file")" "$file"
  done
}

before=$(snapshot)
make generate
after=$(snapshot)

changed=$(diff <(echo "$before") <(echo "$after") | awk '/^[<>]/ { print $3 }' | sort -u || true)
if [ -n "$changed" ]; then
  echo "Generated files differ from the generators' output. Change the source, then run: make generate" >&2
  echo "$changed" >&2
  exit 1
fi
echo "Generated paths are clean."
