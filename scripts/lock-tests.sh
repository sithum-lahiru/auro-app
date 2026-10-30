#!/usr/bin/env bash
# Records the hashes of a change's acceptance tests in tests.lock (ADR-008).
# Usage: scripts/lock-tests.sh <change-name>
set -euo pipefail

change="${1:?usage: scripts/lock-tests.sh <change-name>}"
dir="tests/acceptance/$change"
lock="openspec/changes/$change/tests.lock"

[ -d "$dir" ] || {
  echo "No tests found in $dir." >&2
  exit 1
}

if command -v sha256sum >/dev/null; then
  hash=(sha256sum)
else
  hash=(shasum -a 256)
fi

find "$dir" -type f | LC_ALL=C sort | while IFS= read -r file; do "${hash[@]}" "$file"; done >"$lock"
echo "Locked $(wc -l <"$lock" | tr -d ' ') files in $lock."
