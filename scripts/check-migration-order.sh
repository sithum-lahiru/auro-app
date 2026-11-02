#!/usr/bin/env bash
# Checks that every migration this branch adds sorts after the newest one on the
# base branch, so migrations apply in the order they merge. Passes while the base
# has no migrations.
# Usage: scripts/check-migration-order.sh <base_ref>
set -euo pipefail

base="${1:?usage: scripts/check-migration-order.sh <base_ref>}"
dir=internal/db/migrations
export LC_ALL=C

newest=$(git ls-tree --name-only "$base" -- "$dir/" | grep '\.sql$' | sort | tail -n 1 || true)
if [ -z "$newest" ]; then
  echo "No migrations on $base, so there is nothing to sort after."
  exit 0
fi

status=0
while IFS= read -r file; do
  [ -n "$file" ] || continue
  if [[ "$(basename "$file")" < "$(basename "$newest")" ]]; then
    echo "$file sorts before $newest, the newest migration on $base. Give it a later timestamp." >&2
    status=1
  fi
done < <(git diff --name-only --diff-filter=A "$(git merge-base "$base" HEAD)" HEAD -- "$dir/" | grep '\.sql$' || true)

[ "$status" -eq 0 ] && echo "Migrations sort after $newest."
exit "$status"
