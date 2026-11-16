Tier: T2

# AURO-76: Connect reads Microsoft 365 Copilot activity

Plane: AURO-76 (backlog CN-001). Author: Piyal (`piyal`). Milestone: Demo 1 Dec.

## Problem

Scene 1 of the demo shows Auro seeing what Microsoft 365 Copilot did after the fact: a Northwind caseworker asks Copilot about an applicant file labelled Personal Information, and Auro records it and flags it. Nothing does that today.
- `python/connect` serves only `/healthz`.
- The API has one operation, `GET /api/v1/me`, which only a console session can call.
- `connect.source`, `connect.sync_run` and `connect.interaction` exist since AURO-67, but nothing writes them.

The flow is drawn in `docs/data-model.md`, scene 1. Two Microsoft sources feed it. The interaction export gives a provisional row within minutes. The Purview audit, about 60 to 90 minutes later, confirms or retracts it with a superseding decision. That holds for Copilot in an open document, such as Word. A Copilot Chat prompt's files reach Auro only through the audit, so its row first appears then (amended 14 November 2026, `design.md`, "Copilot Chat's files").

Who has it: the scene 1 demo, and everyone downstream of it. AURO-64's decision list and the evidence pack show Connect's observations, but nothing writes any. Why now: the ticket is Urgent in Sprint 1, code freeze is Thu 26 Nov, and the demo tenant is ready:
- audit is on;
- SharePoint label processing is on;
- the Personal Information label is published;
- a fictional applicant file in the applicant files site carries it.

**Amended 15 November 2026: the tenant prep and the walkthrough move to AURO-124.** This change lands its code without the demo tenant, which AURO-78 is still setting up. The tenant this plan calls the demo tenant, used for every check so far, is the test tenant that stands in for it. So the four steps below and the walkthrough in `design.md` are AURO-124's, run on the real demo tenant once AURO-78, this change and AURO-118's seed code are there. No requirement moves. A rehearsal of the walkthrough ran on the test tenant on 15 Nov, and its results are in `deviations.md`.

Four things aren't ready yet, and the walkthrough in `design.md` lists them as steps at least 12 hours before it:
- Connect's certificate on its Entra app;
- a policy library site with an unlabelled fictional file, for the allowed row;
- a labelled fictional copy of the applicant file in Maya's OneDrive, for the catch-all;
- the `Audit.General` subscription, started by hand.

The walkthrough makes fresh Copilot interactions on the day, since the audit reaches back only 7 days.

Tier T2. It adds operations to the API contract, adds the first way for a service rather than a person to call the API, and every interaction it records becomes a decision log row through the Authorizer.

## Non-goals

- **The Authorizer's server and evaluator.** `Decide` is AURO-89's contract, and its gRPC server and Cedar evaluator are D-001 and D-002. This change calls `Decide` and tests against a fake. Scene 1's rule, `no-pii-reads-by-vendor-agents`, is D-002's, in Northwind's Cedar pack.
- **`internal/jobs`.** ADR-027's demo shortcut is "a simple Connect loop", so Connect schedules its own runs. Moving the schedule onto jobs is later work.
- **The console's views and the evidence pack.** AURO-64 builds the decision list, and the evidence pack has its own ticket. This change only writes what they read.
- **Copilot Studio agents.** The export doesn't include them. Scene 2's hook (HK-001) covers them.
- **Inventory, directory sync and group membership.** `connect.source.kind = 'inventory'` stays unused, and so does syncing group membership (an open point in `docs/data-model.md`).
- **Other vendors.** The API is vendor-neutral, but only the Microsoft adapter is built.
- **The Entra registration script.** ADR-013 wants it, and `deploy/entra/README.md` (AURO-98) is its spec. Connect's credential is added by hand on the demo tenant.
- **Any migration.** AURO-67's tables are enough. A missing column would amend its spec.
- **A console trigger or status screen for runs.**
- **Content of any kind.** No prompt, response, file name or file text is stored, logged or sent to the registry (ADR-022). Only ids, label ids, times and counts.

## Blast radius

