# Contributing

This is how work moves in Auro. The decisions behind it are in the ADRs, and [CLAUDE.md](CLAUDE.md) is the short form that people and coding agents both read. When this guide and an ADR disagree, the ADR wins and this guide needs a fix.

## Before you start

1. Read [CLAUDE.md](CLAUDE.md), then the `CLAUDE.md` in each area you touch: `internal/`, `console/` and `python/`.
2. Read the ADRs for that area. The index is [docs/adrs/README.md](docs/adrs/README.md).
3. Activate mise in your shell, as the [README](README.md#getting-started) shows. Then run `mise install`, `lefthook install` and `gh extension install github/gh-stack`. The Claude hooks need `jq`, which mise provides.
4. Open the repo in Claude Code. The skills, agents and hooks in `.claude/` load on their own. Plane's MCP server needs `PLANE_API_KEY` and `PLANE_WORKSPACE_SLUG` in your shell. Agents use it to keep Auro's tickets current: the skills run `/ticket-sync`, which creates the Plan, Amend, Tests and Build sub-tickets and moves each to the state GitHub shows (ADR-034). Agents only create tickets, move them forward, set a priority, dates or an estimate when you ask, add them to sprints and modules, and add assignees, labels, internal comments and links. They can't delete, archive, cancel or rename a ticket, edit its description or parent, take one out of a sprint or module, remove or mention anyone, or change the project's setup, such as its sprints, modules and labels, and `.claude/hooks/guard-plane.sh` enforces that. Changes are made with your API key, so they're yours, and agents write only text built from the plan, branch names and PR links.

## The rules that always hold

- **You own every line.** Agents may draft, refactor, explain and suggest. If you can't explain a line, it doesn't merge.
- **Agents never merge.** A person merges on GitHub, and nothing deploys automatically.
- **No real data.** Real client data, secrets and personal information never go into prompts, code, fixtures or logs. Demo data is the fictional Northwind Housing Agency.
- **`docs/pack/` is never edited.** A change to the pack is recorded in an ADR that names what it overrides.
- **Vendors stay in adapters.** Core packages import no vendor SDK, and rules never name a vendor.
- **The decision log stores metadata, not content.** Never log a prompt, a payload or personal information.
- **Generated files are never edited by hand.** Change the source, then run `make generate`.
- **Locked tests are never edited.** If one can't pass, that's a deviation.

## Tiers

Every ticket has a tier, set on the Plane ticket and repeated on the first line of its `proposal.md`. When in doubt, go up a tier.

| Tier | Scope | Process |
|---|---|---|
| T0 | Typos, copy, small config. Reversible. A change to anything a locked scenario spells out isn't T0. On `develop`, go up a tier and add a delta for the scenario. In a plan in flight, agree it with that plan's owner first | No plan. One PR into `develop`, CI gates and one reviewer |
| T1 | Bounded change, with no contract, schema or request-path change | One-screen plan, approved asynchronously by a plan reviewer |
| T2 | Anything on the request path, or any change to a contract or schema | Full plan, reviewed against the checklist by the tech lead, or by another plan reviewer when the tech lead opened the plan PR, with locked tests |

## Branches

Names are `<ticket>/<dev>/<Description>`. The ticket is the Plane ID, the developer is a lower-case first name, and each word in the description starts with a capital, with hyphens only between segments. Kebab, camel and snake case are not allowed. `make check-branch` checks it, and so does the pre-push hook.

```
AURO-42/kishon/Approvals
AURO-42/kishon/Approvals-Plan
AURO-42/kishon/Approvals-API
```

`develop` is the default branch and only changes through pull requests. Frozen `release-X.Y.Z` and `hotfix-X.Y.Z` branches are created by the tech lead and are the only ones deployed beyond DAE (ADR-003).

## How a change moves

A T0 change is one PR into `develop` with no plan. Everything else follows this path (ADR-007):

1. **Plan.** Run `/plan-draft <ticket>`. It creates a feature branch from `develop` and a `-Plan` branch from it, then drafts the plan as an OpenSpec change in `openspec/changes/<ticket>-<slug>/` with a proposal, design, specs, tasks and an empty deviations log. Interfaces are a TypeSpec or `.proto` diff, never prose, and "I'm not sure about" is required.
2. **Plan review.** Run `/plan-review`, then open the plan PR into the feature branch, not `develop`. Plans go to a plan reviewer, an account in the `PLAN_REVIEWERS` repository variable. T2 plans go to the tech lead, or to another plan reviewer when the tech lead opened the plan PR. Reviews have a 30-minute timebox, and longer debates move to a call.
3. **Locked tests, T2 only.** Once the plan merges, the plan's reviewer runs `/tests-from-plan`. The tests are the first commit on the feature branch, and neither you nor your agent touches them.
4. **Implement.** Run `/start-feature <change>`, merge `develop` into the feature branch, and keep doing that daily. Under 600 changed lines, commit directly on the feature branch. Larger work uses stacked sub PRs with `gh stack`, foundations first, each under 600 changed lines excluding generated files and lockfiles. Shared schema and API contracts land on `develop` first under their own ticket.
5. **Self-review.** Run `/self-review` before every PR. It checks the branch name, the gates, plan fidelity and the area rules, and drafts the PR body.
6. **Final PR.** Open the final PR from the feature branch into `develop`. It squash-merges, so a ticket's plan and code are one commit, and it archives the change into `openspec/specs/`.

A feature branch holds one ticket and lasts days, not weeks. Each engineer has one plan in implementation and at most two approved plans queued.

### When the work differs from the plan

| Severity | Meaning | What happens |
|---|---|---|
| Low | An internal detail differs | Log it in `deviations.md` |
| Medium | Behaviour differs, within the plan's intent | Log it, and the reviewer confirms it on the PR |
| High | It hits the stop-and-amend list | Stop, amend the plan by a `-Plan` PR, and continue after approval |

Stop and amend on any of these: a new dependency, a schema or public interface change that isn't in the plan, a change to auth or personal-information handling that isn't in the plan, a change that deletes data, or work beyond the plan's scope.

## Commits and pull requests

- Commit messages follow Conventional Commits: `feat(console): add approvals inbox`. Types are `feat`, `fix`, `docs`, `test`, `refactor`, `chore` and `ci`.
- PR titles use the same format with the Plane ticket as the scope: `feat(AURO-42): add approvals inbox`. The squash merge makes the title the commit message, and `scripts/check-pr-title.sh` checks it.
- Fill in the [PR template](.github/pull_request_template.md): the ticket, tier and plan link, what the agent did, what you did, what you checked, and any deviations.

## Checks

Local checks and CI run the same scripts, so what passes on your laptop passes in CI. No gate uses AI.

lefthook runs `gofmt`, `ruff format` and `biome format` on staged files before each commit, and checks the name of each branch you push. Run `make check` yourself before a PR.

CI runs on every PR and works out its kind from the base and head branches (ADR-008). A **plan** PR comes from a `-Plan` branch into a feature branch, and a **sub** PR is any other PR into a feature branch. A **final** PR goes into `develop` from a branch whose ticket has a change folder, and a **T0** PR goes into `develop` from a branch whose ticket has none. A job that doesn't apply shows as skipped.

| Job | What it checks | Runs on |
|---|---|---|
| `changes`, `kind` | Which paths changed, and the PR's kind | Every PR |
| `pr-title` | The title; bot branches are exempt | Every PR, and again when the title is edited |
| `repo` | The branch name, the workflow lint and the 600-line cap | Every PR. The cap applies to sub PRs, and to final or T0 PRs with nothing merged into their branch |
| `go`, `python`, `console` | `make check-go`, `make check-python`, `make check-console` | Any PR that changes their paths or the tooling |
| `generated` | `make check-breaking`, so the `.proto` only grows against `develop`, then `make check-generated` | Any PR that changes its paths or the tooling |
| `deploy` | `make check-deploy`: the two Coolify files in step (`scripts/check-coolify-files.sh`), then `tofu fmt` and `tofu validate` on each module under `deploy/tofu`, then `trivy config` | Any PR that changes `deploy/` or the tooling |
| `secret-scan` | Secrets anywhere in the tree | Every PR |
| `images` | `make images`, never pushed. On PRs into `develop`, also an SBOM per image in the run's `sbom-<sha12>` artifact and a scan that fails on a fixed CRITICAL | Any PR that changes a Dockerfile or the tooling, and every final and T0 PR |
| `plan` | The plan is on the base branch; a plan PR also has to validate | Plan, sub and final PRs |
| `approvals` | Every PR merged into the feature branch, the plan PR included, was approved by someone other than its author, a plan reviewer approved each plan, and the tech lead approved any T2 plan PR someone else opened | Final PRs |
| `dependencies` | No CRITICAL vulnerability in `go.mod`, `uv.lock` or `yarn.lock` | Final and T0 PRs |
| `migrations` | New migrations sort after the newest on `develop` | Final and T0 PRs |
| `locked-tests` | `tests.lock` matches and the acceptance suites pass | T2 final PRs |

The org's GitHub plan offers no branch protection on a private repository, so a red check doesn't stop the merge button yet. The rule below still applies.

## Reviews

- A merge needs all gates green and one approval from someone who isn't the author. CODEOWNERS requires the tech lead on request-path code, contracts, ADRs, locked tests and repo controls.
- The standard is [docs/REVIEWING.md](docs/REVIEWING.md). Read it before your first review. `/review-pr <number>` prepares a draft to that standard, and nothing reaches GitHub until you say so.
- On a final PR for planned work, the reviewer runs the fidelity and adversarial agents through `/review-pr`, on their own Claude Code, and states the commit they ran at. Agents don't run on sub PRs or in CI (ADR-008).
- Findings are labelled Blocker, Should fix, Housekeeping, Follow-up or Question. Blockers and should-fix items need evidence: a reproduction or a traced path.
- Write to the author as a colleague and explain why. Many of us are new to this stack, and a review is how we learn it.

## Writing an ADR

Write one when a decision changes the architecture, the stack, the process or something the received pack decided. The format is in [ADR-000](docs/adrs/adr-000-record-architecture-decisions.md): `adr-NNN-kebab-case-title.md`, with Status, Date, Context, Decision, Overrides when needed, Rationale, Consequences and Alternatives Considered. A number is taken when its PR opens and is never reused. An ADR that changes the pack has an Overrides section naming the section or ticket, and the pack itself stays as received. Add the ADR to the index, and keep it short. Skills restate ADRs, so changing one may mean changing a skill.

## Docs, diagrams and secrets

- Keep docs short. Diagrams are hand-built SVGs, never Mermaid.
- A new rule or trap goes into a `CLAUDE.md` file or an ADR. A new required env var goes into `deploy/.env.example`.
- No secret goes in the repository, and `.env` files are ignored. Credentials people share live in Type B's Vaultwarden. CI reads GitHub secrets, DAE and UAT read Coolify, and client installs read the client's Key Vault.
