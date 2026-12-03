#!/usr/bin/env bash
# Checks that every PR merged into a feature branch was approved (ADR-008):
#   1. Every PR has an APPROVED review from someone other than its author.
#   2. Every -Plan PR has one from a plan reviewer: an account in
#      PLAN_REVIEWERS other than its author.
#   3. On T2, every -Plan PR opened by someone other than TECH_LEAD has one
#      from TECH_LEAD. The tech lead can't approve their own, so rule 2
#      stands in there.
# Needs GH_TOKEN and PLAN_REVIEWERS, and TECH_LEAD on T2. PLAN_REVIEWERS holds
# GitHub logins separated by commas, spaces or newlines, and on T2 it must
# hold TECH_LEAD.
# Usage: scripts/ci/check-approvals.sh <head_ref> <tier>
set -euo pipefail

usage='usage: scripts/ci/check-approvals.sh <head_ref> <tier>'
head="${1:?$usage}"
tier="${2:?$usage}"
repo="${GITHUB_REPOSITORY:-Type-B-Digital/auro}"

prs=$(gh pr list --repo "$repo" --base "$head" --state merged --limit 200 \
  --json number,title,headRefName,author,reviews)

if ! jq -e 'any(.[]; .headRefName | endswith("-Plan"))' <<<"$prs" >/dev/null; then
  echo "No merged -Plan PR into $head, so no plan was approved (ADR-008)." >&2
  exit 1
fi

# Rule 1.
unapproved=$(jq -r '
  .[]
  | select(
      .author.login as $author
      | any(.reviews[]; .state == "APPROVED" and .author.login != $author) | not
    )
  | "  #\(.number) \(.title)"
' <<<"$prs")

if [ -n "$unapproved" ]; then
  echo "These PRs into $head have no approval from someone other than their author (ADR-008):" >&2
  echo "$unapproved" >&2
  exit 1
fi

# Built once, so every check below reads the same list.
list=$(jq -nc --arg reviewers "${PLAN_REVIEWERS:-}" \
  '$reviewers | [splits("[\\s,]+")] | map(select(length > 0))')

if [ "$list" = '[]' ]; then
  echo "The PLAN_REVIEWERS repository variable isn't set, so no plan can be checked (ADR-008)." >&2
  exit 1
fi

if [ "$tier" = T2 ]; then
  lead="${TECH_LEAD:-}"
  if [ -z "$lead" ]; then
    echo "The TECH_LEAD repository variable isn't set, so a T2 plan can't be checked." >&2
    exit 1
  fi
  if ! jq -en --arg lead "$lead" --argjson list "$list" '$lead | IN($list[])' >/dev/null; then
    echo "TECH_LEAD ($lead) isn't in PLAN_REVIEWERS, so a T2 plan can't be checked. Add it to PLAN_REVIEWERS (ADR-008)." >&2
    exit 1
  fi
fi

# Rule 2. Every -Plan PR, because an amendment changes the plan that was approved.
no_reviewer=$(jq -r --argjson list "$list" '
  .[]
  | select(.headRefName | endswith("-Plan"))
  | .author.login as $author
  | select(
      any(.reviews[]; .state == "APPROVED" and .author.login != $author
        and (.author.login | IN($list[])))
      | not)
  | "  #\(.number) \(.title)"
' <<<"$prs")

if [ -n "$no_reviewer" ]; then
  echo "These -Plan PRs into $head have no approval from a plan reviewer in PLAN_REVIEWERS other than their author (ADR-008):" >&2
  echo "$no_reviewer" >&2
  exit 1
fi

# Rule 3.
if [ "$tier" = T2 ]; then
  no_lead=$(jq -r --arg lead "$lead" '
    .[]
    | select((.headRefName | endswith("-Plan")) and .author.login != $lead)
    | select(any(.reviews[]; .state == "APPROVED" and .author.login == $lead) | not)
    | "  #\(.number) \(.title)"
  ' <<<"$prs")

  if [ -n "$no_lead" ]; then
    echo "This is a T2 change, and these -Plan PRs opened by someone else have no approval from $lead (ADR-008):" >&2
    echo "$no_lead" >&2
    exit 1
  fi
fi

echo "Every PR into $head was approved. Each plan's reviewers:"
jq -r --argjson list "$list" '
  .[]
  | select(.headRefName | endswith("-Plan"))
  | .author.login as $author
  | "  #\(.number) by \($author), approved by \([.reviews[]
      | select(.state == "APPROVED" and .author.login != $author
          and (.author.login | IN($list[])))
      | .author.login] | unique | join(", "))"
' <<<"$prs"
