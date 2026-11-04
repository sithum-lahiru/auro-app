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
plane_json() { jq -n --arg t "$1" --arg a "$2" '{tool_name: $t, tool_input: (if $a == "" then {} else {action: $a} end)}'; }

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
for a in 'workitem list' 'workitem retrieve' 'cycle list_workitems' 'project get'; do
  run "$l" "$(plane_json "mcp__plane__${a% *}" "${a#* }")" 0 "allow: $a"
done
for a in 'workitem create' 'workitem update' 'cycle delete' 'cycle archive' 'cycle manage_workitems'; do
  run "$l" "$(plane_json "mcp__plane__${a% *}" "${a#* }")" 2 "block: $a"
done
run "$l" "$(plane_json mcp__plane__workitem '')" 2 "block: no action"
run "$l" "$(plane_json mcp__plane__get_pql_reference '')" 0 "allow: pql reference"

echo "hooks: $pass passed, $fail failed"
[ "$fail" -eq 0 ]
