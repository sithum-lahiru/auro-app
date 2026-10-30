# ADR-003: Follow the Company Branching and Release Model

## Status

Accepted

## Date

2026-10-30

## Decision

Auro follows Type B's Environments and Code Management Strategy, with the differences listed below.

### Branches

| Branch | Purpose | Rules |
|---|---|---|
| `develop` | Default branch, deploys to DAE | Pull request, one approval, squash merge, linear history, up to date before merge |
| `<ticket>/<dev>/<Description>` | Feature branch, such as `AURO-42/kishon/Approvals` | Deleted on merge |
| `<ticket>/<dev>/<Description>-<Segment>` | A plan or sub PR branch, such as `AURO-42/kishon/Approvals-Plan` | Deleted on merge |
| `release-X.Y.Z`, `hotfix-X.Y.Z` | Frozen branches, the only ones deployed beyond DAE | Only the tech lead creates them. After that, pull requests only |

Pull request titles follow Conventional Commits, with the Plane ticket ID as the scope, such as `feat(AURO-42): add approvals inbox`. CI checks them with `scripts/check-pr-title.sh`, which the self-review skill also runs. The squash merge makes the title the commit message on the target branch, which is how a ticket ID reaches every commit on `develop`.

Commit messages on working branches follow Conventional Commits. This isn't enforced: `CLAUDE.md` and `AGENTS.md` tell AI tools to use the format.

### Branch names

Names follow `<ticket>/<dev>/<Description>`:

- **Ticket:** the Plane ID, such as `AURO-42`.
- **Developer:** lower-case first name.
- **Description:** each word starts with a capital, with hyphens only between segments. Acronyms stay capitalised. Kebab, camel and snake case are not allowed.

```
AURO-42/kishon/Approvals
AURO-42/kishon/Approvals-API
AURO-42/kishon/Approvals-ContractUpdate
AURO-42/kishon/Approvals-Components
AURO-42/kishon/Approvals-Plan
```

CI enforces this with `make check-branch`, which the self-review skill also runs, so the pattern lives in one place:

```
^AURO-[0-9]+/[a-z][a-z0-9]*/[A-Z][A-Za-z0-9]*(-[A-Z0-9][A-Za-z0-9]*)*$
```

Bot branches, such as Dependabot's and the backport workflow's, are exempt.

### Feature branches and stacked PRs

- T0 changes have no plan, and go straight to `develop` in one PR.
- Planned work starts on a feature branch from `develop`, and the plan merges into it first (ADR-007).
- Small work is committed directly on the feature branch. Large work uses sub PRs that target it as a stack.
- A final PR takes the feature branch into `develop`. It squash-merges, so each ticket, plan and code together, is one commit on `develop`.
- A feature branch holds one ticket and lasts days, not weeks. Merge `develop` into it daily, and before implementation starts.
- Shared foundations that others depend on, such as schema migrations and API contracts, land on `develop` first under their own ticket.

ADR-007 sets the PR size limit, and ADR-008 sets the checks for each kind of PR.

### Preparing a release

1. The tech lead creates the branch locally from the previous release or hotfix branch. `release-0.1.0` comes from `develop`.
2. The tech lead cherry-picks the commits and resolves any conflicts locally.
3. The tech lead pushes the branch.
4. The tech lead runs the deployment job from that branch.

Later fixes go to the frozen branch by pull request, each with a twin pull request to `develop`. A `backport` workflow opens the twin. Until that workflow exists, the author opens it by hand.

### Environments

| Environment | Runs on | Source | Identity provider |
|---|---|---|---|
| Local | Docker Compose on a laptop | Any branch | Keycloak |
| DAE | Coolify on Type B's Contabo server, in Europe | `develop` | Keycloak |
| QA | Automated stage in CI, with no standing environment | Frozen branches | None |
| UAT | Azure VM in Canada Central, as a second server in the same Coolify. The demo runs here | Frozen branches | Entra |
| Prod | Nexus from Sprint 3, each client's cloud from February | Frozen branches | The client's provider |

### Deployments

- Nothing deploys automatically. Every deployment is a manual workflow dispatch run by a person, from the branch being deployed.
- The workflows follow Type B OS: `ci.yml` runs on pull requests, and a manual `deploy.yml` builds the images, pushes them and asks Coolify to pull.
- `deploy.yml` refuses to send anything but a frozen branch beyond DAE.
- Each build pushes `:<env>`, `:<sha12>` and `:<version>` tags. The version comes from the branch name at build time, and `develop` builds are `0.0.0-develop.<sha12>`.
- Images carry no environment config, so one build can serve every environment on the same commit.
- Moving a frozen commit from UAT to Prod reuses its images, so no new code is introduced. DAE keeps its own builds, because cherry-picks create new commits.
- Clients pin `vX.Y.Z`, tagged after that version has run on Nexus.
- Merging a policy change records a version. A person makes it live with `auro apply --ref <sha>`.

### Client repositories

| Repository | Holds | Form |
|---|---|---|
| `auro-<client>` | Deployment config and the client's policy repository | Reduced: `develop` only, pull requests, CI, two approvals for policy |
| `auro-<client>-connectors` | Custom connector code, only when needed | The full strategy |

### Differences from the strategy

| Strategy | What we do | Why |
|---|---|---|
| Cherry-picks go through a `PR/<ticket>/<dev>/release-X.Y.Z` branch and one squash pull request (4.2) | The tech lead pushes the new release branch directly | Each commit stays separate, so the next release can tell what has been promoted |
| QA is a deployed environment (2) | QA is an automated stage for now | The team has no QA function. **Temporary:** we review this at the start of Sprint 2 to realign with the strategy |
| Sync to `develop` every 6 to 12 months (3.1) | A twin pull request for every fix, as well as the sync | A fix can't be lost until the next sync |
| DA may be deployed automatically (2) | Never | Type B deploys only by manual dispatch |
| Jira IDs (7) | Plane IDs | The team uses Plane |
| Strategy covers product code | Client config repositories use the reduced form | Config isn't product code |

### Release 0.1.0

The Helm chart (P-001) and CLI (L-001) land in Sprint 2, so the QA stage for 0.1.0 is a Docker Compose smoke test in CI. The automated Kubernetes stage arrives with the chart.

### Deferred

Client upgrades, including pack ADR 19 (Argo CD), are decided in a later ADR.

## Overrides

- Ticket A-002: CI details and the single repository.
- Architecture section 8: a person runs `auro apply` by reference after merge.

## Rationale

The strategy gives a predictable release cycle that the whole company knows. Building and deploying the way OS does reuses a working setup and a written runbook, which suits a small team with no DevOps engineer. Direct cherry-picks are simple, and each commit was already reviewed on `develop`. One commit per ticket is what the strategy's squash rule is for: cherry-picks and reverts each handle one whole feature. Strict branch names keep the history and CI checks predictable.

## Consequences

- Frozen branches are predictable, and every deployment is a deliberate act.
- `develop` only receives finished work, so DAE never runs half a feature.
- `git bisect` stops at a whole feature. The layers stay visible on the PR pages.
- While a feature branch is open, nobody else can build on it, which is why shared foundations land first.
- The tech lead carries release preparation, including any conflicts.
- A release branch's first contents get no second review as a whole.
- DAE and UAT differ in location, identity provider and Azure credentials, so some problems will only appear on UAT. Identity and latency need testing there before the freeze.
- Building only on dispatch keeps the registry small, because it has no per-commit images to store.
