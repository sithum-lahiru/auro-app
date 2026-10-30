#!/usr/bin/env bash
# Checks a branch name against ADR-003. CI, git hooks and skills all run this.
# Usage: scripts/check-branch.sh [branch]. Defaults to the current branch.
set -euo pipefail

branch="${1:-$(git rev-parse --abbrev-ref HEAD)}"
pattern='^AURO-[0-9]+/[a-z][a-z0-9]*/[A-Z][A-Za-z0-9]*(-[A-Z0-9][A-Za-z0-9]*)*$'

case "$branch" in
  develop | release-[0-9]* | hotfix-[0-9]* | dependabot/* | */github-actions/*) exit 0 ;;
esac

if [[ "$branch" =~ $pattern ]]; then
  exit 0
fi

cat >&2 <<MSG
Branch name '$branch' doesn't follow the convention.

  <ticket>/<dev>/<Description>

  The ticket is the Plane ID, the developer is a lower-case first name, and each
  word in the description starts with a capital, with hyphens only between segments.

  AURO-42/kishon/Approvals
  AURO-42/kishon/Approvals-API
MSG
exit 1
