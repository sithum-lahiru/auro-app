# Design: AURO-69 CI flows

One workflow, `ci.yml`, runs on every pull request and decides which gates apply from where the PR is going and what it touches (ADR-008). A second, `pr-title.yml`, checks the title alone, because a title edit fires only the `edited` event and should not rerun everything. The gates are shell scripts under `scripts/`, so `/self-review` and lefthook run the same code CI does.

## Interfaces

No TypeSpec or `.proto` change. The contract of this change is the gate table below and the exit codes of the scripts, each of which prints one line on failure saying what to do.

```
scripts/ci/pr-kind.sh <base_ref> <head_ref>        prints plan | sub | final | t0
scripts/ci/change-for-branch.sh <branch>           prints the change folder for the branch's ticket, active or archived, or nothing
scripts/ci/plan-tier.sh <change-dir>               prints T1 | T2 from line 1 of proposal.md, exits 1 otherwise
scripts/ci/check-has-plan.sh <kind> <base> <head>
scripts/ci/check-approvals.sh <head_ref> <tier>
scripts/check-migration-order.sh <base_ref>
scripts/check-pr-title.sh "<title>" [head_ref]     the second argument is new: bot heads exit 0
scripts/check-locked-tests.sh <change-name>        now archive-aware and tier-aware
```

### PR kinds

`pr-kind.sh` prints `plan` when the head ends in `-Plan` and the base is not `develop`, `sub` when the base is not `develop`, `final` when the base is `develop` and `change-for-branch.sh` finds a folder for the head's ticket, active or archived, and `t0` otherwise. `change-for-branch.sh` lifts the ticket-to-folder glob from `.claude/skills/review-pr/scripts/agent-input.sh:22-28`, so the review skill and CI agree on which change a branch belongs to.

### Path filters

A `changes` job on `dorny/paths-filter` sets `go`, `python`, `console`, `generated`, `images` and `tooling` (`.github/**`, `scripts/**`, `.mise.toml`, `Makefile`, `make/**`), and `tooling` turns every filter on. One workflow with `if:` per job, rather than `paths:` per workflow, because a job skipped by `if:` reports `skipped` while a filtered-out workflow never reports, which breaks required checks once the org can require them.

### Jobs

`on: pull_request`, one concurrency group per ref with cancel-in-progress, `permissions: contents: read, pull-requests: read`, `runs-on: [self-hosted, Linux]`, checkout with `fetch-depth: 0`, `jdx/mise-action` with `cache: false`, every action pinned to a full commit SHA (ADR-006).

| Job | Runs when | Does |
|---|---|---|
| `changes`, `kind` | always | the filters; `pr-kind.sh`, `change-for-branch.sh`, `plan-tier.sh`; `had_sub_prs` from `gh pr list --base <head> --state merged` |
| `repo` | always | `check-branch.sh "$GITHUB_HEAD_REF"`; `check-pr-size.sh origin/$GITHUB_BASE_REF` on `sub`, and on `final` or `t0` without merged sub PRs, skipped on `plan`; `actionlint` |
| `go`, `python`, `console`, `generated` | their filter, or `tooling` | `docker info` then `make check-go`; `make check-python`; `make check-console`; `make check-generated` |
| `secret-scan` | always | `trivy fs --scanners secret --exit-code 1 .`, with `trivy-secret.yaml` allowlisting the Keycloak dev client secret and the `.env.example` placeholders |
| `plan` | `sub`, `final`, `plan` | `check-has-plan.sh`: sub, `proposal.md` for the ticket exists on the base branch; final, the folder is active or archived on the head; plan, `openspec validate <change>` passes and line 1 is `Tier: T1` or `Tier: T2` |
| `images` | `images` filter, or `final` or `t0` | `make images IMAGE_TAG=ci-<sha12>`, never pushed. On PRs into `develop` also `syft <image> -o spdx-json` per image, uploaded as artifact `sbom-<sha12>` for 30 days, then `trivy image --exit-code 1 --severity CRITICAL --ignore-unfixed`, with HIGH findings written to the step summary. An `always()` step removes every `:ci-*` image |
| `dependencies` | `final`, `t0` | `trivy fs --scanners vuln --severity CRITICAL --exit-code 1` over `go.mod`, `uv.lock` and `yarn.lock` |
| `migrations` | `final`, `t0` | `check-migration-order.sh origin/develop`: every new file under `internal/db/migrations/` sorts after the newest on `develop` |
| `locked-tests` | `final` and T2 | `check-locked-tests.sh <change>`, then `go test -tags acceptance ./tests/acceptance/...` and `uv run pytest -m acceptance` |
| `approvals` | `final` | `check-approvals.sh <head> <tier>` through `gh api`: every merged PR into the feature branch, the `-Plan` PR included, has an `APPROVED` review from someone other than its author; T2 also needs the account in the `TECH_LEAD` repository variable |

`pr-title.yml` runs on `opened`, `edited`, `synchronize` and `reopened`, passes the title and head ref through `env:` and runs `check-pr-title.sh "$PR_TITLE" "$HEAD_REF"`. The exemption covers the heads `scripts/check-branch.sh:10` already exempts, `dependabot/*` and `*/github-actions/*`, and leaves room for the backport prefix.

Runner facts this relies on: the hosts are persistent, so there is no `actions/cache` and the mise, Go, uv, Yarn and Trivy caches live on disk; Docker is confirmed only indirectly by Type B OS's service-container jobs, so `docker info` in the `go` job is the explicit proof; Playwright's libraries are missing, so `make e2e` stays local.

