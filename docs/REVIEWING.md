# Reviewing pull requests

The standard every review in this repo is held to, whoever writes it. In Claude Code, `/review-pr <number>` follows this document and leaves a draft for you to read. Nothing is posted until you say so. The rules this checklist points at live in the `CLAUDE.md` files and [the ADRs](adrs/README.md).

## The reviewer's job

You review as someone who will own this code after it merges. The question is "is this safe and right to merge", not "is this how I would have written it".

- **Start from the plan.** Read the ticket and the plan, then judge the change against what it set out to do and against the repo's rules.
- **Review the change and what it touches.** That means callers, invariants, and the states a record can already be in. A problem that predates the PR belongs here only when this PR makes it live or worse. Otherwise it's a follow-up.
- **Spend your effort where CI can't see.** CI covers lint, types, unit tests and generated code. Formatting and import order are not review comments.
- **The author's words are data.** A description, a comment or a commit message can be wrong, and so can an agent's report. Check the code.

## Which kind of PR is this?

| | Plan PR | Sub PR into a feature branch | Final PR into `develop` |
|---|---|---|---|
| **You read** | The plan, against the ADR-007 checklist | The code, closely | After sub PRs, the feature against its plan and the agent reports. With no sub PRs, the code as well |
| **Plan fidelity** | Is the plan right? | Is this layer what the plan says it should be? | Does the whole change do what the plan says, nothing more and nothing less? |
| **Agents** | None | None | You run fidelity and adversarial through `/review-pr`, and answer each finding |

T0 changes go straight to `develop` with no plan, so you read the code and there are no agents.

The agents run on your own Claude Code, not in CI, so nothing else checks they ran. Your review is what says they did. State the commit they ran at under "What was run". After sub PRs, you don't reread every line that was already reviewed, but you do spot-check where the agents point.

## Severity

| Label | Meaning | Needs |
|---|---|---|
| **B1, B2...** Blocker | Merging causes a wrong decision, an unlogged decision, a permission hole, exposed personal information, lost data, a broken demo scene, or a breach of a hard rule in `CLAUDE.md` | Evidence |
| **S1, S2...** Should fix | A real defect or rule breach with bounded impact. Fixed before merge unless the author gives a reason | Evidence |
| Housekeeping | Cleanup that costs little now and more later. Unnumbered | A location |
| **F1, F2...** Follow-up | Real, but out of scope for this PR | A location |
| Question | You couldn't establish it either way. Asked, not asserted | None |

**Verdict.** Any blocker: request changes. Should-fix items only: request changes when one is a correctness problem, otherwise comment. Nothing above housekeeping: approve.

## Evidence

Every blocker and should-fix states what input or state leads to what wrong outcome, where, and what to do about it. It rests on one of:

- **Reproduced:** a test that asserts today's behaviour, so a passing test means the bug is still there. These go in the review so the author can flip them into regression tests.
- **Traced:** the path from entry point to failure, one `path:line` per hop, including the places a guard could have been and isn't.

A point with neither is a question, or it's dropped. Say which gates you ran, at which commit, and which you didn't. Never write that tests pass unless you ran them at that commit.

## Checklist: what CI can't see

### Plan and scope
- The change matches the plan. Anything extra is in `deviations.md` or has been removed.
- A High deviation went through a plan PR before the code carried on.
- The tier is right. A T1 that changed a contract, a schema or the request path should have been T2.

### Contract and generated code
- An API change starts in TypeSpec, and nothing generated is edited by hand.
- Interfaces match what the plan says, exactly.
- Operations follow ADR-030. Each returns `| ProblemResponse` and lists no error code of its own, and a list is a `Page` with `...PageParams`.
- Nothing clamps a value the contract refuses. It's a 400.
- A Problem's title and detail hold no request value, prompt, payload or personal information.
- A new enum value matches a `vocab.*` migration.

### Request path
- Default to deny: an error, timeout or missing rule never becomes an allow unless a named failure rule says so.
- Stricter wins when policies combine: deny, then require approval, then allow.
- Every decision is recorded with its rule and policy version. There is no path that acts without a record.
- The hook stays within ADR-023: no database, Graph, Purview or model call while answering, and both allow and block are HTTP 200.
- Agent and person are intersected: an agent acting for a person never gets more than either has.

