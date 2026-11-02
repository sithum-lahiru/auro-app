# Tasks: AURO-69 CI flows

Each group is one sub PR into `AURO-69/mthahzan/CIFlows`, under 600 changed lines. Before C1, AURO-68's final PR is on `develop` and `develop` is merged into the feature branch, so the bootstrap `ci.yml` and the `make check-*` targets are present. Every gate is proven on a throwaway draft PR that is closed, never merged, and linked from the sub PR.

## C1. Jobs (`-Jobs`, ~280 lines)

- [x] `scripts/ci/pr-kind.sh`, `scripts/ci/change-for-branch.sh` with the glob from `agent-input.sh:22-28`, `scripts/ci/plan-tier.sh`
- [x] `ci.yml` restructured: `changes` on `dorny/paths-filter` with the six filters; `kind` with outputs `kind`, `change`, `tier` and `had_sub_prs`; `repo`, `go`, `python`, `console`, `generated`; one concurrency group per ref; `permissions: contents: read, pull-requests: read`; `fetch-depth: 0`; `mise-action` with `cache: false`; every action by commit SHA
- [x] `repo`: branch name on every PR, size cap by kind, `actionlint`; actionlint and gh pinned in `.mise.toml`
- [x] `pr-title.yml` on `opened`, `edited`, `synchronize` and `reopened`; `check-pr-title.sh` gains the head-ref argument and the bot exemption
- [x] Prove: a python-only draft PR skips `go` and `console`; a draft PR from `wrong-name` fails `repo`; `check-pr-title.sh "chore(deps): bump x" dependabot/github_actions/x` exits 0 and exits 1 without the head

## C2. Security (`-Security`, ~220 lines)

- [x] syft and trivy in `.mise.toml` at exact versions
- [x] `secret-scan` job on every kind; `trivy-secret.yaml` allowlisting the `.env.example` placeholders and the Keycloak dev client secret by path and rule
- [x] `IMAGE_TAG ?= dev` in `make/images.mk`; `images` job: `make images IMAGE_TAG=ci-<sha12>`; on PRs into `develop`, an SBOM per image to artifact `sbom-<sha12>` for 30 days and `trivy image` with `--severity CRITICAL --ignore-unfixed`, HIGH findings to the step summary; `always()` cleanup of `:ci-*`
- [x] `dependencies` job on `final` and `t0` over `go.mod`, `uv.lock` and `yarn.lock`
- [x] Prove: an `AKIA` file fails `secret-scan` on a sub and on a final draft PR; a 2023 `python:3.11-slim` digest fails `images` with nothing pushed and the image removed; the SBOM artifact holds seven SPDX files with non-empty `packages`

## C3. Plan gates (`-PlanGates`, ~260 lines)

- [x] `scripts/ci/check-has-plan.sh` for `sub`, `final` and `plan`, running `openspec validate` and checking the tier line on `plan`
- [x] `scripts/ci/check-approvals.sh <head> <tier>` over `gh api`, covering the `-Plan` PR and the `TECH_LEAD` variable for T2
- [ ] `plan` and `approvals` jobs; the `TECH_LEAD` repository variable set to the tech lead's account (Thahsan, GitHub UI)
- [ ] Prove: a sub PR into a feature branch with no change folder fails `plan`; a final draft PR with an unapproved merged sub PR fails `approvals` and passes once approved

## C4. Develop gates (`-DevelopGates`, ~200 lines)

- [x] `scripts/check-migration-order.sh <base>` and the `migrations` job, passing while `internal/db/migrations/` is absent
- [x] `scripts/check-locked-tests.sh`: find the lock under `archive/*-<change>/` too; read the tier through `plan-tier.sh`; fail with `T2 change without locked tests`
- [x] `locked-tests` job on T2 final PRs: the script, `go test -tags acceptance ./tests/acceptance/...`, `uv run pytest -m acceptance`
- [x] The archive pattern beside the active one in `.github/CODEOWNERS:16` and `.claude/settings.json:42`, an explicit archive pattern in `.claude/hooks/guard-edit.sh:21`, which the shell `case` already matches, and a case in `.claude/hooks/test-hooks.sh`
- [x] Prove: `internal/db/migrations/20200101000000_old.sql` on a draft PR into `develop` fails `migrations`; `check-locked-tests.sh auro-99-probe` with a lock under `archive/2026-11-30-auro-99-probe/` passes, fails after a one-byte edit, and fails as `T2 change without locked tests` when the lock is removed

## C5. Close (~60 lines)

- [x] The "Checks" table in `CONTRIBUTING.md` lists every job and the PR kind it runs on; the README where it names CI
- [x] Repository setting `squash_merge_commit_title` to `PR_TITLE` (Thahsan, GitHub UI)
- [x] `/self-review`, then the final PR into `develop` archives this change and links the throwaway PR for every gate
