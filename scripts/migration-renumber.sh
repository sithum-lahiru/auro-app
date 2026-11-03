#!/usr/bin/env bash
# Renames this branch's migrations to the current time, keeping their order, so
# they sort after everything on the base branch (ADR-004). This is safe because a
# feature branch never deploys to a shared database. A migration is this branch's
# when the base doesn't have it, committed or not.
# Usage: scripts/migration-renumber.sh [base_ref]. Defaults to origin/develop.
set -euo pipefail

base="${1:-origin/develop}"
dir=internal/db/migrations
export LC_ALL=C

cd "$(git rev-parse --show-toplevel)"
on_base=$(git ls-tree --name-only "$base" -- "$dir/" | grep '\.sql$' || true)

# Goose's timestamp to the minute, and the seconds number this branch's files.
minute=$(date -u +%Y%m%d%H%M)
n=0
for file in "$dir"/*.sql; do
  [ -e "$file" ] || continue
  if printf '%s\n' "$on_base" | grep -qxF -- "$file"; then
    continue
  fi
  if [ "$n" -ge 60 ]; then
    echo "More than 60 migrations on one branch. Split the branch." >&2
    exit 1
  fi
  name=$(basename "$file")
  new="$dir/$(printf '%s%02d' "$minute" "$n")_${name#*_}"
  n=$((n + 1))
  [ "$new" != "$file" ] || continue
  if git ls-files --error-unmatch -- "$file" >/dev/null 2>&1; then
    git mv -- "$file" "$new"
  else
    mv -- "$file" "$new"
  fi
  echo "$file -> $new"
done

if [ "$n" -eq 0 ]; then
  echo "No migrations on this branch that $base doesn't have."
fi
