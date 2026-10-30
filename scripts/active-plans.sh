#!/usr/bin/env bash
# Lists plans in flight. They live on feature branches, not on develop.
# Prints "<branch> <change-path>" for each. Plan branches appear too, until they merge.
set -euo pipefail

git fetch --quiet origin

on_develop=$(git ls-tree -d --name-only origin/develop openspec/changes/ 2>/dev/null || true)

git for-each-ref --format='%(refname:short)' refs/remotes/origin/ |
  grep '^origin/AURO-' |
  while IFS= read -r ref; do
    git ls-tree -d --name-only "$ref" openspec/changes/ 2>/dev/null |
      grep -v '/archive$' |
      while IFS= read -r change; do
        grep -qxF "$change" <<<"$on_develop" || echo "${ref#origin/} $change"
      done || true
  done || true
