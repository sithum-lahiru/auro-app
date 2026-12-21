#!/usr/bin/env bash
# Tests the repo's Claude hooks. Run from the repo root.
set -u

pass=0
fail=0

run() {
  local script=$1 json=$2 want=$3 label=$4 got
  printf '%s' "$json" | "$script" >/dev/null 2>&1
  got=$?
  if [ "$got" -eq "$want" ]; then
    pass=$((pass + 1))
  else
    fail=$((fail + 1))
    echo "FAIL: $label (wanted $want, got $got)"
  fi
}

bash_json() { jq -n --arg c "$1" '{tool_input: {command: $c}}'; }
edit_json() { jq -n --arg p "$1" '{tool_input: {file_path: $p}}'; }
g=.claude/hooks/guard-bash.sh
for c in \
  'gh pr merge 12' 'gh pr merge' 'gh -R o/r pr merge 12' 'GH_TOKEN=x gh pr merge 12' \
  'echo hi && gh pr merge 12' 'gh api -X PUT repos/o/r/pulls/12/merge' \
  'gh api graphql -f query="mutation { mergePullRequest }"' \
  'git push --force' 'git push -f origin x' 'git -C . push --force' \
  'git push --force-with-lease origin x' 'git push origin +x' \
  'git push origin develop' 'git push origin HEAD:develop' \
  'git commit --no-verify -m x' 'git push --no-verify'; do
  run "$g" "$(bash_json "$c")" 2 "block: $c"
done
for c in \
  'git status' 'gh pr view 12' 'gh pr create' 'git push -u origin AURO-42/kishon/Approvals' \
  'git commit -m "explain gh pr merge"' 'git log --grep=develop' \
  'git push origin release-0.1.0' 'git fetch origin develop' 'make check' \
  'echo "git push --force"'; do
  run "$g" "$(bash_json "$c")" 0 "allow: $c"
done

e=.claude/hooks/guard-edit.sh
for p in \
  /r/docs/pack/Auro_Architecture.md /r/tests/acceptance/auro-1/a_test.go \
  /r/openspec/changes/auro-1-x/tests.lock /r/api/openapi/auro.yaml \
  /r/openspec/changes/archive/2026-11-30-auro-1-x/tests.lock \
  /r/console/src/shared/api/model/x.ts /r/internal/generated/q.go /r/internal/auth/internal/queries/db.go; do
  run "$e" "$(edit_json "$p")" 2 "block: $p"
done
for p in /r/docs/adrs/README.md /r/internal/policy/a.go /r/internal/auth/queries.sql /r/console/src/features/x.ts /r/openspec/changes/auro-1-x/design.md \
  /r/.claude/worktrees/tests-auro-1-x/tests/acceptance/auro-1-x/a_test.go; do
  run "$e" "$(edit_json "$p")" 0 "allow: $p"
done

l=.claude/hooks/guard-plane.sh
auro=75c7bc1e-33d5-44ef-9cc7-e7b0411ea9c9
other=00000000-0000-0000-0000-000000000001
todo=99a844e9-ca8f-448f-bbf0-47dbaa6885dd
in_progress=4fb2f6f0-ad9b-42da-b6ad-5f00e51cb15a
in_review=ee5efe84-73a8-44dd-ae8c-7739a7f2349c
done_state=dc7e830b-e315-43a8-83c4-4c04bc4ee2c0
backlog=4d111c55-a43c-4e50-bf1b-f3ff67e7f2fe
cancelled=0b07d457-1c13-4077-8ce4-7e18481fce7e

# pj <tool> <action> [object]: a Plane call in the Auro project. The object is a
# jq expression merged into tool_input. It may use $other for another project,
# and $todo, $ip, $ir, $dn, $bl and $cx for the states.
pj() {
  local o=${3:-}
  [ -n "$o" ] || o='{}'
  jq -n --arg t "mcp__plane__$1" --arg a "$2" --arg auro "$auro" --arg other "$other" \
    --arg todo "$todo" --arg ip "$in_progress" --arg ir "$in_review" --arg dn "$done_state" \
    --arg bl "$backlog" --arg cx "$cancelled" \
    "{tool_name: \$t, tool_input: ({action: \$a, project_id: \$auro} + ($o))}"
}
# A test whose JSON doesn't build fails, rather than passing as blocked.
plane() {
  local want=$1 j
  shift
  if j=$(pj "$@" 2>/dev/null); then
    run "$l" "$j" "$want" "$([ "$want" -eq 0 ] && echo allow || echo block): $1 $2 ${3:-}"
  else
    fail=$((fail + 1))
    echo "FAIL: the test's JSON doesn't build: $*"
  fi
}
allow() { plane 0 "$@"; }
deny() { plane 2 "$@"; }

