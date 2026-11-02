#!/usr/bin/env bash
# Checks that planned work has a plan (ADR-007, ADR-008). A sub PR needs the
# proposal on its base branch, a final PR needs a change with a tier, active or
# archived, and a plan PR needs an active change that validates. Run it from the
# repo root, on a checkout that has fetched the base branch.
# Usage: scripts/ci/check-has-plan.sh <kind> <base> <head>
set -euo pipefail

usage='usage: scripts/ci/check-has-plan.sh <kind> <base> <head>'
kind="${1:?$usage}"
base="${2:?$usage}"
head="${3:?$usage}"
here=$(dirname "$0")

case "$kind" in
  sub)
    ticket=$(printf '%s' "$head" | grep -Eo '^AURO-[0-9]+' | tr '[:upper:]' '[:lower:]' || true)
    # Read the list first: grep -q closes the pipe early, which pipefail would
    # report as a failure of git.
    files=$(git ls-tree -r --name-only "origin/$base" -- openspec/changes/)
    if ! grep -Eq "^openspec/changes/$ticket-[^/]+/proposal\.md$" <<<"$files"; then
      echo "No plan for $head: $base has no openspec/changes/${ticket:-<ticket>}-*/proposal.md. Merge the plan PR first (ADR-007)." >&2
      exit 1
    fi
    ;;
  final)
    dir=$("$here/change-for-branch.sh" "$head")
    if [ -z "$dir" ]; then
      echo "No change folder for $head, active or archived." >&2
      exit 1
    fi
    "$here/plan-tier.sh" "$dir" >/dev/null
    ;;
  plan)
    dir=$("$here/change-for-branch.sh" "$head")
    case "$dir" in
      "" | openspec/changes/archive/*)
        echo "No active change folder for $head." >&2
        exit 1
        ;;
    esac
    "$here/plan-tier.sh" "$dir" >/dev/null
    openspec validate "$(basename "$dir")"
    ;;
  *)
    echo "$usage. The kind is sub, final or plan." >&2
    exit 1
    ;;
esac
echo "$head has a plan."
