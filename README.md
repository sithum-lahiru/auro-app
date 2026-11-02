# Auro

Auro is Type B Digital's control plane for AI. It is deployed in each client's own cloud, governs the AI the client already uses and the agents they build under one set of rules, and produces evidence an auditor accepts.

There are three ways in and one decision engine. Every way in produces the same decision request and the same log entry.

| Way in | Covers | How |
|---|---|---|
| Vendor live hooks | AI the client already uses, such as Copilot Studio agents | The vendor calls Auro before the action, and Auro answers allow or block within the vendor's deadline |
| The Auro gateway | The client's own agents | agentgateway asks the Authorizer on every model and tool call |
| Compliance APIs | What happened in a vendor's tools, such as Microsoft 365 Copilot | Connect reads the vendor's export and audit APIs after the fact and records what it finds |

Auro has no chat of its own and no browser extension. Microsoft is the first vendor, and vendor specifics stay in adapters so others can follow (ADR-009).

Auro is one kernel, shipped as the same images to every client, and each client runs their own deployment in their own cloud (ADR-009, ADR-011). Clients extend it in exactly two places: policy packs and connectors. A client's deployment config and policy repository live in their own `auro-<client>` repository, and a person makes a merged policy change live with `auro apply --ref <sha>`.

## Where things stand

This repository holds the decision record, the repo tooling and the working agreements. Code lands from Sprint 0, which starts on 2 November 2026. The demo is on 1 December 2026 and the MVP is due on 29 January 2027.

## Components

| Component | Path | Does |
|---|---|---|
| Authorizer | `cmd/authorizer` | The one decision engine. It evaluates each request against the client's policies and records the decision |
| Registry | `cmd/registry` | The Auro API, sign-in, approvals and the console it serves |
| Hooks | `cmd/hooks` | Thin translators for vendor hooks. They call the Authorizer over gRPC and hold no rules |
| `auro` CLI | `cmd/auro` | `auro apply` loads a policy repository, and `auro test-policy` runs its allow and deny cases |
| Console | `console/` | A Vite React app, built to static files and embedded in the registry binary |
| Connect, Evidence, Redact, Teams bot | `python/` | Vendor compliance API adapters, evidence packs, redaction, and approvals in Teams |
| Gateway | `config/agentgateway/` | agentgateway as configuration only, pinned by digest, with the Authorizer behind `ext_authz` |

Go runs the request path and Python runs the services around it. Postgres 16 holds everything, including the append-only decision log and the background job queue. Python services never touch Go-owned tables; they go through the Auro API. The decision log stores metadata, never prompts, payloads or personal information (ADR-022).

## Repository layout

One repository holds everything Type B builds for Auro (ADR-002). Directories appear as their work lands.

| Path | Holds |
|---|---|
| `cmd/`, `internal/`, `proto/` | Go binaries, shared Go packages, and the hook to Authorizer contract |
| `python/` | The uv workspace: `connect`, `evidence`, `redact`, `teams-bot` |
| `console/` | The Vite React app |
| `api/` | TypeSpec, plus the generated OpenAPI and JSON Schema, committed |
| `config/`, `deploy/`, `packs/` | Adopted component config, Compose, Helm and OpenTofu, and policy packs |
| `demo/northwind/` | The fictional demo client, laid out like a client repository. Nothing in it ships |
| `docs/adrs/`, `docs/pack/` | Decisions and their reasons, and the received team pack, which is read-only |
| `openspec/` | Current specs and the plans in flight |
| `scripts/`, `tests/acceptance/` | Checks shared by CI, git hooks and skills, and locked acceptance tests |
| `.claude/`, `.github/` | Skills, agents, hooks and settings for Claude Code; CI, CODEOWNERS and the PR template |

## Getting started

You need Docker, [mise](https://mise.jdx.dev/) for every toolchain, and the GitHub CLI with the `gh stack` extension. Local runs on Docker Compose with Keycloak as the identity provider.

```bash
git clone https://github.com/Type-B-Digital/auro.git
cd auro
mise install
lefthook install
make up
```

| Command | Use it for |
|---|---|
| `make up` | Start the local stack |
| `make check` | Lint, types and unit tests, the same as a sub PR's CI |
| `make check-branch` | Check the branch name |
| `make generate` | Regenerate everything from TypeSpec and `.proto` |
| `make db-reset` | Rebuild the local database from migrations and the Northwind seed data |
| `make migration-renumber` | Move this branch's migrations to the current time |

The Makefile, `.mise.toml`, `deploy/` and CI are Sprint 0 work. Until they land, these commands are the agreed interface rather than something you can run. Local values go in `.env`, copied from `deploy/.env.example`. No secret goes in the repository.

## Environments and releases

| Environment | Runs on | Source | Identity provider |
|---|---|---|---|
| Local | Docker Compose on a laptop | Any branch | Keycloak |
| DAE | Coolify on Type B's Contabo server, in Europe | `develop` | Keycloak |
| QA | Automated stage in CI, with no standing environment | Frozen branches | None |
| UAT | Azure VM in Canada Central, in the same Coolify. The demo runs here | Frozen branches | Entra |
| Prod | Nexus from Sprint 3, then each client's own cloud | Frozen branches | The client's provider |

Nothing deploys automatically. Every deployment is a manual workflow dispatch run by a person, and only frozen `release-X.Y.Z` and `hotfix-X.Y.Z` branches go beyond DAE. The tech lead cuts those branches. Azure is the first cloud and AWS the second (ADR-010). Details are in ADR-003.

## Documentation

- [docs/adrs/README.md](docs/adrs/README.md): every decision, why it was made, and which pack decision it answers or overrides.
- [CLAUDE.md](CLAUDE.md) and the area files in `internal/`, `console/` and `python/`: the rules people and coding agents both follow.
- [CONTRIBUTING.md](CONTRIBUTING.md): how a change moves from ticket to merge.
- [docs/REVIEWING.md](docs/REVIEWING.md): the standard every review is held to.

Docs stay short, and diagrams are hand-built SVGs.

## Ownership

Auro is a private Type B Digital product. The tech lead, @mthahzan, owns the request path, the contracts and the repo controls, and CODEOWNERS requires their review there. Everything else needs one approval from someone who isn't the author.
