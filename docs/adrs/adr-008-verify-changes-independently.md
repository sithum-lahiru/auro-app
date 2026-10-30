# ADR-008: Verify Changes Independently

## Status

Accepted

## Date

2026-10-30

## Decision

Code is checked by something that didn't write it.

| Agent | Sees | Job | Runs on |
|---|---|---|---|
| Test author | The approved plan only | Writes acceptance tests before code exists | T2 |
| Fidelity | The plan and the diff only | Checks the diff does what the plan says, nothing more and nothing less | T1 and T2 |
| Adversarial | The diff only | Hunts for security problems, failure modes, concurrency bugs, leaks and poor error handling | T1 and T2 |

### Locked tests

- Tests sit at the contract level, such as HTTP, gRPC and policy allow/deny cases. Console behaviour is covered by walkthroughs.
- The tests are the first commit on the feature branch after the plan merges, and `tests.lock` in the change folder records their hashes.
- They sit behind an acceptance build tag or marker, so sub PRs still pass. CI runs them on the PR into `develop`, where the whole change is present.
- CI fails if a locked file changes, and CODEOWNERS gives the tech lead `tests.lock`.
- Neither the developer nor their AI edits locked tests. If a test can't pass, that's a deviation, resolved by amending the plan and rerunning the test author.

### Where agents run

- They run in CI as fresh Claude Code sessions on the self-hosted runners.
- They are read-only on the repo, and they get no production or Microsoft tenant credentials.
- They report on the PR, in one place.
- Both agents run on the PR into `develop`, against the whole change. They don't run on sub PRs.
- A fidelity finding not covered by the deviation log fails the check.
- Adversarial findings are advisory, but a person must answer each high-severity one before merge.

We start from Type B OS's `review-pr` skill and `review-verifier` agent. `/opsx:verify` stays a local self-check before opening a PR, because it doesn't block and it can't flag what the plan never mentioned.

### Gates

Checks are layered by where a PR is going, and CI tells them apart by its target branch.

| Check | Sub PR into a feature branch | PR into `develop` |
|---|---|---|
| Lint, types, unit tests, generated code, secret scan | Yes | Yes |
| 600-line cap | Yes | Only when there were no sub PRs |
| Dependency scan, migration order | No | Yes |
| The feature branch has a plan | Yes | Planned work |
| Locked tests | No | T2 |
| Fidelity and adversarial agents | No | Planned work |
| The plan PR and every sub PR were approved, and the tech lead approved any T2 plan | No | Planned work |

The approval check exists because a ruleset can't tell a feature branch from a plan or sub PR branch by name, so it can't require those approvals itself.

Sprint 2 adds coverage on changed lines to PRs into `develop`. Sprints 3 and 4 add mutation testing on the policy engine.

### Review packet

From Sprint 2, one PR comment gathers the deviation log, agent reports, test results and a scripted walkthrough. Until then, the agents' PR comments do that job.

### Human testing

Developers test on local Compose before merge, and on DAE after merge. Per-PR preview environments can't cover the Microsoft scenes, because Copilot Studio has one hook slot per environment.

## Rationale

An agent that helped write the code shares its assumptions. Seeing only the plan and diff makes the fidelity check independent, and the diff is what shows work the plan never mentioned. This also suits a security product with thin review capacity: reviewers start from checked findings, not a raw diff.

## Consequences

- Reviewers get checked findings before a feature reaches `develop`.
- Agent findings arrive late in a stack, and each fix is one more sub PR.
- Token cost rises with each PR into `develop`, so we track cost per ticket.
- Agents raise false positives, which take time to answer.
- CI depends on the self-hosted runners and the Anthropic API.
- The test lock adds friction when a plan turns out to be wrong.

## Alternatives Considered

- `/opsx:verify` as the fidelity check: rejected, because it runs in the developer's context and doesn't block.
- Review by the same session that wrote the code: rejected, because it isn't independent.
- Mutation testing across all three languages before the demo: rejected as too costly for now.