| Kind | Touched |
|---|---|
| Contract | `api/typespec/connect.tsp`, new, imported by `main.tsp`: the `ConnectRuns` interface and its models, under a bearer scheme. This regenerates `api/openapi/`, `api/jsonschema/`, `internal/api/generated/`, `console/src/shared/api/` and `python/models` |
| Endpoints | New, all under `/api/v1`: `POST /connect-runs`, `PUT /connect-runs/{id}/labels`, `PUT /connect-runs/{id}/interactions`, `POST /connect-runs/{id}/succeed` and `POST /connect-runs/{id}/fail`. Only Connect's token is accepted, and that token is accepted nowhere else |
| Auth | New: one service token per deployment. Connect holds it, and the registry holds only its SHA-256 (`AURO_CONNECT_TOKEN_SHA256`). It resolves to the `app` principal `connect`, which the registry creates at start-up when the hash is set, so every deployment has it. Retiring that principal refuses the token on Connect's next request |
| Go modules | New: `internal/connect` (domain, sqlc queries), and `internal/authorizerclient`, beside `internal/policy`, for the dial, deadline and code mapping HK-001 will share. Changed: `internal/api` (handlers and the bearer path), `internal/registry` (the `connect` principal, created at start-up and checked on each operation), `cmd/registry` (config). Amended 16 November 2026: `internal/api/roles.go` and `roles_test.go`, AURO-64's, gain the `connectToken` kind and the five `ConnectRuns` entries (`design.md`, "Connect's token in the role table") |
| Python | `python/connect`: a Microsoft adapter with three sources (labels, interaction export, audit), an API client on `python/models`, a scheduler loop and a config file. Dependencies named by ADR-005: `msgraph-sdk`, `microsoft-agents-m365copilot`, `httpx`, `azure-identity` |
| Tables | Reads and writes, no schema change: `connect.source`, `connect.sync_run`, `connect.interaction`, `registry.label`, plus `registry.principal` and `registry.principal_identity` for observed people. Reads `registry.resource`. As `auro_registry` |
| gRPC | The registry binary becomes a client of `auro.authorizer.v1.AuthorizerService/Decide` (AURO-89), at `AURO_AUTHORIZER_ADDR` |
| Jobs, flags | None. Connect's loop schedules runs |
| Config | Registry: `AURO_CONNECT_TOKEN_SHA256` and `AURO_AUTHORIZER_ADDR`. Connect: `AURO_API_URL`, `AURO_API_TOKEN`, a config file named by `CONNECT_CONFIG` with the tenant, the key for hashing refs, the schedules and the site-to-resource map with its two catch-alls, and the certificate's path. DAE's `deploy/compose/coolify.yaml` and `coolify.env.example` gain them, and `deploy/.env.example` lists them for a laptop. `compose.yaml` doesn't change: it runs neither the registry nor Connect. Seed: `scripts/db-reset.sh` passes the optional `AURO_SEED_MICROSOFT_*` values from `.env` to the seed, since it recreates the database and an `ALTER DATABASE` setting wouldn't survive |
| Seed | `demo/northwind/seed.sql`, with every tenant value from `auro.seed_*` settings so none is in the repo:<br>- an identity for `m365-copilot` under Connect's issuer URI;<br>- an Entra identity for each Northwind person, so AURO-89 sees a registered person, not `unknown_principal`;<br>- a mapping for every label the demo tenant publishes, Personal Information to `pii`, since an unmapped label denies with `unknown_label`;<br>- a `northwind-m365` system holding `policy-library`, for the walkthrough's unlabelled file, and two catch-all data sources for every other SharePoint site and every OneDrive, so a labelled file outside the named sites is still recorded;<br>- every new identity and resource row `seeded`, as AURO-67's locked seed test wants |
| Docs | `python/connect/README.md` (with the stopped-source query), `cmd/registry/README.md`, `deploy/entra/README.md` (Connect's credential, and `Sites.Read.All` if the amendment of 13 Nov's check shows a site file's `Doc.aspx` link needs it), `docs/DEPLOYMENT.md` (the three seed settings as session `SET`s in step 10, and Connect on DAE). ADR-012's consequence that the seed doesn't link Entra ids yet is updated. After the demo-tenant run, `docs/data-model.md` records whether the export-to-audit join held |

## Other plans in flight

- **AURO-89**, Thahsan's decision contract (plan branch `AURO-89/mthahzan/Decision-Contract-Plan`), defines `Decide`, `policytest`'s fake and ADR-031's "the Authorizer maps labels". This change builds on all three, so it waits for AURO-89 on `develop`, targeted for Tue 10 Nov. AURO-89 lists CN-001 under Sabe, and Plane assigns it to Piyal. On 9 Nov Piyal and Sabe agreed that Piyal builds all of CN-001 in this change, and Sabe keeps D-002, including the three asks this plan makes of Northwind's pack. AURO-89's caller table follows that.
- **D-001 and D-002** build the server and the evaluator. Until they land, scene 1 can't run end to end, so the demo-tenant walkthrough in `design.md`, now AURO-124's, waits for them. The walkthrough needs D-002's Northwind rules loaded, since the Authorizer answers `unavailable` with no ruleset. Amended 16 November 2026: the seed loads them since AURO-19, so `make db-reset` is that step, and nothing is applied by hand. Three things go to D-002's author, Sabe, before the pack is written: the scene 1 rule reads the request's data classes as well as the resource's declared ones, since the catch-all data sources declare none and `applicant-files` is declared `pii`; a case in `demo/northwind/cases.yaml` for an unlabelled read of `applicant-files`; and the permit behind the walkthrough's allowed row is written on data classes and actions, not resource keys, so it covers the catch-alls without naming a vendor's product (ADR-009). D-002 also changes `demo/northwind/seed.sql`: it gives `applicant-files` its system and rewrites the seed's rules as Cedar. This change adds rows to the same file, so whichever lands second rebases.
- **AURO-64**, Kishon's demo console, reads the decision log and shows Connect's rows. It writes no Connect tables. Its plan has merged and its locked tests are on `AURO-64/kishon/DemoConsole`, so it's being built now. Both change `cmd/registry/main.go`, `internal/api`, `main.tsp`, `demo/northwind/seed.sql` (AURO-64 adds an `evidence.pack` row), the registry service in `deploy/compose/coolify.yaml` (AURO-64 mounts a volume) and `docs/DEPLOYMENT.md`, so whichever lands second rebases. **Amended 16 November 2026:** AURO-64 lands first. Its role table refuses any operation it doesn't list, so this change adds Connect's five operations to it, as AURO-64's plan hands over (#290). That's an auth change this plan didn't have, so it comes by this amendment. The code waits for AURO-64 on `develop`.
- **AURO-98** merged in #105, so `deploy/entra/README.md`, with Connect's permissions, is on `develop`. This change adds Connect's credential to it.
- **AURO-5** merged and archived. It added Ollama, agentgateway and Langfuse to `compose.yaml`, which runs neither the registry nor Connect, so this change leaves it alone.
- **HK-001**, Piyal's hook, also calls `Decide` and names Microsoft actors. Both use the same issuer URIs for Microsoft's agent ids, set here first.

Connect's operations ship inside this change, not on `develop` first under their own ticket. CLAUDE.md asks for that with shared contracts, so other people can build on mocks. Connect is the only caller, and AURO-71 did the same with `/me` for the same reason. The plan's reviewer agreed on 9 Nov, since group 1 lands first in the stack.
