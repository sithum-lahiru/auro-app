Tier: T1

# AURO-69: CI flows

Plane: AURO-69, "CI flows", a sub-item of AURO-2 "Create repos with CI templates". It depends on AURO-68, which lays down the code, the Makefile and a bootstrap workflow.

## Problem

ADR-003, ADR-007 and ADR-008 describe gates that nothing runs. The repository has the scripts for four of them, `check-branch.sh`, `check-pr-title.sh`, `check-pr-size.sh` and `check-locked-tests.sh`, and no workflow calls any of them. AURO-68 adds a bootstrap `ci.yml` that runs the first three and `make check` the same way on every PR. The gate table in ADR-008 tells PR kinds apart, and nothing in the repository does: a sub PR into a feature branch, a plan PR, a final PR into `develop` and a T0 change all get identical checks, so the 600-line cap would fail every plan PR, the has-a-plan and approvals gates do not exist, and nothing scans dependencies, images or committed secrets. AURO-2's acceptance criteria, lint and unit tests, an SBOM from Syft and a Trivy scan in CI, cannot be shown.

Two of the existing pieces are also wrong. `check-locked-tests.sh` reads only the active change folder (`scripts/check-locked-tests.sh:8-13`) and exits 0 when the lock is missing, but a final PR has already archived its change to `openspec/changes/archive/`, so the T2 lock is never checked where it matters. `.github/CODEOWNERS:16` and `.claude/settings.json:42` share the blind spot, because their `*` does not cross a `/`; `.claude/hooks/guard-edit.sh:21` blocks the archive path only because a shell `case` pattern happens to, and nothing tests that. And `check-pr-title.sh` has no bot exemption, so Dependabot's first PR fails it.

Who has it: every engineer opening a PR from this week, the reviewers who are the only enforcement until CI is, and the tech lead whose T2 lock is unguarded. Why now: AURO-67's sub PRs open this sprint and are the first stack the gates should see, Dependabot starts opening PRs as soon as AURO-68 lands, and the demo on 1 December 2026 needs images that have been scanned.

Tier T1: workflows and shell scripts only. No contract, schema or request-path code changes, and nothing in this change runs anywhere but on pull requests.

## Non-goals

- `deploy.yml`, image pushes, registry credentials and Coolify. AURO-70.
- A policy gate in CI, `auro test-policy` on policy repositories. D-005.
- Running any agent in CI. ADR-008 keeps the fidelity and adversarial agents in people's own Claude Code, and CI holds no Anthropic key.
- cosign signing. Deferred until the registry is confirmed (ADR-006).
- Coverage on changed lines and mutation testing. Sprint 2 and later (ADR-007).
- The `backport` workflow. The title exemption leaves room for its branch prefix, and that is all.
- GitHub rulesets and branch protection. The org's plan does not offer them on a private repository, so this change makes every gate visible and blocking waits for the upgrade.
- `make e2e` in CI. The runner lacks Playwright's system libraries, so it stays local.
- Changing what `make check` does. AURO-68 owns the Makefile, and CI calls its targets.

## Blast radius

| Kind | Touched |
|---|---|
| Workflows | `.github/workflows/ci.yml`, restructured from AURO-68's bootstrap into the jobs in design.md. New: `.github/workflows/pr-title.yml` |
| New scripts | `scripts/ci/pr-kind.sh`, `scripts/ci/change-for-branch.sh`, `scripts/ci/plan-tier.sh`, `scripts/ci/check-has-plan.sh`, `scripts/ci/check-approvals.sh`, `scripts/check-migration-order.sh` |
| Changed scripts | `scripts/check-pr-title.sh` gains a head-branch argument for the bot exemption. `scripts/check-locked-tests.sh` finds the lock under `archive/` too and fails a T2 change that has none |
| Repo controls | The archive pattern for `tests.lock` in `.github/CODEOWNERS` and `.claude/settings.json`, made explicit in `.claude/hooks/guard-edit.sh`, with a case in `.claude/hooks/test-hooks.sh` |
| Make | `make/images.mk` gains an `IMAGE_TAG` variable defaulting to `dev`, so CI can tag `:ci-<sha12>`. No other Makefile change |
| Toolchain | `.mise.toml` adds syft, trivy, actionlint and gh at exact versions. New: `trivy-secret.yaml` allowlist at the repo root |
| Docs | The "Checks" table in `CONTRIBUTING.md`, and the README where it names CI |
| Repo settings | `squash_merge_commit_title` from `COMMIT_OR_PR_TITLE` to `PR_TITLE`, and a `TECH_LEAD` repository variable, both by hand |
| Modules, tables, endpoints, jobs, flags | None. No Go, Python or console code changes |

Clashes: this change starts from the bootstrap `ci.yml` that AURO-68 writes in its first group and calls the `check-go`, `check-python`, `check-console` and `check-generated` targets its design splits out of `check` for this purpose, so C1 waits for AURO-68's final PR to reach `develop` and begins by merging `develop` into `AURO-69/mthahzan/CIFlows`. The plan PR is docs only and can be reviewed while AURO-68 is implemented. AURO-67 (plan PR open) creates `internal/db/migrations/`, which the `migrations` job reads; the job passes while the folder does not exist. A-005 touches `deploy/compose/` only. `scripts/active-plans.sh` lists AURO-67 and AURO-68.
