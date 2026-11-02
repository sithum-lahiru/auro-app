#!/usr/bin/env bash
# Prints a pull request's kind, which decides its gates (ADR-008):
# plan, sub, final or t0. Run it from the repo root.
# Usage: scripts/ci/pr-kind.sh <base_ref> <head_ref>
set -euo pipefail

base="${1:?usage: scripts/ci/pr-kind.sh <base_ref> <head_ref>}"
head="${2:?usage: scripts/ci/pr-kind.sh <base_ref> <head_ref>}"

if [ "$base" != develop ]; then
  case "$head" in
    *-Plan) echo plan ;;
    *) echo sub ;;
  esac
elif [ -n "$("$(dirname "$0")/change-for-branch.sh" "$head")" ]; then
  echo final
else
  echo t0
fi
