# ADR-008: Verify Changes Independently

## Status

Accepted

## Date

2026-10-30

## Decision

Code is checked by something that didn't write it. All agent work runs in people's own Claude Code. Nothing runs in CI, and CI holds no Anthropic key or login.

| Agent | Sees | Job | Run by |
|---|---|---|---|
| Test author | The approved plan only | Writes acceptance tests before code exists | The plan's reviewer, on T2 work |
| Fidelity | The plan and the diff only | Checks the diff does what the plan says, nothing more and nothing less | The reviewer, on final PRs for planned work |
| Adversarial | The diff only | Hunts for security problems, failure modes, concurrency bugs, leaks and poor error handling | The reviewer, on final PRs for planned work |

### Locked tests

- Tests sit at the contract level, such as HTTP, gRPC and policy allow/deny cases. Console behaviour is covered by walkthroughs.
- The plan's reviewer runs `/tests-from-plan`, never the implementer. It writes them to `tests/acceptance/<change>/` from a temporary worktree that holds only plans, contracts and tests. They are the first commit on the feature branch after the plan merges, and `tests.lock` in the change folder records their hashes.
- They sit behind an acceptance build tag or marker, so sub PRs still pass. CI runs a change's own tests on its PR into `develop`, where the whole change is present, and not after that change merges. A later change may rightly alter what an earlier one locked, and it can't edit those tests.
- CI fails if a locked file changes, or if the change's folder holds a file the lock doesn't list, and CODEOWNERS gives the tech lead `tests.lock`.
- Neither the developer nor their AI edits locked tests. If a test can't pass, that's a deviation, resolved by amending the plan and rerunning the test author.
- A rerun names the amended requirement. The test author tests only its scenarios that no locked test covers yet, in new files, so `tests.lock` only gains lines. A locked file changes only when the amendment and the rerun name it, and the commit names it too. The lock's history on the feature branch is the record.

### Where agents run

- They run as subagents with fresh context, on the person's own Claude Code, using that person's own login.
- `/review-pr` runs the fidelity and adversarial agents on final PRs, against the whole change. They don't run on sub PRs.
- The fidelity and adversarial agents can only read, and each is given only its input files.
- `review-verifier` tries to refute high and medium adversarial findings before they reach the draft, reading the code without seeing the reasoning.
- They get no production or Microsoft tenant credentials.
- Their findings go into the reviewer's draft, and nothing reaches the PR until the reviewer sends it.
- A fidelity finding not covered by the deviation log means the reviewer requests changes.
- A person must answer each high-severity adversarial finding before merge.

We start from Type B OS's `review-pr` skill and `review-verifier` agent. `/opsx:verify` stays a local self-check before opening a PR, because it doesn't block and it can't flag what the plan never mentioned.

### Gates

Checks are layered by where a PR is going, and CI tells them apart by its target branch. No gate uses AI.

| Check | Sub PR into a feature branch | PR into `develop` |
|---|---|---|
| Lint, types, unit tests, generated code, secret scan | Yes | Yes |
| 600-line cap | Yes | Only when there were no sub PRs |
| Dependency scan, migration order | No | Yes |
| The feature branch has a plan | Yes | Planned work |
| Locked tests | No | T2 |
| The plan PR and every sub PR were approved, a plan reviewer approved each plan, and the tech lead approved any T2 plan PR someone else opened | No | Planned work |

The approval check exists because a ruleset can't tell a feature branch from a plan or sub PR branch by name, so it can't require those approvals itself.

Plan reviewers are the accounts in the `PLAN_REVIEWERS` repository variable, which has no commit history. The list isn't a file in the repo, because CI runs each PR's merge commit, so the branch a list gates could edit it and have the edit approved with it. The tech lead can't approve a plan PR they opened, so on a T2 plan PR the tech lead opened, another plan reviewer's approval stands in, and that reviewer runs `/tests-from-plan` as usual. The check goes by who opened the PR, not who wrote the plan.

`develop` has no branch protection, because the org is on GitHub Free. On 2 Dec 2026, the branch API said `protected: false`, and the protection and rulesets APIs answered 403 "Upgrade to GitHub Pro", even for an admin token. So a red `approvals` check and CODEOWNERS signal a merge that breaks these rules, but don't block it.

Sprint 2 adds coverage on changed lines to PRs into `develop`. Sprints 3 and 4 add mutation testing on the policy engine.

### Exceptions

