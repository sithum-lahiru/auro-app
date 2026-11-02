#!/usr/bin/env bash
# Checks a PR title against ADR-003. CI and the self-review skill both run this.
# Usage: scripts/check-pr-title.sh "<title>" [head_ref]
set -euo pipefail

title="${1:?usage: scripts/check-pr-title.sh \"<title>\" [head_ref]}"
head="${2:-}"
pattern='^(feat|fix|docs|test|refactor|chore|ci)\(AURO-[0-9]+\)!?: [^[:space:]].*$'

# Bot titles carry no Plane ticket. These are the heads check-branch.sh exempts.
case "$head" in
  dependabot/* | */github-actions/*) exit 0 ;;
esac

if [[ "$title" =~ $pattern ]]; then
  exit 0
fi

cat >&2 <<MSG
PR title '$title' doesn't follow the convention.

  <type>(<ticket>): <summary>

  The type is feat, fix, docs, test, refactor, chore or ci, and the ticket is the
  Plane ID. The squash merge makes this title the commit message.

  feat(AURO-42): add approvals inbox
MSG
exit 1
