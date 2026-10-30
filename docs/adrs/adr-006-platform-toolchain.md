# ADR-006: Platform Toolchain

## Status

Accepted

## Date

2026-10-30

## Decision

| Concern | Choice |
|---|---|
| Toolchain versions | mise |
| Task runner | Make |
| Plans | OpenSpec, as a development tool only, with `OPENSPEC_TELEMETRY=0` set in `.mise.toml` |
| Stacked PRs | GitHub's `gh stack` extension for GitHub CLI |
| Git hooks | lefthook, because it doesn't need Node |
| JavaScript | Yarn 4 and Biome |
| Database | Postgres 16 in every environment |
| Local | Docker Compose |
| DAE and UAT | Coolify, running a Docker Compose resource |
| Production packaging | One umbrella Helm chart |
| Infrastructure as code | OpenTofu, with `azurerm` 5 and `azapi` |
| CI | GitHub Actions on `[self-hosted, Linux]` runners |
| Images | Dockerfiles, pushed to `registry.typeb-lab.online/auro-<service>` |
| Supply chain | Syft for SBOMs, Trivy for scanning, cosign for signing |

### Coolify

We follow the Type B OS setup:

- The compose file sets `pull_policy: always`, and required values use `${VAR:?message}` so a missing one fails the deploy.
- Postgres is a native Coolify resource, so it gets backups and survives redeploys.
- Rollback pins `IMAGE_TAG` to an immutable tag.

### Build rules

- Generated code is committed. CI regenerates it and fails on any difference.
- The console takes no `VITE_*` values or image build args, and it's served from a fixed path. Environment differences are runtime values only.
- Every GitHub Action is pinned to a full commit SHA, base images and adopted components to a digest, and CI tools to an exact version. Tags can be moved, so they aren't trusted.

### Secrets

| Secret | Lives in |
|---|---|
| Logins and credentials people share | Type B's Vaultwarden |
| CI secrets | GitHub secrets |
| DAE and UAT runtime secrets | Coolify secret variables, with managed identity on Azure where possible |
| Client installs | The client's Key Vault |

Running services never read from Vaultwarden. No secret goes in the repository.

## Rationale

These tools reuse what Type B already runs, including its Coolify setup, registry, runners and Yarn, so people moving between repositories use one toolset. Postgres 16 is what Langfuse recommends, and our research found gaps on 18. OpenTofu has an open licence and a neutral home. Using it means we can't rely on Microsoft's Verified Modules, so we keep our modules thin. Pinning matters because a moved tag runs someone else's code in CI: in March 2026, attackers force-pushed 76 of 77 `trivy-action` tags to credential-stealing malware (GHSA-69fq-xp46-6x23).

## Consequences

- We don't pay for or run a separate deployment platform before February.
- Auro needs its own Postgres, because OS runs version 18.
- Image pushes depend on Type B's self-hosted runners and registry.
- Pinned versions need updating, so Dependabot has to cover GitHub Actions and images, and someone has to review those PRs.
- Auro's workflows can't copy OS's tagged actions as they are.
- We have not confirmed that the registry takes cosign signatures and Helm charts.
- Pulling images into client clusters needs its own plan by February. The registry has no anonymous pulls and sits on a lab domain.

## Alternatives Considered

- GHCR: rejected, because Type B already runs its own registry.
- pnpm: rejected, to match OS.
- Terraform: rejected, for its licence.