- AURO-7, AURO-8 and AURO-18 run without independent review, by the tech lead's decision on 10 Nov 2026, to meet Demo 1. The tech lead reviews those plans and writes their locked tests, so the `approvals` check fails on their final PRs. No other ticket inherits this.
- AURO-119 runs without independent review, by the tech lead's decision on 13 Nov 2026. It has to be on `develop` before the frozen branch on Wed 18 Nov, or nobody can sign in to UAT for Demo 1. The tech lead reviews its plan, writes its locked tests and reviews its sub PRs, #261, #262 and #265, so the `approvals` check fails on its final PR, naming the plan PR and those three. The sub PRs were added on 14 Nov 2026, after they merged. No other ticket inherits this.
- AURO-114 runs without independent review, by the tech lead's decision on 13 Nov 2026. The MCP route is the last gateway piece of Demo 1's flow, and it lands after AURO-8, so it has to be on `develop` before the freeze on Thu 26 Nov. The tech lead reviews its plan and writes its locked tests, so the `approvals` check fails on its plan PR and final PR. No other ticket inherits this.
- AURO-28 runs without independent review, by the tech lead's decision on 14 Nov 2026. Approvals hold Demo 1's pending beat, and AURO-30, AURO-29 and AURO-64's Approve and Deny buttons build on its contract, so it has to be on `develop` by Fri 20 Nov. The tech lead reviews its plan and its sub PRs, and writes its locked tests, so the `approvals` check fails on its final PR, naming the plan PR and each sub PR. No other ticket inherits this.
- AURO-30 runs without independent review, by the tech lead's decision on 17 Nov 2026. It's the Authorizer's half of approvals, which Demo 1's pending beat needs, and it builds on AURO-28, so it has to be on `develop` by Wed 25 Nov, a day before the freeze. The tech lead reviews its plan and its sub PRs, and writes its locked tests, so the `approvals` check fails on its final PR, naming the plan PR and each sub PR. No other ticket inherits this.
- AURO-122 runs without independent review, by the tech lead's decision on 18 Nov 2026. It puts the gateway on UAT and gives Copilot Studio its MCP route, which Demo 1's gate on Mon 23 Nov needs, or the demo switches to the intake agent. The tech lead reviews its plan, #360, and its sub PRs `-Tenant` and `-Uat`, and writes its locked tests, so the `approvals` check fails on its final PR, naming the plan PR and those two sub PRs. The sub PRs were added on 18 Nov 2026, before either was opened. Its `-CopilotStudio` sub PR is Piyal's, so the tech lead's approval of it is independent. No other ticket inherits this.
- AURO-161 runs without independent review, by the tech lead's decision on 24 Nov 2026. It's the console API contract that Demo 1's Overview, Policies and Approvals screens build on, and AURO-162, AURO-39, AURO-40 and AURO-42 wait for it, so it has to be on `develop` by Wed 25 Nov, midday, a day before the freeze. The tech lead reviews its plan and writes its locked tests, and its code goes on the feature branch with no sub PRs, so the `approvals` check fails on its final PR, naming the plan PR. No other ticket inherits this.
- AURO-163 runs without independent review, by the tech lead's decision on 24 Nov 2026. It closes Demo 1's approval loop: once Jordan decides, Auro Approvals tells Maya to ask again, because Auro keeps no arguments to replay the call. It has to be on `develop` by the freeze on Thu 26 Nov. The tech lead reviews its plan and the sub PRs he writes, and writes its locked tests, so the `approvals` check fails on its final PR, naming the plan PR and those sub PRs. Piyal's sub PRs for the Teams bot are approved by the tech lead, which is independent. No other ticket inherits this.

### Review packet

From Sprint 2, the `/review-pr` draft gathers the deviation log, agent reports, test results and a scripted walkthrough. Until then, the draft carries the agent findings.

### Human testing

Developers test on local Compose before merge, and on DAE after merge. Per-PR preview environments can't cover the Microsoft scenes, because Copilot Studio has one hook slot per environment.

## Rationale

An agent that helped write the code shares its assumptions. Seeing only the plan and diff makes the fidelity check independent, and the diff is what shows work the plan never mentioned. This also suits a security product with thin review capacity: reviewers start from checked findings, not a raw diff.

## Consequences

- Reviewers get checked findings before a feature reaches `develop`.
- Agent findings arrive late in a stack, and each fix is one more sub PR.
- Nothing forces the agents to run. The reviewer's approval is the check, so the review states the commit they ran at.
- Agents use the reviewer's Claude Code plan, so most T2 usage falls on the tech lead. We track cost per ticket.
- Isolation is softer than a sandbox: an agent with read access could look beyond its inputs. Fresh context and instructions keep it independent, not a technical barrier.
- Agents raise false positives, which take time to answer.
- The test lock adds friction when a plan turns out to be wrong.
- Locked tests aren't regression tests. Once a change merges, nothing runs its suite again, so a later change can break that contract unnoticed. T1 changes never ran locked tests anyway, and unit tests in `make check` run on every PR.

## Alternatives Considered

- `/opsx:verify` as the fidelity check: rejected, because it runs in the developer's context and doesn't block.
- Review by the same session that wrote the code: rejected, because it isn't independent.
- Running the agents in CI: rejected, because we won't hold API keys or sign anyone in on the CI server. It would have given a hard gate and stricter isolation.
- Mutation testing across all three languages before the demo: rejected as too costly for now.
- Running every locked suite on every T2 final PR, and retiring a suite once its change is archived: rejected. A change archives in its own final PR, the one PR that has to run its suite, so retiring takes a later PR that deletes locked files, and the next T2 change fails until that PR merges. In the end no old suite runs either way.
