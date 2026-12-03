# ci-gates Specification

## Purpose
What CI checks on every pull request (AURO-69, ADR-003, ADR-006, ADR-007, ADR-008): each PR is classified as plan, sub, final or T0, and its gates follow from that kind and the paths it changed. The gates are shell scripts that people can run themselves, none uses AI, and no check can block a merge until the org's GitHub plan allows branch protection.

## Requirements

### Requirement: Pull requests are told apart by kind

CI SHALL classify every pull request as `plan`, `sub`, `final` or `t0` from its base branch, its head branch and the change folders on the checkout, and every other gate SHALL key off that kind.

#### Scenario: a plan PR

- **WHEN** `scripts/ci/pr-kind.sh AURO-42/kishon/Approvals AURO-42/kishon/Approvals-Plan` runs
- **THEN** it prints `plan`

#### Scenario: a sub PR

- **WHEN** `scripts/ci/pr-kind.sh AURO-42/kishon/Approvals AURO-42/kishon/Approvals-API` runs
- **THEN** it prints `sub`

#### Scenario: a final PR

- **WHEN** `scripts/ci/pr-kind.sh develop AURO-42/kishon/Approvals` runs on a checkout holding `openspec/changes/auro-42-approvals/` or `openspec/changes/archive/2026-11-30-auro-42-approvals/`
- **THEN** it prints `final`, and `scripts/ci/change-for-branch.sh AURO-42/kishon/Approvals` prints that folder

#### Scenario: a T0 PR

- **WHEN** `scripts/ci/pr-kind.sh develop AURO-43/kishon/FixTypo` runs on a checkout with no change folder for `auro-43`
- **THEN** it prints `t0`

#### Scenario: a skipped gate still reports

- **WHEN** a gate does not apply to the PR's kind or changed paths
- **THEN** its job appears on the PR's checks as `skipped`, not absent

#### Scenario: a new push cancels the old run

- **WHEN** a second commit is pushed to an open PR while its run is in progress
- **THEN** the first run is cancelled and only the second completes

### Requirement: Language checks run only for what changed

The `go`, `python`, `console`, `generated` and `deploy` jobs SHALL run when their paths changed or when tooling changed, and SHALL be skipped otherwise. The `deploy` job's paths are `deploy/**`, and it runs `make check-deploy`.

#### Scenario: a Python-only PR

- **WHEN** a PR changes files under `python/**` only, other than `python/uv.lock` and the generated models
- **THEN** `python` runs and `go`, `console`, `generated` and `deploy` are skipped

#### Scenario: a compose-only PR

- **WHEN** a PR changes `deploy/compose/coolify.yaml` and nothing else
- **THEN** `deploy` runs `make check-deploy`, and `go`, `python`, `console` and `generated` are skipped

#### Scenario: a tooling change runs everything

- **WHEN** a PR changes a file under `scripts/**`, `.github/**` or `make/**`, or `.mise.toml` or `Makefile`
- **THEN** `go`, `python`, `console`, `generated` and `deploy` all run

#### Scenario: Docker is proven

- **WHEN** the `go` or `deploy` job runs
- **THEN** `docker info` succeeds before its `make` target

### Requirement: Branch name, size cap and workflow lint

The `repo` job SHALL check the head branch name on every PR, apply the 600-line cap to sub PRs and to final or T0 PRs that had no sub PRs, skip the cap on plan PRs, and lint the workflow files.

#### Scenario: a bad branch name

- **WHEN** a draft PR opens from a branch named `wrong-name`
- **THEN** `repo` fails on `check-branch.sh`

#### Scenario: a sub PR over the cap

- **WHEN** a sub PR into a feature branch changes more than 600 lines, excluding generated files and lockfiles
- **THEN** `repo` fails on `check-pr-size.sh`

#### Scenario: a plan PR is exempt

- **WHEN** a `-Plan` branch opens a PR into its feature branch with 7,000 changed lines
- **THEN** the size step is skipped and `repo` passes

#### Scenario: a final PR after sub PRs

