# Design: AURO-220 plans need a named plan reviewer

## Interfaces

No TypeSpec or `.proto` change. The script keeps its arguments, `check-approvals.sh <head_ref> <tier>`, and now also needs `PLAN_REVIEWERS` on every tier. The workflow passes it in:

```diff
       - name: Every PR behind this one was approved
         env:
           GH_TOKEN: ${{ github.token }}
+          PLAN_REVIEWERS: ${{ vars.PLAN_REVIEWERS }}
           TECH_LEAD: ${{ vars.TECH_LEAD }}
           TIER: ${{ needs.kind.outputs.tier }}
```

`PLAN_REVIEWERS` is a repository variable holding GitHub logins separated by commas, spaces or newlines. It starts as `mthahzan,piyal-madusanka,sabesan31`. The `TECH_LEAD` account must be on it, or a T2 plan someone else wrote would need two approvals, so on T2 the script checks that it is. Logins compare exactly, as `TECH_LEAD` does today. GitHub returns each in its canonical case.

## The rules

The script checks these in order and stops at the first that fails, naming each PR that fails it:

| # | Applies to | Needs |
|---|---|---|
| 1 | Every merged PR into the feature branch | An `APPROVED` review from an account other than its author. Unchanged |
| 2 | Every merged `-Plan` PR, amendments included | An `APPROVED` review from an account in `PLAN_REVIEWERS` other than its author. New |
| 3 | On T2, every `-Plan` PR opened by an account other than `TECH_LEAD` | An `APPROVED` review from `TECH_LEAD`. Today's check, minus the tech lead's own plans |

On a T2 plan the tech lead wrote, rule 2 stands in for rule 3.

Between rules 1 and 2, the script checks its variables and fails with a message naming them:

- If `PLAN_REVIEWERS` holds no login, because it's unset, empty or only separators, it fails.
- On T2, if `TECH_LEAD` is unset it fails, as today. If `TECH_LEAD` isn't in `PLAN_REVIEWERS`, it fails with a message naming both variables, rather than letting rule 2 name every T2 plan someone else wrote.

The script builds the list once and passes it as JSON to every jq that reads it:

```bash
list=$(jq -nc --arg reviewers "${PLAN_REVIEWERS:-}" \
  '$reviewers | [splits("[\\s,]+")] | map(select(length > 0))')
# then: jq --argjson list "$list" …
```

Rule 2's jq:

```jq
.[]
| select(.headRefName | endswith("-Plan"))
| .author.login as $author
| select(
    any(.reviews[]; .state == "APPROVED" and .author.login != $author
      and (.author.login | IN($list[])))
    | not)
| "  #\(.number) \(.title)"
```

Rule 3's jq:

```jq
.[]
| select((.headRefName | endswith("-Plan")) and .author.login != $lead)
| select(any(.reviews[]; .state == "APPROVED" and .author.login == $lead) | not)
| "  #\(.number) \(.title)"
```

On a pass, the script prints one line per `-Plan` PR, such as `#514 by mthahzan, approved by sabesan31`, so the final PR's reviewer can see who stood in:

```jq
.[]
| select(.headRefName | endswith("-Plan"))
| .author.login as $author
| "  #\(.number) by \($author), approved by \([.reviews[]
    | select(.state == "APPROVED" and .author.login != $author
        and (.author.login | IN($list[])))
    | .author.login] | unique | join(", "))"
```

## The docs

The docs say the same thing in the same words. Plans go to a plan reviewer, meaning an account in `PLAN_REVIEWERS`. T2 plans go to the tech lead, or to another plan reviewer when the tech lead wrote them. This goes in:

- ADR-007's flow step 3.
- ADR-008's gate row, and the text under its table (below).
- `CONTRIBUTING.md`'s tier table, step 2 and `approvals` row.
- plan-review's line on where plans go.
- `CLAUDE.md`'s tier table. Its T2 row's Process becomes "Full plan, reviewed by the tech lead, or another plan reviewer when the tech lead wrote it, with locked tests". Every session loads `CLAUDE.md`, and `/plan-draft` and `/plan-review` take from it who a T2 plan goes to, so it has to match the gate.

The text under ADR-008's table says three things:

- Plan reviewers are the accounts in the `PLAN_REVIEWERS` repository variable, which has no commit history.
- The list isn't a file in the repo because CI runs each PR's merge commit, so the branch a list gates could edit it and have the edit approved with it.
- `develop` has no branch protection, because the org is on GitHub Free, as `CONTRIBUTING.md` already says. On 2 Dec, the branch API said `protected: false`, and the protection and rulesets APIs answered 403 "Upgrade to GitHub Pro", even for an admin token. So a red `approvals` check and CODEOWNERS signal a merge that breaks the rules, but don't block it.

## Test strategy