# Reads, in any project.
for a in 'workitem list' 'workitem retrieve' 'workitem count' 'cycle list_workitems' 'project get' \
  'state list' 'workitem_attachment read' 'member me'; do
  allow ${a% *} ${a#* } '{project_id: null}'
done
allow get_pql_reference '' '{project_id: null}'

# "a ticket moves to In Progress", and the other writes the workflow makes.
allow workitem update '{workitem_id: "w", state: $ip}'
allow workitem update '{workitem_id: "w", state: $todo}'
allow workitem update '{workitem_id: "w", state: $ir}'
allow workitem update '{workitem_id: "w", state: $dn}'
allow workitem update '{workitem_id: "w", state: $ip, name: "", priority: ""}'
allow workitem create '{name: "Plan: x", parent: "w", state: $ip, assignees: ["u"], description_html: "<p>Part of AURO-1.</p>"}'
allow workitem create '{name: "x", state: $bl}'
allow workitem manage_assignee '{workitem_id: "w", add_user_id: "u", remove_user_id: ""}'
allow workitem manage_label '{workitem_id: "w", add_label_id: "l"}'
allow workitem_comment create '{workitem_id: "w", comment_html: "<p>Blocked by AURO-2.</p>"}'
allow workitem_comment create '{workitem_id: "w", comment_html: "<p>x</p>", access: "INTERNAL"}'
allow workitem_link create '{workitem_id: "w", url: "https://github.com/o/r/pull/1", title: "PR #1"}'
allow workitem_relation create '{workitem_id: "w", workitem_ids: ["v"], relation_type: "blocked_by"}'

# "nothing destructive"
for a in 'workitem delete' 'workitem archive' 'workitem_comment update' 'workitem_comment delete' \
  'workitem_link update' 'workitem_link delete' 'workitem_relation delete' \
  'workitem_relation create_definition' 'workitem_attachment upload_from_url' 'workitem_attachment delete' \
  'work_log create' 'state create' 'state update' 'label create' 'project update' \
  'workitem_type create' 'workitem_type resolve' 'intake create' 'cycle create' 'cycle update' \
  'cycle delete' 'cycle archive' 'cycle complete' 'cycle transfer_workitems' 'module create' 'module delete'; do
  deny ${a% *} ${a#* }
done
deny workitem manage_assignee '{workitem_id: "w", remove_user_id: "u"}'
deny workitem manage_label '{workitem_id: "w", remove_label_id: "l"}'
deny workitem update '{workitem_id: "w", assignees: []}'
deny workitem update '{workitem_id: "w", labels: []}'

# "priority, dates and estimate may change; name, description, parent, assignees and labels may not"
for o in '{priority: "high"}' '{start_date: "2026-12-01"}' '{target_date: "2026-12-08"}' \
  '{estimate_point: "e"}' '{target_date: null}' '{start_date: null}' '{priority: null}' '{estimate_point: null}'; do
  allow workitem update "{workitem_id: \"w\", state: \$ip} + $o"
done
for o in '{name: "x"}' '{description_html: "<p>x</p>"}' '{parent: "v"}' '{assignees: ["u"]}' '{labels: ["l"]}' \
  '{nickname: "x"}' '{name: null}' '{description_html: null}' '{parent: null}' '{assignees: null}' '{labels: null}'; do
  deny workitem update "{workitem_id: \"w\", state: \$ip} + $o"
done
for o in '{priority: "high"}' '{start_date: "2026-12-01"}' '{target_date: "2026-12-08"}' '{estimate_point: "e"}'; do
  allow workitem create "{name: \"x\"} + $o"
done
deny workitem create '{name: "x", point: 3}'

# "a ticket goes in a sprint and a module"
allow cycle manage_workitems '{cycle_id: "c", add_ids: "w"}'
allow module manage_workitems '{module_id: "m", add_ids: "w"}'
deny cycle manage_workitems '{cycle_id: "c", remove_ids: "w"}'
deny module manage_workitems '{module_id: "m", remove_ids: "w"}'
deny cycle manage_workitems '{cycle_id: "c", add_ids: "w", name: "x"}'
deny module manage_workitems '{module_id: "m", add_ids: "w", name: "x"}'

# "known states only"
deny workitem update '{workitem_id: "w", state: $cx}'
deny workitem create '{name: "x", state: $cx}'
deny workitem update '{workitem_id: "w", state: "11111111-1111-1111-1111-111111111111"}'
deny workitem update '{workitem_id: "w", state: $bl}'

# "no one is notified"
deny workitem_comment create '{workitem_id: "w", comment_html: "<p>x</p>", access: "EXTERNAL"}'
deny workitem_comment create '{workitem_id: "w", comment_html: "<p>@[u] can you look?</p>"}'
deny workitem create '{name: "x", description_html: "<p>@[u]</p>"}'
deny workitem_comment create '{workitem_id: "w", comment_html: "<p><mention-component entity_name=\"user_mention\" entity_identifier=\"u\"></mention-component></p>"}'
deny workitem_comment create '{workitem_id: "w", comment_html: "<p><MENTION-COMPONENT></MENTION-COMPONENT></p>"}'
deny workitem create '{name: "x", description_stripped: "<mention-component entity_identifier=\"u\">"}'

# "another project"
deny workitem create '{project_id: $other, name: "x"}'
deny workitem update '{project_id: $other, workitem_id: "w", state: $ip}'
deny workitem_comment create '{project_id: $other, workitem_id: "w", comment_html: "<p>x</p>"}'
deny workitem_link create '{project_id: $other, workitem_id: "w", url: "https://github.com/o/r/pull/1"}'
deny cycle manage_workitems '{project_id: $other, cycle_id: "c", add_ids: "w"}'
deny module manage_workitems '{project_id: $other, module_id: "m", add_ids: "w"}'
deny workitem create '{project_id: null, name: "x"}'

# No action at all.
deny workitem '' '{workitem_id: "w"}'

echo "hooks: $pass passed, $fail failed"
[ "$fail" -eq 0 ]
