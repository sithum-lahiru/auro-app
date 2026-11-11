#!/usr/bin/env bash
# Checks locked tests against their recorded hashes (ADR-008). The lock lives in
# the change folder, active or archived, because a final PR has already archived
# its change. tests.lock has one "<sha256>  <path>" line per file, in shasum format,
# and must list every file git tracks in tests/acceptance/<change>/.
# Usage: scripts/check-locked-tests.sh <change-name>
set -euo pipefail

change="${1:?usage: scripts/check-locked-tests.sh <change-name>}"

shopt -s nullglob
dir=""
for candidate in openspec/changes/"$change" openspec/changes/archive/*-"$change"; do
  if [ -d "$candidate" ]; then
    dir=$candidate
    break
  fi
done
if [ -z "$dir" ]; then
  echo "No change folder for $change, active or archived." >&2
  exit 1
fi
lock="$dir/tests.lock"

if [ ! -f "$lock" ]; then
  tier=$("$(dirname "$0")/ci/plan-tier.sh" "$dir")
  if [ "$tier" = T2 ]; then
    echo "T2 change without locked tests: $dir has no tests.lock. Run /tests-from-plan (ADR-008)." >&2
    exit 1
  fi
  echo "No tests.lock for $change, so there are no locked tests to check."
  exit 0
fi

if command -v sha256sum >/dev/null; then
  verify=(sha256sum --check --quiet)
else
  verify=(shasum -a 256 --check --quiet)
fi

status=0
if ! "${verify[@]}" "$lock"; then
  echo "A locked test changed. Locked tests are never edited: log a deviation and amend the plan (ADR-008)." >&2
  status=1
fi

# A tracked file the lock doesn't list runs with the locked ones, so it could turn
# a failing suite green. Git lists only what a commit holds, so an untracked
# __pycache__/ is fine, and a file deleted with a plain rm counts until it's staged.
tracked=$(git -c core.quotePath=false ls-files -- "tests/acceptance/$change/")
unlisted=$(printf '%s\n' "$tracked" | grep -vxF -f <(sed 's/^[^ ]* [ *]//' "$lock") | grep -v '^$' || true)
if [ -n "$unlisted" ]; then
  echo "tests/acceptance/$change/ holds files that $lock doesn't list:" >&2
  sed 's/^/  /' <<<"$unlisted" >&2
  echo "Remove each one, or lock it through a plan amendment and /tests-from-plan (ADR-008)." >&2
  status=1
fi

if [ "$status" -ne 0 ]; then
  exit 1
fi
echo "Locked tests are unchanged."