T1, so no locked tests, and the script has no unit tests today. The walkthrough runs the script locally against real merged PRs, with `gh` signed in. Unless a row says otherwise, `PLAN_REVIEWERS=mthahzan,piyal-madusanka,sabesan31` and `TECH_LEAD=mthahzan`. Setting `TECH_LEAD` to another account stands in for a tech lead who wrote the plan.

- AURO-19 is T2. Its three `-Plan` PRs, #141, #151 and #241, were opened by `sabesan31` and approved by `mthahzan`, and every sub PR was approved.
- AURO-4 is T1. Its plan PR #124 was opened by `mthahzan` and approved only by `typeb-dev`.
- AURO-64 is T1. Its plan PRs were approved by `mthahzan`, and #290 also by `piyal-madusanka`.

| Branch and tier | Variables | Before | After | Scenario |
|---|---|---|---|---|
| `AURO-19/sabesan/Cedar-Evaluator` T2 | as above | exit 0 | exit 0, logging each plan's reviewer | a pass names each plan's reviewers |
| `AURO-19/sabesan/Cedar-Evaluator` T2 | `TECH_LEAD=kasun751`, `PLAN_REVIEWERS=mthahzan,piyal-madusanka,sabesan31,kasun751` | exit 1 | exit 1, naming #141, #151 and #241 | a T2 plan needs the tech lead |
| `AURO-19/sabesan/Cedar-Evaluator` T2 | `TECH_LEAD=kasun751` | exit 1 | exit 1, naming both variables | the tech lead isn't on the list |
| `AURO-19/sabesan/Cedar-Evaluator` T2 | `TECH_LEAD=sabesan31` | exit 1 | exit 0 | a T2 plan the tech lead wrote |
| `AURO-19/sabesan/Cedar-Evaluator` T1 | `PLAN_REVIEWERS=piyal-madusanka` | exit 0 | exit 1, naming #141, #151 and #241 | a plan needs a plan reviewer |
| `AURO-19/sabesan/Cedar-Evaluator` T2 | `PLAN_REVIEWERS=` | exit 0 | exit 1, saying the variable isn't set | no plan reviewers set |
| `AURO-4/mthahzan/ThreatModel` T1 | as above | exit 0 | exit 1, naming #124 | a plan needs a plan reviewer |
| `AURO-64/kishon/DemoConsole` T1 | as above | exit 0 | exit 0 | (unchanged) |

"Before" was run on 2 Dec. The list build, the variable checks and the jq programs above, run on the same `gh pr list` output in a scratch directory, give the "After" column. On AURO-89, rule 1 stops the script first, but rule 2 alone names #135, which has no review, and passes #101, the tech lead's plan approved by Sabesan. "An unapproved sub PR" is unchanged and keeps AURO-69's proof. "Approved afterwards" now needs the new approval to meet that PR's rules, so on a plan it must come from the list. AURO-20's final PR is the first real use.

## Non-functional requirements

- **Security:** this tightens the gate for every plan and loosens it only for the tech lead's own T2 plans. Even there, the approval must come from another named reviewer. `typeb-dev`, and any other account not on the list, no longer counts on a plan.
- **Performance, accessibility and privacy:** N/A. The job reads the same `gh pr list` output. It logs PR numbers, titles and the logins of reviewers, which GitHub already shows on each PR.

## Rollout and rollback

1. Thahsan sets `PLAN_REVIEWERS` in the repository's variables before this change's final PR opens, because that PR runs the new script.
2. CI runs on `pull_request`, so `approvals` checks out the PR's merge commit with `develop`. Once this merges, every final PR's next run uses the new rules, without first merging `develop` into its feature branch.
3. AURO-4's #124 needs an approval from someone on the list before AURO-4's final PR passes.

Rollback is reverting the final PR. The variable can stay, because nothing else reads it.

## Observability

The job's log, as today. A failure names each PR and the rule it missed. A pass names each plan's reviewers.

## Stop and amend

Beyond CLAUDE.md's list: any change to rule 1, any change to the `approvals` job beyond the one `env` line, or a second variable.

## Risks

- **The list lives in GitHub, not the repo.** A change to it leaves no commit. Org admins can change it, and the org's audit log records it. A senior engineer who joins needs adding, or their approval won't count on plans.
- **A plan opened for someone else.** If the tech lead opens a `-Plan` PR for a developer who is on the list, that developer's own approval would pass rules 1 and 2.
- **Nothing tests the script in CI,** as today. The walkthrough is the check.
- **The gate signals, it doesn't block.** With no branch protection on `develop`, a red `approvals` check stops nobody from merging. The rule holds because people honour it.

## I'm not sure about

- **Bots and read-only accounts on sub PRs.** GitHub counts an `APPROVED` review from an account without write access, or from an app that can review. The list now keeps those off plans, but rule 1 still accepts them on sub PRs. It's out of scope here and needs its own ticket.