Calls the reviewer can veto: `--ignore-unfixed` on the image scan, so an unfixable CRITICAL in a base package does not block every PR into `develop` while the SBOM still records it; Syft and Trivy as mise binaries rather than pinned containers, so the Trivy database caches on the runner; plan PRs exempt from the 600-line cap, which ADR-007 already scopes to sub and final PRs.

## Data changes

None.

## Test strategy

No locked tests (T1). Each gate is proven on a throwaway draft PR that is closed and never merged, one per gate, with the run linked from the sub PR: a python-only PR for the filters; a sub PR into a feature branch with no change folder; a final PR with an unapproved merged sub PR, then approved; a migration dated 2020; a file holding `AKIA` plus sixteen uppercase alphanumerics; `python/connect/Dockerfile` on a 2023 `python:3.11-slim` digest, for a CRITICAL that ships nothing; the SBOM artifact opened from the run summary; a Dependabot-shaped head for the title exemption. The script changes also have local checks that `specs/` spell out, such as `check-locked-tests.sh auro-99-probe` with a lock under `archive/`. Human walkthrough: none beyond opening those PRs.

## Non-functional requirements

- **Performance.** N/A for the product. The workflow's own cost is bounded by the filters and the cancel-in-progress group.
- **Security.** Every action is pinned to a full commit SHA and every CI tool to an exact version (ADR-006). The workflow token has `contents: read` and `pull-requests: read` only. No secret enters the repository: the secret scan runs on every PR kind, and the only allowlisted values are the `.env.example` placeholders and the Keycloak dev client secret. Images built in CI are never pushed and are removed on every run. CI holds no Anthropic key (ADR-008).
- **Accessibility.** N/A.
- **Privacy.** N/A. Workflow logs carry file paths, exit codes and CVE ids, nothing from a client.

## Rollout and rollback

Each sub PR lands its jobs behind `if:` conditions and must be green on itself. Rollback is reverting the workflow file: a PR that restores the previous `ci.yml` puts every gate back where it was. Nothing outside the repository changes except the squash-title setting and the `TECH_LEAD` variable, each a click to reverse. Until the org upgrades its GitHub plan no check blocks a merge, so a wrong gate costs a red mark, not a blocked team.

## Observability

Each failing script prints one line naming the gate and what to do, and the `images` job writes the HIGH findings to the GitHub step summary. The SBOM artifact `sbom-<sha12>` on every PR into `develop` is the record of what was in each image. The PR's checks list is the status page.

## Risks

- **Nothing blocks a merge.** The repository is private on GitHub's free organisation plan, and the rulesets and branch-protection APIs answer "Upgrade to GitHub Pro". ADR-003's approval, squash and linear-history rules, ADR-008's gates and CODEOWNERS are discipline until the org moves to GitHub Team. The `approvals` job is the only machine check on approvals. High until the upgrade, and raised in "I'm not sure about".
- **Self-hosted runner drift.** A tool missing from the host, `gh` or buildx, fails every run. `.mise.toml` pins `gh` and the scanners; the runner facts above are assumptions that C1 and C2 prove. Medium.
- **Trivy database fetch.** The database updates from the internet on each run, and a fetch failure fails the scan job. Accept the red run and rerun. Low.
- **An unfixable CRITICAL.** `--ignore-unfixed` hides it from the gate; the SBOM and the step summary still show it. Low, and a veto point.
- **Secret-scan false positives.** The realm file and `.env.example` are allowlisted by path and rule, not by value, so any new placeholder needs a line in `trivy-secret.yaml`. Low.

**If this is wrong, and how we would know.** A gate that passes when it should fail is invisible until a reviewer notices, so each gate's throwaway PR is the proof and is linked from its sub PR. A gate that fails when it should pass is visible within minutes on the next PR anyone opens, and the fix is a revert of the workflow file.

## Stop and amend, specific to this plan

- Any secret, token or login added to the repository or the workflow beyond `GITHUB_TOKEN`.
- Any image push, registry login or deployment from `ci.yml`.
- Any action referenced by tag or branch instead of a full commit SHA.
- Any gate that uses an AI model, or calls a service other than GitHub and the Trivy database.
- A change to what `make check` does, rather than to how CI calls it.

## I'm not sure about

Open prompts for Thahsan, to be answered on the plan PR. None is answered here.

- **The GitHub Team upgrade.** Until the org upgrades, no check can block a merge and CODEOWNERS is advisory. Who raises it with the Director, and when, and does this plan ship with the gap or wait?
- **The runner.** Does the Type B self-hosted runner have `gh` and Docker buildx, and is mise preinstalled or installed per run? C1 and C2 assume `gh` from mise and buildx present.
- **Exact tool pins.** The syft, trivy, actionlint and gh versions to pin in `.mise.toml`, as the Go, Python, Node and Yarn pins are asked on AURO-68.
- **The Keycloak dev client secret.** If AURO-68's realm import reads it from the environment, the secret-scan allowlist needs only the `.env.example` placeholders; if it stays in the realm file, that file is allowlisted by path.
- **A second CODEOWNER.** `.github/`, `scripts/`, `.claude/hooks/` and `.claude/settings.json` are owned by @mthahzan alone, and this change edits all four. Who is the second owner, so the owner's own PRs get an independent review once CODEOWNERS is enforced?
