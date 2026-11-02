#!/usr/bin/env bash
# Prints a change's tier from line 1 of its proposal.md (ADR-007).
# Usage: scripts/ci/plan-tier.sh <change-dir>
set -euo pipefail

dir="${1:?usage: scripts/ci/plan-tier.sh <change-dir>}"
line=$(head -n 1 "$dir/proposal.md" 2>/dev/null || true)

case "$line" in
  "Tier: T1") echo T1 ;;
  "Tier: T2") echo T2 ;;
  *)
    echo "Line 1 of $dir/proposal.md must be exactly 'Tier: T1' or 'Tier: T2'." >&2
    exit 1
    ;;
esac
