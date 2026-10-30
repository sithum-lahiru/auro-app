#!/usr/bin/env bash
# Keeps the Plane MCP server read-only. Ticket changes stay with people.
# Plane has one tool per entity, and tool_input.action says what it does.
set -u

command -v jq >/dev/null || {
  echo "Blocked: jq is required by the repo's Claude hooks. Run 'mise install'." >&2
  exit 2
}

input=$(cat)
tool=$(printf '%s' "$input" | jq -r '.tool_name // empty')
action=$(printf '%s' "$input" | jq -r '.tool_input.action // empty')

[ "$tool" = "mcp__plane__get_pql_reference" ] && exit 0

case "$action" in
  list | list_* | retrieve | retrieve_* | get | get_* | search | search_*) exit 0 ;;
esac

echo "Blocked: the Plane connection is read-only (${tool#mcp__plane__} ${action:-no action}). Update the ticket yourself." >&2
exit 2
