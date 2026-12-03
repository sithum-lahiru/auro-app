# Auro

Auro is a control plane for AI, deployed in each client's own cloud. It governs the AI a client already uses and the agents they build under one set of rules, and it produces evidence an auditor accepts. There are three ways in and one decision engine: vendor live hooks, the Auro gateway, and compliance APIs. Auro has no chat of its own.

The ADRs in [docs/adrs/](docs/adrs/README.md) are the record of what was decided and why. Read the ones that touch your change. The received pack in `docs/pack/` is read-only, and ADRs override it.

## Repo map

| Path | Holds |
|---|---|
| `cmd/` | Go binaries: `authorizer`, `registry` (with approvals and the console), `hooks`, `auro` |
| `internal/` | Shared Go packages, including `policy`, `identity`, `decisionlog` and `jobs` |
| `proto/` | The Authorizer's decision contract |
| `python/` | `connect`, `evidence`, `redact`, `teams-bot`, and `intake-agent`, a demo client |
| `console/` | Vite React app, embedded in the registry binary |
| `api/` | TypeSpec, plus generated OpenAPI and JSON Schema |
| `openspec/` | Current specs and active plans |
| `config/`, `deploy/`, `packs/`, `demo/northwind/` | Adopted component config, packaging, policy packs, the fictional demo client |
| `scripts/`, `tests/acceptance/` | Checks shared by CI, git hooks and skills, and locked acceptance tests |
| `third_party/` | Vendor contracts, copied verbatim and generated, never linted |

## Commands

| Command | Use it for |
|---|---|
| `make up` | Start the local stack |
| `make check` | Lint, types and unit tests, the same as a sub PR's CI |
| `make check-branch` | Check the branch name |
| `make fmt` | Format every language |
| `make generate` | Regenerate everything from TypeSpec and `.proto` |
| `make images` | Build the seven images locally, never pushed |
| `make down` | Stop the local stack, Langfuse included; `VOLUMES=1` also drops the database, the models and Langfuse's traces |
| `make e2e` | Playwright smoke tests against the Vite dev server, local only |
| `make db-migrate` | Run pending migrations against the local database |
| `make db-reset` | Rebuild the local database from migrations and seed data |
| `make migration-renumber` | Move this branch's migrations to the current time |

Use these rather than ad hoc commands. CI and the skills run the same targets.

## Hard rules

- **You own every line.** Agents may draft, refactor, explain and suggest. Generating a whole module and skimming it is not acceptable. If you can't explain a line, it doesn't merge.
- **Agents never merge.**
- **No real data.** Real client data, secrets and personal information never go into prompts, code, fixtures or logs. Demo data is the fictional Northwind Housing Agency.
- **`docs/pack/` is never edited.** Changes to the pack are recorded in an ADR.
- **Vendors stay in adapters.** Core packages import no vendor SDK, and rules never name a vendor (ADR-009).
- **The decision log stores metadata, not content** (ADR-022). Never log a prompt, a payload or personal information.
- **Generated files are never edited by hand.** Change the source, then run `make generate`.
- **Locked tests are never edited.** If one can't pass, that's a deviation (ADR-008).

## How work moves

Every ticket has a tier, set on the Plane ticket. When in doubt, go up a tier.

| Tier | Scope | Process |
|---|---|---|
| T0 | Typos, copy, small config. A change to anything a locked scenario spells out isn't T0. On `develop`, go up a tier and add a delta for the scenario. In a plan in flight, agree it with that plan's owner first | No plan, one reviewer |
| T1 | Bounded change, no contract, schema or request-path change | One-screen plan, approved asynchronously |
| T2 | Anything on the request path, or any change to a contract or schema | Full plan, reviewed by the tech lead, or another plan reviewer when the tech lead opened the plan PR, with locked tests |

The usual path is `/plan-draft`, `/plan-review`, a plan PR into the feature branch, `/start-feature`, then `/self-review` before each PR. For T2, the plan's reviewer runs `/tests-from-plan` before any code. Reviewers use `/review-pr`, which also runs the fidelity and adversarial agents on final PRs. All agent work runs in people's own Claude Code, never in CI.

Agents keep Plane current as the work moves. `/ticket-sync` creates a T1 or T2 ticket's Plan, Amend, Tests and Build sub-tickets and moves each to the state GitHub shows, and the skills above run it at each step (ADR-034).

Stop and amend the plan by plan PR if you hit any of these: a new dependency, a schema or public interface change that isn't in the plan, a change to auth or personal-information handling that isn't in the plan, a change that deletes data, or work beyond the plan's scope. Log other differences in the change's `deviations.md`.

## Branches and PRs

Branch names are `<ticket>/<dev>/<Description>`. The ticket is the Plane ID, the developer is a lower-case first name, and each word in the description starts with a capital, with hyphens only between segments. Kebab, camel and snake case are not allowed.

```
AURO-42/kishon/Approvals
AURO-42/kishon/Approvals-API
AURO-42/kishon/Approvals-Plan
```

- `develop` is the default branch. PR titles follow Conventional Commits with the ticket ID as the scope, such as `feat(AURO-42): add approvals inbox`, because the squash merge makes the title the commit message.
- Commit messages follow Conventional Commits, such as `feat(console): add approvals inbox`. Use `feat`, `fix`, `docs`, `test`, `refactor`, `chore` or `ci`.
- T0 changes have no plan, and go straight to `develop` in one PR.
- Planned work starts on a feature branch from `develop`, and the plan merges into it first. Plans stay on feature branches until the work is done.
- Small work is committed directly on the feature branch. Large work uses stacked sub PRs into it, foundations first.
- A final PR takes the feature branch into `develop`. It squash-merges, so a ticket's plan and code are one commit, and it archives the change.
- A sub PR, or a final PR with no sub PRs, stays under 600 changed lines, excluding generated files and lockfiles.
- A feature branch holds one ticket and lasts days, not weeks. Merge `develop` into it daily.
- Shared schema and API contracts land on `develop` first, under their own ticket.
- Nothing deploys automatically.

See ADR-003, ADR-007 and ADR-008.

## Writing

Keep docs short. Diagrams are hand-built SVGs, never Mermaid.