- **WHEN** a PR into `develop` opens from a feature branch that has at least one merged PR into it
- **THEN** the size step is skipped

#### Scenario: a final PR with no sub PRs

- **WHEN** a PR into `develop` opens from a feature branch with no merged PR into it and more than 600 changed lines
- **THEN** `repo` fails on `check-pr-size.sh`

#### Scenario: workflow lint

- **WHEN** a workflow file has an invalid expression or an unknown key
- **THEN** `repo` fails on `actionlint`

#### Scenario: every action is pinned

- **WHEN** `grep -h 'uses:' .github/workflows/*.yml` runs
- **THEN** every reference ends in `@` followed by a 40-character commit SHA

### Requirement: PR titles follow ADR-003, bots excepted

`pr-title.yml` SHALL check every PR title with `scripts/check-pr-title.sh`, rerun on a title edit, and exempt the bot heads that `scripts/check-branch.sh` already exempts.

#### Scenario: a conventional title

- **WHEN** `scripts/check-pr-title.sh "feat(AURO-42): add approvals inbox"` runs
- **THEN** it exits 0

#### Scenario: a bot title

- **WHEN** `scripts/check-pr-title.sh "chore(deps): bump x" dependabot/github_actions/x` runs
- **THEN** it exits 0

#### Scenario: the same title from a person

- **WHEN** `scripts/check-pr-title.sh "chore(deps): bump x"` runs with no head argument, or with `AURO-42/kishon/Deps`
- **THEN** it exits 1

#### Scenario: a title edit re-checks

- **WHEN** a PR's title is edited
- **THEN** `pr-title` runs again and `ci.yml` does not

### Requirement: Secrets never reach a branch unnoticed

The `secret-scan` job SHALL run on every PR kind and fail on a secret-shaped string anywhere in the tree, including Markdown, test paths and example files.

#### Scenario: a key-shaped string

- **WHEN** a PR adds a file containing `AKIA` followed by sixteen uppercase alphanumerics
- **THEN** `secret-scan` fails, whether the PR is `plan`, `sub`, `final` or `t0`

#### Scenario: the placeholders pass

- **WHEN** a PR changes only `deploy/.env.example` placeholders or the Keycloak realm file's dev client secret
- **THEN** `secret-scan` passes, because the placeholders trip no rule and the realm reads its client secret from the environment, so `trivy-secret.yaml` allows nothing

### Requirement: Planned work has a plan

The `plan` job SHALL fail a sub PR whose base branch holds no change folder for its ticket, SHALL pass a final PR whose change is active or archived, and SHALL validate a plan PR's change.

#### Scenario: a sub PR without a plan

- **WHEN** a sub PR targets a feature branch whose tip has no `openspec/changes/<ticket>-*/proposal.md`
- **THEN** `plan` fails

#### Scenario: a sub PR with a plan

- **WHEN** the base branch's tip holds `openspec/changes/<ticket>-*/proposal.md`
- **THEN** `plan` passes

#### Scenario: a final PR that archived its change

- **WHEN** a final PR's head holds the change under `openspec/changes/archive/<date>-<ticket>-*/`
- **THEN** `plan` passes

#### Scenario: a plan PR is validated

- **WHEN** a `-Plan` PR opens
- **THEN** `plan` runs `openspec validate <change>` and fails unless it passes and line 1 of `proposal.md` is exactly `Tier: T1` or `Tier: T2`

#### Scenario: T0 needs no plan

- **WHEN** the kind is `t0`
- **THEN** `plan` is skipped

### Requirement: Images are built, inventoried and scanned

The `images` job SHALL build every image without pushing it, SHALL upload an SPDX SBOM per image on PRs into `develop`, SHALL fail on a fixed CRITICAL vulnerability there, and SHALL remove its images afterwards.

#### Scenario: an SBOM per image

- **WHEN** a PR into `develop` runs
- **THEN** the run's Artifacts hold `sbom-<sha12>` with `auro-<svc>.spdx.json` for the seven shipped images, `auro-keycloak`, `auro-agentgateway` and `auro-case-system`, each with a non-empty `packages` list, kept for 30 days

