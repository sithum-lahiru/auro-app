# Design: AURO-68 scaffold each application's code

The layout is ADR-002's tree. This file says what each piece is, where generated code lands, and how we know the scaffold works. Versions are pinned to the current release on the day each group is written. Go, Python and Node each appear in three places that move together: `.mise.toml`, the Dockerfile digests, and `go.mod` or `packageManager`.

## Interfaces

No TypeSpec or `.proto` change of substance. The files exist so the generators run:

```
+ api/typespec/main.tsp          namespace Auro;         no operations, no models
+ proto/auro/hook/v1/hook.proto  package auro.hook.v1;   no services, no messages
```

If Orval or datamodel-code-generator refuse a document with nothing to generate, one `model Health { status: "ok" }` with no operation is added and logged as a Low deviation. A model with no operation is not a contract.

## Shape

- **Makefile** is an includer: `check`, `fmt`, `generate`, `check-generated`, `check-branch`, `up`, `down`, `logs`, `images`, `image-%` and `e2e`, with `include make/*.mk` and one file per concern (`go.mk`, `python.mk`, `console.mk`, `contracts.mk`, `images.mk`, `compose.mk`). `check` is the union of `check-go`, `check-python`, `check-console` and `check-generated`, so CI can run them apart.
- **Go**: one module `github.com/Type-B-Digital/auro`; three thin binaries that log with `slog` and print `-version` from `internal/buildinfo` (set by ldflags); `cmd/auro` is a cobra root. golangci-lint v2 config, `gofmt`, `go vet`, `go test ./...`.
- **Python**: `python/pyproject.toml` is the uv workspace root with shared ruff, pyright and pytest config; each service is `python/<svc>/` with `src/auro_<svc>/` and `tests/`; connect, evidence and redact expose FastAPI `/healthz`, teams-bot a plain entrypoint. `python/models` holds the generated Pydantic models for all four.
- **Console**: the Yarn workspace root is the repo root (`workspaces` are `console` and `api/typespec`, Biome at the root, as `lefthook.yml` already assumes); Yarn is pinned by mise and `packageManager`, with no `.yarn/releases/` committed. Vite builds to `internal/console/dist`, which `internal/console/embed.go` serves on a fixed path; a committed `dist/.gitkeep` keeps `go build` green without Node. Tailwind v4 with one `@theme` token file and the default palette removed; React Aria Components only under `shared/components/ui/`; Biome bans `style` and enforces the ADR-017 import boundaries. Playwright is configured, and `make e2e` stays outside `check`.
- **Generated code** lands only where the guards already look: `api/openapi/`, `api/jsonschema/`, `internal/api/generated/` (oapi-codegen), `internal/generated/hookpb/` (buf), `console/src/shared/api/` (Orval: model, client, mocks), `console/src/generated/routeTree.gen.ts`, `python/models/src/auro_models/generated/` (datamodel-code-generator). `make generate` runs tsp, oapi-codegen, orval, datamodel and buf in that order; `scripts/check-generated.sh` runs it and fails on any dirty or untracked generated path.
- **Images**: a Dockerfile beside each shipped service, built from the repo root; Go on distroless static, Python on `python:3.13-slim` plus the `uv` image, all by digest; evidence adds WeasyPrint's libraries; the registry image builds the console in a Node stage. `make images` tags `registry.typeb-lab.online/auro-<svc>:dev` and never pushes. The CLI ships by GoReleaser later, not as an image.
- **Local stack**: `deploy/compose/compose.yaml` with Postgres 16 and Keycloak by digest, healthchecks, `${VAR:?}` for required values, Postgres on `127.0.0.1:5432` and Keycloak on `127.0.0.1:8081`; `config/keycloak/auro-realm.json` imported on first start (realm `auro`, a confidential client for the registry, Northwind users with fixed UUIDs that AURO-67's seed reuses); `deploy/compose/postgres/initdb/` mounted and left empty for AURO-67.
- **Pins**: `.mise.toml` holds go, python, node, uv, yarn, lefthook, jq, golangci-lint and buf, and keeps openspec. Code generators are `go.mod` tool directives; JS and Python tools are exact versions in their manifests. Dependabot covers github-actions, docker, gomod, uv and npm weekly, grouped; nothing updates `.mise.toml`.
- **Bootstrap CI**: `.github/workflows/ci.yml` with one job on `[self-hosted, Linux]` that checks out, installs mise, and runs `scripts/check-branch.sh`, `scripts/check-pr-title.sh`, `scripts/check-pr-size.sh` and `make check`; every action pinned by commit SHA. AURO-69 replaces it.

## Data changes

None.

## Test strategy

No locked tests (T1). Each scenario in `specs/` is a command with an exit code, run locally with `/self-review` and by the bootstrap workflow on the group's sub PR. Human walkthrough: one fresh clone on a second laptop, `mise install`, `lefthook install`, `make check`, `make up`, noted on the final PR.

## Non-functional requirements

- **Performance.** N/A. No request-path code.
- **Security.** Every base image, action and CI tool is pinned by digest, SHA or exact version (ADR-006). No secret in the repository: `.env.example` holds placeholders, and the Keycloak realm's dev client secret is a documented dev-only value. Distroless Go images run as non-root.
- **Accessibility.** N/A until a page exists; the one primitive follows React Aria.
- **Privacy.** N/A. The realm holds fictional Northwind users only.

## Rollout and rollback

Each group is one sub PR that builds on its own. Rollback is reverting the sub PR; nothing runs anywhere but laptops and CI until AURO-70.

## Observability

`make check` and the workflow log are the only output. Build info in every binary reports version and commit.

## Risks

- The runner may lack buildx or Docker socket access for `make images`. Type B OS's workflows suggest it has both. Low; proven by the `-Images` sub PR.
- Yarn pinned by mise instead of a committed release file differs from Type B OS. Low; `packageManager` keeps corepack users aligned.
- Operation-less TypeSpec may not generate. Low; the fallback is above.
- Three places carry each runtime version and can drift. Low; the groups name them, and Dependabot's docker group flags base images.

**If this is wrong, and how we would know.** Within an hour: the bootstrap workflow is red on the next PR, or `make check` fails on a fresh clone; either one reverts the offending sub PR. Within a week: the first real ticket fights the Makefile or the generated paths, which is logged as a deviation against this change and fixed by a follow-up ticket, not a revert.

## Stop and amend, specific to this plan

- Any dependency in `go.mod` beyond cobra and the generator tools.
- Any TypeSpec operation, any model beyond the fallback, or any proto message.
- Any Compose service beyond Postgres and Keycloak.
- Any file under a generated path that was not produced by `make generate`.

## I'm not sure about

Open prompts for Thahsan, to be answered on the plan PR. None is answered here.

- Exact pins for Go, Python 3.13.x, Node 24.x, Yarn 4.x and uv on the day group 1 is written.
- Whether the Type B runner gives the runner user buildx and Docker socket access, and whether mise is preinstalled or installed per run.
- Whether Keycloak's realm import can read the registry client secret from an environment variable, or the dev value stays in the realm file with a comment.
- A second CODEOWNER for `.github/`, `scripts/` and `lefthook.yml`, since Thahsan authors this change and owns those paths alone.
- Whether `python/models` as a fifth workspace member is acceptable, with a one-line touch to ADR-002, or generated models go into each service.
