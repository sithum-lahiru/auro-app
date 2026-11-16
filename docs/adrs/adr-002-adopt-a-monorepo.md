# ADR-002: Adopt a Monorepo

## Status

Accepted

## Date

2026-10-30

## Decision

Everything Type B builds for Auro lives in one repository, `Type-B-Digital/auro`.

```
auro/
  AGENTS.md  CLAUDE.md  Makefile  .mise.toml  go.mod
  .claude/     skills/ agents/
  .github/     workflows/ CODEOWNERS
  api/         typespec/ plus generated openapi/ and jsonschema/, committed
  cmd/         authorizer/ registry/ hooks/ auro/
  config/      agentgateway/ keycloak/ otel/
  console/     Vite React app, embedded in the registry binary
  demo/        northwind/
  deploy/      compose/ keycloak/ helm/ tofu/
  docs/        adrs/ pack/
  internal/    decisionlog/ identity/ jobs/ policy/ telemetry/
  openspec/    specs/ changes/
  packs/       privacy-act-starter/ template/
  proto/       hook to Authorizer contract
  python/      connect/ evidence/ redact/ teams-bot/ models/ (generated Pydantic types)
  scripts/     checks shared by CI, git hooks and skills
  tests/       acceptance/
  third_party/ agentgateway/ (vendored contracts, copied verbatim)
```

- **Tooling:** each language keeps its native tools: one Go module at the root, one uv workspace, and one Yarn workspace for the console and TypeSpec. A root Makefile calls each. CI runs jobs by path. mise pins every toolchain.
- **Versioning:** Auro ships as one version. Every image and the chart carry the same version.
- **Approvals:** they run inside the registry binary.
- **Northwind:** `demo/northwind/` is the fictional demo client: policies, seed data and demo agents, laid out like a client repository. None of it goes into shipped images.
- **The pack:** `docs/pack/` holds a read-only copy of the received pack, so ADRs and coding agents can read it.
- **Plans:** `openspec/` holds current specs and active changes (ADR-007).
- **Request-path review:** CODEOWNERS requires the tech lead's review on request-path directories.

### What stays outside

- Client repositories, described in ADR-003.
- Adopted components such as agentgateway and Keycloak. We consume them as pinned images, and their config lives in `config/`.
- Git submodules: we use none.

## Overrides

- Architecture section 13: the ten separate repositories.
- Ticket A-002: "Create the 9 repos".

## Rationale

Six people are building one product on one release cadence. Most changes cut across services: a new rule type touches the Authorizer, the pack schema, the CLI, the decision record and the console. In one repository that is one pull request, reviewed once and merged atomically. Shared types are a plain import, and there is one review queue for the tech lead.

## Consequences

- Cross-cutting changes are atomic and easy to review.
- Setup is simpler, because everything is in one place.
- CI needs path filters to avoid unnecessary builds.
- A single squash commit can touch several lockfiles, which makes cherry-picks harder. Generated files are regenerated, never merged by hand.
- Client code must stay out of the kernel by discipline, because everything is close at hand.

## Alternatives Considered

- Ten repositories, as in the pack: rejected because of the coordination overhead for a team this size.
- Bazel, Pants, Nx or Turborepo: rejected, because native tools and path filters are enough for three languages.
