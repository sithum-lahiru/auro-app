# Tasks: AURO-68 scaffold each application's code

Foundations first. Each group is one sub PR into `AURO-68/mthahzan/Scaffolding`, under 600 changed lines excluding lockfiles and generated paths. Branch suffixes follow ADR-003. Versions are pinned to the current release on the day the group is written.

## 1. Root toolchain, Go module, bootstrap CI (`-Root`)

- [x] `.mise.toml`: go, python, node (exact), uv, yarn, lefthook, jq, golangci-lint; keep openspec and `OPENSPEC_TELEMETRY`
- [x] `Makefile` includer with `check`, `fmt`, `check-branch` and `include make/*.mk`; `make/go.mk` with `check-go` (gofmt -l, go vet, golangci-lint run, go test ./...) and `fmt-go`
- [x] `go.mod` for `github.com/Type-B-Digital/auro`; `cmd/{authorizer,registry,hooks}/main.go` logging with slog and printing `-version`; `cmd/auro/main.go` as a cobra root; `internal/buildinfo` with its test
- [x] `.golangci.yml`; `.gitignore` for Go, Python, Node, build output and `.env`; `lefthook install` works with the pinned lefthook and jq
- [x] `.github/workflows/ci.yml` bootstrap: checkout and mise-action pinned by SHA, `check-branch.sh "$GITHUB_HEAD_REF"`, `check-pr-title.sh`, `check-pr-size.sh origin/$GITHUB_BASE_REF`, `make check`
- [x] `.github/dependabot.yml`: github-actions, docker (`/cmd/*`, `/python/*`), gomod, uv, npm; weekly; grouped
- [x] README "Getting started" made true for what exists; the fresh-clone and green-sub-PR scenarios pass

## 2. Python uv workspace (`-Python`)

- [x] `python/pyproject.toml` as the workspace root with shared ruff, pyright and pytest config and exact dev pins
- [x] `python/{connect,evidence,redact,teams-bot}/pyproject.toml`, `src/auro_<svc>/__init__.py` and `app.py` (FastAPI `/healthz`; a plain entrypoint for teams-bot), `tests/test_health.py`
- [x] `make/python.mk`: `check-python` (uv sync --locked, ruff check, ruff format --check, pyright, pytest) and `fmt-python`
- [x] `make check` passes with Go and Python

## 3. Console app (`-Console`)

- [x] Root `package.json` (private, workspaces `console` and `api/typespec`, Biome), `.yarnrc.yml`, `packageManager`, `yarn.lock`
- [x] `console/package.json` with exact pins; tsconfigs; `vite.config.ts` with `build.outDir` at `internal/console/dist`; `vitest.config.ts`; `index.html`; `src/main.tsx`, `src/app.tsx`, `src/routes/__root.tsx` and `index.tsx`; the route tree generated into `src/generated/`
- [x] `src/shared/styles/tokens.css` with Tailwind v4 `@theme` and the default palette removed; one View with a Vitest and Testing Library test
- [x] `biome.json`; `make/console.mk`: `check-console` (yarn install --immutable, biome ci, tsc --noEmit, vitest run, vite build) and `fmt-console`
- [x] `make check` passes with all three languages

## 4. Console rules, first primitive, Playwright (`-ConsoleRules`)

- [x] `biome.json` overrides: `react-aria-components` only under `shared/components/ui/`; the generated client only from `services/` and `hooks/`; `style` prop banned; class sorting
- [x] `src/shared/components/ui/Button.tsx` on React Aria with its test and `index.ts`
- [x] `console/playwright.config.ts` and one smoke spec; `make e2e`, outside `check`
- [x] The primitive-outside-ui and inline-style scenarios fail as specified

## 5. Contracts toolchain and `make generate` (`-Contracts`)

- [x] `api/typespec/{package.json,tspconfig.yaml,main.tsp}` with `namespace Auro;` and the openapi3 and json-schema emitters writing to `api/openapi/` and `api/jsonschema/`
- [x] `api/oapi-codegen.yaml` into `internal/api/generated/`; `console/orval.config.ts` into `console/src/shared/api/{model,client,mocks}`; `python/models` workspace member with datamodel-code-generator into `src/auro_models/generated/`
- [x] `proto/buf.yaml`, `proto/buf.gen.yaml`, `proto/auro/hook/v1/hook.proto` (package only) into `internal/generated/hookpb/`; buf in `.mise.toml`; `go.mod` tool directives for oapi-codegen, protoc-gen-go and protoc-gen-go-grpc
- [x] `make/contracts.mk`: `generate` in the order tsp, oapi-codegen, orval, datamodel, buf; `scripts/check-generated.sh` and `check-generated` in `check`; `.gitattributes` marking generated paths
- [x] The idempotent-generate and hand-edit scenarios pass; if a generator refuses an empty document, add the `Health` model and log a Low deviation

## 6. Dockerfiles, console embed, `make images` (`-Images`)

- [x] `internal/console/embed.go` serving `all:dist` on the fixed path, `dist/.gitkeep`; the registry stub mounts it
- [x] `cmd/{authorizer,hooks}/Dockerfile` on distroless static by digest; `cmd/registry/Dockerfile` with a Node stage building the console
- [x] `python/{connect,evidence,redact,teams-bot}/Dockerfile` on `python:3.13-slim` and the `uv` image by digest; evidence adds WeasyPrint's libraries
- [x] `.dockerignore`; `make/images.mk` with `images` and `image-%` tagging `registry.typeb-lab.online/auro-<svc>:dev`
- [x] The seven-images and registry-carries-console scenarios pass

## 7. Compose, Keycloak realm, `make up` (`-Compose`)

- [x] `deploy/compose/compose.yaml`: Postgres 16 and Keycloak by digest, healthchecks, `${VAR:?}` for required values, `127.0.0.1` ports 5432 and 8081, `postgres/initdb/` mounted and empty
- [x] `deploy/.env.example` with placeholders only
- [x] `config/keycloak/auro-realm.json`: realm `auro`, roles, the registry's confidential client, Northwind users with fixed UUIDs, imported with `--import-realm`
- [x] `make/compose.mk`: `up` with `--wait`, `down`, `logs`
- [x] The up-on-a-laptop and missing-variable scenarios pass

## 8. Close

- [x] `CLAUDE.md` and `README.md` command tables gain `make images`, `make down` and `make e2e`; README's "until they land" sentence goes
- [x] ADR-002 gains `python/models` in its tree, if Thahsan accepts the fifth member
- [x] Fresh-clone walkthrough, done as a fresh clone in a new directory on the same laptop (no second laptop to hand), noted on the final PR
- [x] `/self-review`; the final PR into `develop` archives this change
