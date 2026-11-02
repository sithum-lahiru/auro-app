#!/usr/bin/env bash
# Formats a file after an edit. It never blocks: CI is what enforces formatting.
set -u

command -v jq >/dev/null || exit 0

path=$(jq -r '.tool_input.file_path // empty')
[ -f "$path" ] || exit 0

case "$path" in
  *.go)
    command -v gofmt >/dev/null && gofmt -w "$path"
    ;;
  *.py)
    # The uv workspace root is python/pyproject.toml, not the repo root.
    command -v uv >/dev/null && uv run --quiet --project python ruff format --quiet "$path"
    ;;
  */console/*.ts | */console/*.tsx | */console/*.css)
    command -v yarn >/dev/null && yarn biome format --write "$path" >/dev/null 2>&1
    ;;
esac

exit 0