#### Scenario: a CRITICAL in an image

- **WHEN** a draft PR into `develop` moves `python/connect/Dockerfile` to a 2023 `python:3.11-slim` digest
- **THEN** `images` builds the image locally, Trivy exits 1 on a fixed CRITICAL, nothing is pushed, and the `always()` step removes that run's `:ci-*` images

#### Scenario: HIGH findings are visible

- **WHEN** Trivy finds HIGH vulnerabilities and no fixed CRITICAL
- **THEN** `images` passes and the HIGH findings appear in the step summary

#### Scenario: a sub PR touching a Dockerfile

- **WHEN** a sub PR changes a `Dockerfile`
- **THEN** `images` builds the images and neither Syft nor Trivy runs

#### Scenario: a change to the gateway's config

- **WHEN** a PR changes only `config/agentgateway/config.yaml`
- **THEN** `images` runs, because that file is baked into `auro-agentgateway`

#### Scenario: a change to the case system's code

- **WHEN** a PR changes only a file under `demo/northwind/case-system/`
- **THEN** `images` runs, because that code is built into `auro-case-system`

### Requirement: Dependencies are scanned before develop

The `dependencies` job SHALL run on PRs into `develop` only and fail on a CRITICAL vulnerability in a locked dependency.

#### Scenario: a CRITICAL dependency

- **WHEN** a PR into `develop` has `go.mod`, `uv.lock` or `yarn.lock` naming a version with a CRITICAL vulnerability in Trivy's database
- **THEN** `dependencies` fails

#### Scenario: sub PRs are not scanned

- **WHEN** the kind is `sub` or `plan`
- **THEN** `dependencies` is skipped

### Requirement: Migrations sort after develop

The `migrations` job SHALL fail a PR into `develop` that adds a migration older than the newest one on `develop`, and SHALL pass while no migrations exist.

#### Scenario: an old migration

- **WHEN** a PR into `develop` adds `internal/db/migrations/20200101000000_old.sql`
- **THEN** `migrations` fails, naming the file and the newest migration on `develop`

#### Scenario: no migrations yet

- **WHEN** `internal/db/migrations/` exists neither on the head nor on `develop`
- **THEN** `migrations` passes

#### Scenario: sub PRs are not checked

- **WHEN** the kind is `sub` or `plan`
- **THEN** `migrations` is skipped

### Requirement: Locked tests are checked where the change lives

`scripts/check-locked-tests.sh` SHALL find `tests.lock` in the active change folder or under `archive/`, SHALL fail a T2 change that has none, SHALL fail when the change's acceptance folder tracks a file the lock doesn't list, and the `locked-tests` job SHALL run only that change's acceptance suites on its T2 final PR.

#### Scenario: an archived lock

- **WHEN** `scripts/check-locked-tests.sh auro-99-probe` runs with `tests.lock` under `openspec/changes/archive/2026-11-30-auro-99-probe/` and a proposal whose line 1 is `Tier: T2`
- **THEN** it exits 0

#### Scenario: a changed locked test

- **WHEN** one byte of a locked file changes and the script runs again
- **THEN** it exits 1, saying a locked test changed

#### Scenario: a file the lock doesn't list

- **WHEN** `tests/acceptance/auro-99-probe/` holds a committed `zz_test.go` that `tests.lock` doesn't list, and the script runs
- **THEN** it exits 1, naming `zz_test.go`

#### Scenario: an untracked file

- **WHEN** the only file in `tests/acceptance/auro-99-probe/` that the lock doesn't list is untracked, such as `__pycache__/` from a local `pytest` run
- **THEN** it exits 0

#### Scenario: a T2 change without a lock

- **WHEN** the lock is removed and the proposal says `Tier: T2`
- **THEN** it exits 1 with `T2 change without locked tests`

#### Scenario: a T1 change without a lock

- **WHEN** the proposal says `Tier: T1` and no lock exists
- **THEN** it exits 0

#### Scenario: the suites run on T2 final PRs

