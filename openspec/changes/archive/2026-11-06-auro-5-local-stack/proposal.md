Tier: T1

# AURO-5: finish the local stack

Plane: AURO-5, the pack's ticket A-005, "Finish the local stack".

## Problem

`make up` starts Postgres 16 and Keycloak, and nothing else. A developer has no local model, no gateway to call it through, and no way to see a call's model, tokens and latency. ADR-018 and ADR-019 chose agentgateway and Ollama for this, and the tickets after this one need them on a laptop: D-001 wires the Authorizer into agentgateway, B-001 adds cloud routes beside the local one, and B-004 reads calls in Langfuse.

This change adds agentgateway, Ollama, an OpenTelemetry collector and Langfuse to `deploy/compose/compose.yaml`. It doesn't add OpenFGA: ADR-029 chose Cedar for policy rules, which runs inside the Authorizer, and Thahsan confirmed on 5 Nov 2026 that OpenFGA is out of this change. `make up` then gives one working route to a local model, and `make up OBSERVE=1` adds the collector and Langfuse v4, where that call shows up as a trace. The brief names Langfuse v3; `design.md` says why this plan pins v4. A cold start stays under ten minutes.

Who has it: every developer, and the three tickets above. Why now: those tickets need the services running locally before they start.

Tier T1: Compose services and their config, on laptops only. No TypeSpec or `.proto` contract, no database schema, and no Auro code on the request path. agentgateway gets one route and no `ext_authz`.

## Non-goals

- The Authorizer and `ext_authz` on agentgateway, JWT validation included. D-001.
- The Azure, OpenAI and Anthropic routes. B-001.
- Any schema, role or seed SQL. `deploy/compose/postgres/initdb/` stays empty. AURO-67.
- OpenFGA, or any policy or relationship service. ADR-029 chose Cedar, a library inside the Authorizer, so the local stack has nothing to run for it.
- DAE. `deploy/compose/coolify.yaml` and `coolify.env.example` are untouched.
- Keycloak and its realm file.
- A principal on each trace, because it needs agentgateway to validate a JWT. A plan amendment if Thahsan's auth work lands while group 2 is open, otherwise a follow-up ticket.
- Dependabot for the digests in `compose.yaml`. A follow-up ticket, as Thahsan asked on the plan PR.

## Blast radius

| Kind | Touched |
|---|---|
| Local stack | `deploy/compose/compose.yaml`: new services and volumes, and one `observe` profile. `deploy/.env.example`, `deploy/compose/README.md` |
| Adopted config | New: `config/agentgateway/config.yaml`, `config/otel/collector.yaml` |
| Tooling | `make/compose.mk`: `OBSERVE=1` on `up` and `logs`, and `down` covers every profile. `COMPOSE` itself is unchanged |
| Specs | `repo-scaffolding`: the local-stack requirement changes, and four requirements are added |
| Modules, tables, endpoints, jobs, flags | None |

Clashes:

- **AURO-67** (`DataModel`) merged into `develop` on 3 November 2026 (#54). It changed the comment on Postgres's `initdb` mount in `compose.yaml`, added database values to `deploy/.env.example`, and added `make/db.mk`, which runs `$(COMPOSE) config --environment`. This change appends to both files without touching those lines, and leaves `COMPOSE` as it is so `db.mk` keeps working. Langfuse gets its own Postgres container, so nothing here touches Auro's database.
- **AURO-71** (`ConsoleLogin`) merged into `develop` (#82). It added `KC_HOSTNAME` to Keycloak in `compose.yaml` and its sign-in values to `deploy/.env.example`, and both merged into this change's feature branch without conflict. Its sign-in flow depends on the registry's laptop address, `127.0.0.1:8080`. This change leaves the Keycloak service alone and keeps every new port off 8080.
- **AURO-64** (`DemoConsole`, plan open) adds `AURO_EVIDENCE_DIR` to `deploy/.env.example`.

When this change and AURO-64 touch the same file, whichever merges later resolves the conflict. Both sides only add lines.
