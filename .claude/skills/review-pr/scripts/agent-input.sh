#!/usr/bin/env bash
# Gathers a final PR's plan and diff for the fidelity and adversarial agents.
# Run it from the review checkout. It prints the change name, or nothing for T0 work.
# Usage: agent-input.sh <merge-base> <branch> <out-dir>
set -euo pipefail

base="${1:?usage: agent-input.sh <merge-base> <branch> <out-dir>}"
branch="${2:?usage: agent-input.sh <merge-base> <branch> <out-dir>}"
out="${3:?usage: agent-input.sh <merge-base> <branch> <out-dir>}"
mkdir -p "$out"

git diff "$base" HEAD -- . \
  ':(exclude)yarn.lock' ':(exclude)**/yarn.lock' \
  ':(exclude)uv.lock' ':(exclude)**/uv.lock' \
  ':(exclude)go.sum' \
  ':(exclude)api/openapi/**' ':(exclude)api/jsonschema/**' \
  ':(exclude)console/src/shared/api/**' \
  ':(exclude)**/generated/**' \
  ':(exclude)openspec/**' \
  ':(exclude)tests/acceptance/**' >"$out/diff.patch"

ticket=$(printf '%s' "$branch" | grep -Eo '^AURO-[0-9]+' | tr '[:upper:]' '[:lower:]' || true)
[ -n "$ticket" ] || exit 0

shopt -s nullglob
dirs=(openspec/changes/"$ticket"-* openspec/changes/archive/*-"$ticket"-*)
[ "${#dirs[@]}" -gt 0 ] || exit 0
dir="${dirs[0]}"

: >"$out/plan.md"
while IFS= read -r file; do
  printf '\n\n## File: %s\n\n' "${file#"$dir"/}" >>"$out/plan.md"
  cat "$file" >>"$out/plan.md"
done < <(find "$dir" -type f -name '*.md' | sort)

basename "$dir"
