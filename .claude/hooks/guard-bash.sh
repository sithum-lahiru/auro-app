#!/usr/bin/env bash
# Blocks shell commands that must never run from an agent. Permission rules match
# text and miss variants like `git -C . push --force`, so this checks each segment.
set -u

command -v jq >/dev/null || {
  echo "Blocked: jq is required by the repo's Claude hooks. Run 'mise install'." >&2
  exit 2
}

block() {
  echo "Blocked: $1" >&2
  exit 2
}

prefix='^[[:space:]]*([A-Za-z_][A-Za-z0-9_]*=[^[:space:]]*[[:space:]]+)*(command[[:space:]]+)?'

segments=$(jq -r '.tool_input.command // empty' |
  awk '{ gsub(/&&|\|\||;|\|/, "\n"); print }')

while IFS= read -r segment; do
  if printf '%s\n' "$segment" | grep -Eq "${prefix}gh[[:space:]]+(.*[[:space:]])?pr[[:space:]]+merge([[:space:]]|$)"; then
    block "agents never merge. A person merges on GitHub (ADR-001)."
  fi
  if printf '%s\n' "$segment" | grep -Eq "${prefix}gh[[:space:]]+api[[:space:]].*(pulls/[^[:space:]]+/merge|mergePullRequest)"; then
    block "agents never merge, including through the API (ADR-001)."
  fi
  if printf '%s\n' "$segment" | grep -Eq "${prefix}git[[:space:]]+(.*[[:space:]])?(push|commit)[[:space:]](.*[[:space:]])?--no-verify"; then
    block "don't skip the git hooks. Fix what they report."
  fi
  if printf '%s\n' "$segment" | grep -Eq "${prefix}git[[:space:]]+(.*[[:space:]])?push([[:space:]]|$)"; then
    if printf '%s\n' "$segment" | grep -Eq '[[:space:]](-f|--force|--force-with-lease|--force-if-includes|--mirror)([[:space:]=]|$)|[[:space:]]\+[^[:space:]]'; then
      block "no force pushes. Use 'gh stack' to rebase a stack, or ask a person."
    fi
    if printf '%s\n' "$segment" | grep -Eq '[[:space:]:](develop|refs/heads/develop)([[:space:]]|$)'; then
      block "develop only changes through PRs (ADR-003)."
    fi
  fi
done <<<"$segments"

exit 0