- **WHEN** a final PR's change is T2, and its folder is `openspec/changes/archive/2026-11-30-auro-99-probe`
- **THEN** `locked-tests` runs the script with `auro-99-probe`, then `go test -tags acceptance ./tests/acceptance/auro-99-probe/...` and `pytest -m acceptance` over `tests/acceptance/auro-99-probe/` through the uv workspace

#### Scenario: other changes' suites don't run

- **WHEN** `tests/acceptance/` also holds an earlier change's suite, and the final PR's own change has no folder there
- **THEN** neither the Go step nor the Python step runs a test, and both pass

#### Scenario: a change with tests in one language

- **WHEN** the change's folder holds `*_test.go` files and no `*.py` file, or the other way round
- **THEN** the step for the missing language runs nothing and passes

#### Scenario: T1 final PRs skip the suites

- **WHEN** a final PR's change is T1
- **THEN** `locked-tests` is skipped

#### Scenario: the archive is guarded too

- **WHEN** an edit targets `openspec/changes/archive/<date>-<change>/tests.lock` through Claude Code
- **THEN** `guard-edit.sh` blocks it, `settings.json` denies it, and CODEOWNERS names @mthahzan for it, as a case in `.claude/hooks/test-hooks.sh` shows

### Requirement: Every PR behind a final PR was approved

The `approvals` job SHALL fail a final PR while any merged PR into its feature branch, the `-Plan` PR included, lacks an `APPROVED` review from someone other than its author. Every merged `-Plan` PR SHALL also have an `APPROVED` review from an account in the `PLAN_REVIEWERS` repository variable other than its author. For a T2 change, every `-Plan` PR opened by an account other than the tech lead SHALL also have an `APPROVED` review from the tech lead, and the job SHALL fail when the tech lead's account isn't in `PLAN_REVIEWERS`.

#### Scenario: an unapproved sub PR

- **WHEN** a final PR opens and one merged PR into its feature branch has no `APPROVED` review from someone other than its author
- **THEN** `approvals` fails, naming that PR

#### Scenario: approved afterwards

- **WHEN** that PR receives an `APPROVED` review that meets its rules and the final PR's checks rerun
- **THEN** `approvals` passes

#### Scenario: a plan needs a plan reviewer

- **WHEN** a merged `-Plan` PR has no `APPROVED` review from an account in the `PLAN_REVIEWERS` repository variable other than its author
- **THEN** `approvals` fails, naming that PR

#### Scenario: no plan reviewers set

- **WHEN** the `PLAN_REVIEWERS` repository variable is empty or unset
- **THEN** `approvals` fails, saying the variable isn't set

#### Scenario: the tech lead isn't on the list

- **WHEN** the change is T2 and the account in the `TECH_LEAD` repository variable isn't in `PLAN_REVIEWERS`
- **THEN** `approvals` fails, with a message naming both variables

#### Scenario: a T2 plan needs the tech lead

- **WHEN** the change is T2 and a `-Plan` PR opened by an account other than the one in the `TECH_LEAD` repository variable has no `APPROVED` review from the `TECH_LEAD` account
- **THEN** `approvals` fails, naming that PR

#### Scenario: a T2 plan the tech lead wrote

- **WHEN** the change is T2, the `TECH_LEAD` account opened a `-Plan` PR, that PR has an `APPROVED` review from another account in `PLAN_REVIEWERS`, and every other merged PR into the feature branch meets its rules
- **THEN** `approvals` passes

#### Scenario: a pass names each plan's reviewers

- **WHEN** `approvals` passes
- **THEN** its log names each `-Plan` PR with the accounts in `PLAN_REVIEWERS` that approved it

### Requirement: The gate table is complete

Every row of the gate table in ADR-008 SHALL map to a job in `ci.yml` or `pr-title.yml`, and `CONTRIBUTING.md` SHALL name each with the PR kind it runs on.

#### Scenario: every ADR-008 row has a job

- **WHEN** this change's final PR opens
- **THEN** each row of the gate table in ADR-008 maps to a job that ran or was skipped by kind, and the "Checks" table in `CONTRIBUTING.md` lists each one
