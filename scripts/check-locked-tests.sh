#!/usr/bin/env bash
# Checks locked tests against their recorded hashes (ADR-008).
# tests.lock has one "<sha256>  <path>" line per file, in shasum format.
# Usage: scripts/check-locked-tests.sh <change-name>
set -euo pipefail

change="${1:?usage: scripts/check-locked-tests.sh <change-name>}"
lock="openspec/changes/$change/tests.lock"

if [ ! -f "$lock" ]; then
  echo "No tests.lock for $change, so there are no locked tests to check."
  exit 0
fi

if command -v sha256sum >/dev/null; then
  verify=(sha256sum --check --quiet)
else
  verify=(shasum -a 256 --check --quiet)
fi

if ! "${verify[@]}" "$lock"; then
  echo "A locked test changed. Locked tests are never edited: log a deviation and amend the plan (ADR-008)." >&2
  exit 1
fi
echo "Locked tests are unchanged."