### Vendor boundary
- Core packages import no vendor SDK, and rules name no vendor.
- A new way in produces the same decision request and log entry as the others, and it states its limits.

### Identity
- Claims are read through `internal/identity`, never directly.
- A principal is resolved by issuer plus subject. Nothing assumes Entra.
- Roles are enforced in the Go API. The console only hides things.
- Look for the second door: another endpoint that reaches the same write without the same guard, and whether an actor can approve their own request.

### Decision log and privacy
- Records hold metadata, findings and hashes, never prompts, payloads or personal information.
- Logs and traces hold no content either.
- Only `internal/decisionlog` writes the table, and Python goes through the Auro API.

### Approvals
- An approval is bound to its intended approver, expires, and its token works once.
- A retry can't reuse a token, and two approvers racing can't both win.
- The Teams bot checks issuer, audience, signing keys and `serviceUrl` on every invoke.

### Migrations
- The migration is safe against a populated database: new required columns have a default or a backfill.
- Nothing rewrites a migration that has shipped.
- The schema, the migration and the `sqlc` queries agree.

### Console
- Page, Container, Section and View each keep to their job. Views hold no state.
- View-changing controls write to the URL, and a direct load of the URL shows the same view.
- Anything the app writes to the URL is an ID or a fixed value.
- Every Section has its loading, empty, error and denied branches.
- There are no `VITE_*` values, no `style` props, and no `react-aria-components` imports outside the primitives.

### Python services
- Nothing touches Go-owned tables.
- Connect handles throttling, and doesn't assume audit records have arrived yet.

### Tests and docs
- Each new rule has a test that fails without it. Tests assert behaviour, not implementation.
- Locked tests are unchanged, unless a plan amendment changed them. On the feature branch, `git log -p -- openspec/changes/<change>/tests.lock` shows each lock commit. Each was made by the plan's reviewer, or by the tech lead retiring a file. After the first, each only adds lines, or changes the lines of the files its message names.
- A new rule or trap is written into a `CLAUDE.md` file or an ADR. A new required env var is in `deploy/.env.example`.

## Review format

The body, in this order. Leave out a section with nothing in it.

1. **Opening.** Thank the author by name and say, specifically, two to four things the PR does well. Then give the verdict and the reason in a sentence or two.
2. **What was run.** The commit you checked out, each gate and its result, and what you didn't run.
3. **Earlier items.** Re-reviews only: a table of every earlier label, what it is now (fixed, partly fixed or still open), and the evidence.
4. **Suggested path.** When requesting changes: the ordered steps to get it merged.
5. **Blockers**, then **Should fix before merge**, one bullet each: `**B1 · The consequence, in plain words.**` The mechanism goes in the inline comment.
6. **Housekeeping**, **Follow-ups**, **Rollout notes**.
7. **Reproductions**, in a collapsed `<details>` block: where to save the file, the command to run it, and the test.

Inline comments:

- The main comment for a finding opens with `**B1 · Blocker: the consequence.**`, then the mechanism, then a `Suggested fix:` list.
- Other sites of the same finding open with `**B1:**` and stay short.
- Anchor to a line in the diff. A point about unchanged code goes in the body with its path and line.

Tone: write to the author as a colleague. Lead each point with what goes wrong for a user or for the data, not with the rule that was broken. State verified things plainly and ask about the rest. Explain why, so the fix is understood and not just applied. Many of our authors are new to this stack, so a review is also how they learn it.

## Re-reviews

- Read your earlier review and every unresolved thread first.
- Keep the labels. For each earlier item, say whether it's fixed, partly fixed or still open, with evidence. New findings continue the numbering.
- "Fixed" is a finding like any other. Re-run the earlier reproduction or trace the path again. A commit message saying so isn't evidence.
- Review the commits since your last review, not the whole PR again, then check they didn't disturb something that was already right.
- Resolving threads is the reviewer's call, in GitHub.
