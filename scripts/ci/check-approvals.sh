#!/usr/bin/env bash
# Checks that every PR merged into a feature branch was approved (ADR-008): each
# needs an APPROVED review from someone other than its author, and a T2 plan PR
# needs one from the TECH_LEAD account. Needs GH_TOKEN, and TECH_LEAD on T2.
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

if [ "$tier" = T2 ]; then
  lead="${TECH_LEAD:-}"
  if [ -z "$lead" ]; then
    echo "The TECH_LEAD repository variable isn't set, so a T2 plan can't be checked." >&2
    exit 1
  fi
  # Every -Plan PR, because an amendment changes the plan the lead approved.
  if ! jq -e --arg lead "$lead" '
    all(.[] | select(.headRefName | endswith("-Plan"));
      any(.reviews[]; .state == "APPROVED" and .author.login == $lead))
  ' <<<"$prs" >/dev/null; then
    echo "This is a T2 change, and a -Plan PR has no approval from $lead (ADR-008)." >&2
    exit 1
  fi
fi
echo "Every PR into $head was approved."
