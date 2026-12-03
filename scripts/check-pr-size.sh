#!/usr/bin/env bash
# Checks a change against the 600-line cap in ADR-007.
# Generated files and lockfiles don't count. Final PRs into develop skip this check.
# Usage: scripts/check-pr-size.sh <base> [cap]
set -euo pipefail

base="${1:?usage: scripts/check-pr-size.sh <base> [cap]}"
cap="${2:-600}"

changed=$(git diff --numstat "$(git merge-base "$base" HEAD)" HEAD -- . \
  ':(exclude)yarn.lock' ':(exclude)**/yarn.lock' \
  ':(exclude)uv.lock' ':(exclude)**/uv.lock' \
  ':(exclude)go.sum' \
  ':(exclude)api/openapi/**' ':(exclude)api/jsonschema/*.json' \
  ':(exclude)console/src/shared/api/**' \
  ':(exclude)**/generated/**' ':(exclude)internal/*/internal/queries/**' |
  awk '$1 != "-" { total += $1 + $2 } END { print total + 0 }')

if [ "$changed" -gt "$cap" ]; then
  echo "This PR changes $changed lines, over the cap of $cap. Split it into stacked sub PRs (ADR-007)." >&2
  exit 1
fi
echo "PR size is fine: $changed changed lines, cap $cap."
