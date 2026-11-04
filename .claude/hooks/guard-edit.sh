#!/usr/bin/env bash
# Blocks edits to files that agents and developers must not change by hand.
set -u

command -v jq >/dev/null || {
  echo "Blocked: jq is required by the repo's Claude hooks. Run 'mise install'." >&2
  exit 2
}

path=$(jq -r '.tool_input.file_path // .tool_input.notebook_path // empty')

case "$path" in
  # The tests-from-plan skill writes locked tests in its own temporary worktree.
  */.claude/worktrees/tests-*/tests/acceptance/*)
    exit 0
    ;;
  */docs/pack/*)
    echo "Blocked: docs/pack is the received pack, and it's never edited. Record changes in an ADR." >&2
    exit 2
    ;;
  */tests/acceptance/* | */openspec/changes/*/tests.lock | */openspec/changes/archive/*/tests.lock)
    echo "Blocked: locked tests are never edited. If one can't pass, log a deviation and amend the plan (ADR-008)." >&2
    exit 2
    ;;
  */api/openapi/* | */api/jsonschema/* | */console/src/shared/api/* | */generated/* | */internal/queries/*)
    echo "Blocked: this file is generated. Change the source, then run 'make generate'." >&2
    exit 2
    ;;
esac

exit 0
