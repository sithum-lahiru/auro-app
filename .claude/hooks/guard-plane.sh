#!/usr/bin/env bash
# Lets agents keep Auro's tickets current in Plane, and nothing more (ADR-034).
# They may read anything. In the Auro project they may create a work item, move
# one to a known state, add an assignee or a label, and add an internal comment,
# a link or a relation. Each write may carry only the fields listed for it, so
# a field this hook doesn't know is blocked until someone adds it here.
# .claude/skills/ticket-sync has the workflow these limits serve.
# Plane has one tool per entity, and tool_input.action says what it does.
set -u

command -v jq >/dev/null || {
  echo "Blocked: jq is required by the repo's Claude hooks. Run 'mise install'." >&2
  exit 2
}

# The Auro project. Agents in this repo write to no other project.
auro=75c7bc1e-33d5-44ef-9cc7-e7b0411ea9c9
# The states a write may set. Backlog, Plane's default, only on create.
todo=99a844e9-ca8f-448f-bbf0-47dbaa6885dd
in_progress=4fb2f6f0-ad9b-42da-b6ad-5f00e51cb15a
in_review=ee5efe84-73a8-44dd-ae8c-7739a7f2349c
done_state=dc7e830b-e315-43a8-83c4-4c04bc4ee2c0
backlog=4d111c55-a43c-4e50-bf1b-f3ff67e7f2fe

input=$(cat)
field() { printf '%s' "$input" | jq -r --arg k "$1" '.tool_input[$k] // empty | tostring'; }
tool=$(printf '%s' "$input" | jq -r '.tool_name // empty')
entity=${tool#mcp__plane__}
action=$(field action)

block() {
  echo "Blocked: $1 (${entity} ${action:-no action}). Do it in Plane yourself." >&2
  exit 2
}

[ "$tool" = "mcp__plane__get_pql_reference" ] && exit 0

case "$action" in
  list | list_* | retrieve | retrieve_* | get | get_* | search | search_* | count | read | me) exit 0 ;;
esac

# The fields each write may carry, besides action and project_id.
case "$entity $action" in
  "workitem create") fields="name parent state assignees labels description_html description_stripped priority start_date target_date estimate_point" ;;
  "workitem update") fields="workitem_id state priority start_date target_date estimate_point" ;;
  "workitem manage_assignee") fields="workitem_id add_user_id" ;;
  "workitem manage_label") fields="workitem_id add_label_id" ;;
  "cycle manage_workitems") fields="cycle_id add_ids" ;;
  "module manage_workitems") fields="module_id add_ids" ;;
  "workitem_comment create") fields="workitem_id comment_html access" ;;
  "workitem_link create") fields="workitem_id url title" ;;
  "workitem_relation create") fields="workitem_id workitem_ids relation_type relation_definition_id relation_definition_label" ;;
  *) block "agents may create tickets and move them forward in Plane, but not delete, archive, edit, remove or change the project's setup" ;;
esac

# An empty string is a tool default the agent didn't set, so it doesn't count.
# A null does: it's how Plane clears a date or other field on update.
extra=$(printf '%s' "$input" | jq -r --arg ok "action project_id $fields" '
  (.tool_input // {}) | to_entries
  | map(select(.value != "") | .key)
  - ($ok | split(" "))
  | join(", ")')
[ -z "$extra" ] || block "this write may not carry ${extra}"

state=$(field state)
if [ -n "$state" ]; then
  case "$state" in
    "$todo" | "$in_progress" | "$in_review" | "$done_state") ;;
    "$backlog") [ "$action" = create ] || block "agents don't send a ticket back to Backlog" ;;
    *) block "agents set only Todo, In Progress, In Review or Done" ;;
  esac
fi

access=$(field access)
[ -z "$access" ] || [ "$access" = INTERNAL ] || block "agents' comments are internal only"

# The Plane tool turns @[<id>] into a mention tag, and Plane notifies on the
# tag, so a raw tag is blocked too.
if printf '%s' "$input" | jq -e '
  [.tool_input.comment_html, .tool_input.description_html, .tool_input.description_stripped]
  | any(type == "string" and (contains("@[") or test("mention-component"; "i")))' >/dev/null; then
  block "agents don't mention anyone"
fi

project=$(field project_id)
[ "$project" = "$auro" ] || block "agents in this repo write only to the Auro project (project ${project:-none})"

exit 0
