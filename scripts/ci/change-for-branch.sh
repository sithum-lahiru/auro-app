#!/usr/bin/env bash
# Prints the change folder for a branch's ticket, active or archived, or nothing.
# The glob is the one in .claude/skills/review-pr/scripts/agent-input.sh, so the
# review skill and CI agree on which change a branch belongs to.
# Usage: scripts/ci/change-for-branch.sh <branch>
set -euo pipefail

branch="${1:?usage: scripts/ci/change-for-branch.sh <branch>}"

ticket=$(printf '%s' "$branch" | grep -Eo '^AURO-[0-9]+' | tr '[:upper:]' '[:lower:]' || true)
[ -n "$ticket" ] || exit 0

shopt -s nullglob
dirs=(openspec/changes/"$ticket"-* openspec/changes/archive/*-"$ticket"-*)
[ "${#dirs[@]}" -gt 0 ] || exit 0
printf '%s\n' "${dirs[0]}"
