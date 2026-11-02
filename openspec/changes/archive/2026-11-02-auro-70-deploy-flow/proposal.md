Tier: T1

# AURO-70: deploy flow to DAE

Plane: AURO-70, "Deploy flow to DAE", the last open sub-item of AURO-2 "Create repos with CI templates".

## Problem

`develop` builds and scans every image, but nothing can reach an environment: there is no `deploy.yml`, no Coolify compose file, and the repository has no secrets, variables or GitHub environments. DAE does not exist yet, so nobody can run Auro anywhere but a laptop, and AURO-71 has nowhere to prove sign-in behind a real proxy.

This change adds the manual deploy ADR-003 and ADR-006 describe: a person dispatches a workflow from `develop`, which builds the images, gates them with Syft and Trivy, pushes three tags per image to `registry.typeb-lab.online`, asks Coolify to pull, and checks that DAE answers with the version it just built. Keycloak goes to DAE in production mode with a realm safe to expose.

Who has it: the team, and AURO-71 next. Why now: AURO-68 and AURO-69 are merged and this closes AURO-2. A-005 is deliberately not a dependency any more: its services join `coolify.yaml` when they land.

Tier T1: no contract, schema or request-path change. The one Go change is a health-check flag on the registry binary.

## Non-goals

- Authorizer, hooks and teams-bot on DAE. Their images are built, scanned and pushed, but they log one line and exit, so they stay out of `coolify.yaml` until their tickets land.
- The migrate service. It moves to AURO-67, which owns the migrations and has not landed.
- A-005's services: agentgateway, OpenFGA, Langfuse, the OTel collector and Ollama.
- The registry's sign-in environment values (`AURO_ISSUERS_FILE`, `DATABASE_URL`). AURO-71 adds them with the code that reads them.
- UAT and frozen-branch deploys. The guard encodes the ADR-003 rule, but `dae` is the only choice offered.
- cosign signing, deferred until the registry is confirmed (ADR-006). GoReleaser, because the CLI lands in Sprint 2. The Compose smoke test for frozen branches. GitHub Releases.
- Registry image retention.

## Blast radius

| Kind | Touched |
|---|---|
| Modules | `cmd/registry/main.go` and a new `main_test.go`: the `-healthcheck` flag |
| Workflows | New: `.github/workflows/deploy.yml`. Changed: `ci.yml` builds and scans the Keycloak image, and its `images` filter gains `config/keycloak/**` |
| Scripts | New: `scripts/ci/deploy-meta.sh`, `scripts/ci/deploy-verify.sh` |
| Images | New: `deploy/keycloak/Dockerfile`, DAE only. The seven shipped images are unchanged |
| Deploy config | New: `deploy/compose/coolify.yaml`, `deploy/compose/coolify.env.example`, `config/keycloak/auro-realm.dae.json`. Changed: `make/images.mk`, `.github/dependabot.yml` |
| Docs | New: `docs/DEPLOYMENT.md`. Changed: `README.md`, `cmd/registry/README.md` |
| Outside the repo, by hand | GitHub `dae` environment and repo secrets; Coolify Postgres 16 and Compose resources; DNS for both domains |
| Tables, endpoints, jobs | None |

Clashes:

- **AURO-71** (local worktree, no plan PR yet) changes `cmd/registry/main.go` in its wiring group, a small overlap. Its proposal says AURO-70 supplies the three env values. With this plan AURO-70 lands first with `AURO_PUBLIC_URL` only, and AURO-71 adds the other two to `coolify.yaml`, so its text needs that one change.
- **AURO-67** (plan PR open) must add the migrate service to `coolify.yaml`. Its proposal lists the deploy workflow as a non-goal and leaves where the step runs to "the toolchain ticket", while this plan leaves it to AURO-67, so that line must change or nothing owns it. The DAE realm keeps the local users' fixed UUIDs for its seed.
- **Kishon's realm task** edits `config/keycloak/auro-realm.json`. Any role or client change there must be repeated in the DAE file.
- **A-005** appends to `coolify.yaml` as well as `compose.yaml`.
