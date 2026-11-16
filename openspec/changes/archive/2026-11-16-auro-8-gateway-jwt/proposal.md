Tier: T2

# AURO-8: the gateway checks its caller and asks the Authorizer

Plane: AURO-8, the pack's ticket B-002, "JWT validation against client IdP". On 10 Nov 2026 Thahsan widened it to carry the gateway's wiring to the Authorizer, which AURO-7's design hands it ("What AURO-8 builds on"). On 11 Nov he moved the MCP route out to its own ticket, AURO-114. On 13 Nov he amended it to name the person an agent acts for, ahead of D-003, because Demo 1's only flow needs one. On 15 Nov he moved the steps in the demo tenant and the gateway on UAT to AURO-122, because the tenant (AURO-78) wasn't ready. Author: Thahsan (`mthahzan`). Reviewer: Thahsan, who also writes the locked tests, under ADR-008's exception for AURO-7, AURO-8 and AURO-18 (#155). CI's `approvals` check fails on the final PR for that reason.

## Why

After AURO-7, the gateway serves `model-x` and `model-y`, and answers anyone who can reach it. Nothing decides whether a call may go ahead, so DAE keeps placeholder provider credentials, and the Authorizer AURO-18 builds has nothing calling it.

B-002's criterion is "Unauthenticated calls rejected; principal id present on every trace". ADR-012 sets the issuers: Keycloak on laptops, CI and DAE, and Entra for the demo. D-001's criteria "Gateway calls authorizer on every request" and "allow/deny honoured" close here too, because the wiring moved here. Its third, "p95 added latency logged", closes in AURO-18 itself, with its `authorizer.latency` log. This change's walkthrough records the p95 through the gateway on AURO-8's ticket, and AURO-18 doesn't wait for it.

Who has it:

- **Scene 3 of the demo.** The intake agent calls `model-x` about an applicant, and the Authorizer routes it to `model-y`.
- **Demo 1's flow.** Maya Chen uses the Applicant helper, a Copilot Studio agent in Teams, which calls the case system's tools through the gateway (AURO-114). It's a `vendor_agent`, and AURO-19's `vendor-agents-act-for-a-person` forbids a vendor agent unless `context.delegated` (AURO-106). So the gateway has to say who it acts for, or every call is denied.
- **AURO-18.** Its `ext_authz` server is called by nothing until this lands.
- **AURO-62.** UAT runs the gateway with Entra and managed identity. Since 15 Nov AURO-122 adds it there, with this change's config and claim map.
- **AURO-4's threat model.** TM-GW-1, a forged, expired or borrowed JWT, is planned on this ticket.

Why now: the demo is Tue 1 Dec 2026 and the code freeze is Thu 26 Nov. AURO-7 landed on `develop` on 11 Nov (#178), and this is the last piece of the model path through the demo.

Tier T2: every agent's model calls pass through it, and it adds two specs and modifies three `repo-scaffolding` requirements. Thahsan confirmed T2 on 10 Nov 2026.

## What Changes

| Piece | Here | Lands with |
|---|---|---|
| Strict `jwtAuth` on the gateway, with one issuer per deployment from variables, and a rule that refuses a token without its agent claim | Yes | |
| Each deployment's claim map: its issuer's agent, person and delegation claims, as three required variables. Keycloak's are `azp`, `sub` and `sid`, and Entra's `azp`, `oid` and `scp` | Yes | |
| `auro.issuer` and `auro.subject` on every authenticated request's log line and span, and `jwt.sub` and `jwt.oid` on none | Yes | |
| An `intake-agent` client in both realm files, and its identity in the Northwind seed | Yes | |
| The Applicant helper's identity in the seed, from its connector app's client ID, and the intake agent's identity moved off AURO-76's row id | Yes | |
| The `extAuthz` block: the Authorizer's address, failing closed, a 500 ms timeout, the body limits, no cache | Yes | |
| The four identity values: `auro_issuer` from `jwt.iss`, `auro_subject` from the agent claim, and the person's two from a person's token's `iss` and person claim, or empty strings | Yes | |
| `model-x` and `model-y` as virtual models over internal targets, routed on the Authorizer's `route`, with a `route` that matches nothing failing the call | Yes | |
| The three `x-auro-*` headers kept from every model | Yes | |
| The Authorizer in the local stack | Yes | |
| Real provider credentials on DAE | Yes, last | After the DAE walkthrough shows the check and the Authorizer working |
| The gateway on UAT, with Entra and managed identity | No, since 15 Nov | AURO-122, once AURO-62's `coolify.uat.yaml` is on `develop` with AURO-18's Authorizer in it |
| The steps for the demo tenant's gateway API app, intake agent app and the Applicant helper's connector app, with Maya assigned, written in `deploy/entra/README.md`, and a row for the gateway API app in ADR-013's table | Yes | |
| Running those steps in the demo tenant, and its walkthroughs | No, since 15 Nov | AURO-122, once the tenant exists (AURO-78) |
| The MCP route, its ExtMcp processor, the case-system MCP server, and Copilot Studio's MCP connection | No | AURO-114, using this change's identity values and connector app |
| The Authorizer's server, its DAE service and its rules | No | AURO-18, AURO-19 |
| The rules that let a vendor agent call for a person | No | AURO-107 |
| The agent identity ADR | No | D-003 (AURO-20), due 30 Nov, which records what this change decides for Entra |
| `extProc` redaction | No | X-001 |

**BREAKING** on a laptop:

- A call needs a token from the local realm and the Authorizer's allow.
- The Authorizer holds no rules until `make db-reset` has loaded the seed, and it denies every call until then.
- `make up` builds the Authorizer's image from the checkout.
- `GET /v1/models` through the gateway gets 403, because the Authorizer refuses a call that names no model. Thahsan chose that on 11 Nov.
- No code calls the gateway yet. The README's smoke test changes to fetch a token first.

## Capabilities

### New Capabilities

- `gateway-auth`: who may call the gateway, and what it writes about the caller in its logs and traces.
- `gateway-decisions`: how the gateway asks the Authorizer about every model call, what it passes, and how it honours the answer.

### Modified Capabilities

- `repo-scaffolding`:
  - "The local stack starts with one command" gains the Authorizer.
  - "A chat request reaches the local model through agentgateway" needs a token and the seed's rules.
  - "Calls through agentgateway show up in Langfuse" carries the caller on every trace.

Task 7.1 modifies the requirements this change makes false in other changes' specs. AURO-7's have been on `develop` since it archived on 11 Nov, so its deltas can be written any time before the final PR:

- **AURO-7's `model-gateway`.** Every listed name is a registry key, an unknown model gets 404, and `GET /v1/models` answers 200. Its scenarios that start the gateway from an env example also stop holding, because the JWT values are set in the compose files and every call now needs a token and an allow.
- **AURO-7's `deploy-flow`, "The gateway on DAE has no public address and no real credentials".**

AURO-62's `deploy-flow` allow-list, "only the identity provider differs", stops holding only when UAT's `agentgateway` joins its file. AURO-122 does that, since 15 Nov, and carries the delta.

This change's own specs carry the new behaviour until task 7.1.

## Non-goals

- **A person on laptop or DAE calls.** Keycloak's claim map can name one, but no realm client gets a person's token for the gateway's audience. Only the locked tests exercise the person here, and AURO-122's demo-tenant walkthroughs after it.
- **Anything in the demo tenant or on UAT.** Since 15 Nov, setting up the tenant's apps, its walkthroughs and the gateway on UAT are AURO-122's. This change writes the steps, and ships config that takes UAT's values.
- **Translating claims in the Authorizer,** through the issuer file the console uses (ADR-012). That's the fuller layer, but it changes AURO-18's and AURO-25's four values, so it's D-003's to decide, after the demo.
- **More than one claim map in a deployment, or more than three names.** Each deployment trusts one issuer.
- **Deciding in the gateway.** The gateway checks the token and that it names a client. Everything else is the Authorizer's.
- **More than one issuer in one deployment.** v1.7.0 won't start when any provider's keys can't be fetched (design decision 2).
- **Listing models.** `GET /v1/models` stays behind the Authorizer, which refuses it.
- **The MCP route.** It moves to its own ticket, AURO-114.
- **A public address for the gateway on DAE.**
- **Reading claims in Go, or changing `internal/identity` or `config/identity/`.** The gateway is configuration only (ADR-018).
- **An allow-list of the other headers a caller sends.** No rule says which are allowed yet.
- **Token exchange, on-behalf-of flows, mTLS, inbound API keys or rate limits.**
- **Any Go, Python, TypeSpec, `.proto` or schema change.**

## What this decides for D-003

D-003 (AURO-20) asks which claims name an agent and the person it acts for. This change answers it for the gateway, per deployment, ahead of the ADR, because Demo 1 needs it before 30 Nov. The line for D-003's draft:

> At the gateway, each deployment names its issuer's claims: the agent, the person, and a claim only a person's token carries. For an Entra v2.0 token they're `azp`, `oid` and `scp`, and for Keycloak `azp`, `sub` and `sid`. The person is sent under `iss` only when the token carries the delegation claim and a non-empty person claim, and its `idtyp` isn't `app`, so an app-only token names no person. AURO-8 decided this on 13 Nov 2026, ahead of this ADR (its design, decision 4). Whether claims should instead be translated in the Authorizer, through the issuer file (ADR-012), is this ADR's to decide.

## Impact

| Kind | Touched |
|---|---|
| Adopted config | `config/agentgateway/config.yaml` and `config.local.yaml`: `jwtAuth`, `authorization` and `extAuthz` on the gateway, `frontendPolicies.logging` and `.http`, and the models as internal targets behind two virtual models. The laptop's tracing block gains `attributes` and `remove`. `config/keycloak/auro-realm.json` and `auro-realm.dae.json`: the `intake-agent` client |
| Local stack | `deploy/compose/compose.yaml`: a new `authorizer` service. `agentgateway` gets six variables, the three JWT values and the three claim names, and waits for `keycloak`. `keycloak` gets `KEYCLOAK_INTAKE_AGENT_SECRET`. `deploy/.env.example` gains that secret. `deploy/compose/README.md`: getting a token, `make db-reset` before a call, and what 401 and 403 mean |
| DAE | `deploy/compose/coolify.yaml`: the same for `agentgateway` and `keycloak`, which AURO-18's `authorizer` service sits beside. `deploy/compose/coolify.env.example`. `docs/DEPLOYMENT.md`: the intake agent's identity row and its client, each added once by hand, then the token check, then the real provider credentials |
| UAT | Nothing, since 15 Nov. AURO-122 edits `deploy/compose/coolify.uat.yaml`, `scripts/check-coolify-files.sh` and `scripts/uat-reset.sh`, once AURO-62 adds them: `agentgateway` with Entra's values, the allow-list stops excusing its absence, and the reset reads the intake agent's and the connector app's client IDs |
| Demo | `demo/northwind/seed.sql`: one `registry.principal_identity` row for `intake-agent`, at `...0005`, and one for `applicant-helper`, at `...0006` |
| Entra, by hand | Nothing in a tenant, since 15 Nov. `deploy/entra/README.md` records the steps AURO-122 runs in the demo tenant: an API app for the gateway with an app role, a delegated scope and the `idtyp` claim; an app for the intake agent; the Applicant helper's connector app; and Maya's assignment |
| Docs | ADR-013's table gains the gateway API app, in the plan PR |
| Specs | New `gateway-auth` and `gateway-decisions`. `repo-scaffolding` changes three requirements. Task 7.1 changes six of AURO-7's `model-gateway` requirements and one of its `deploy-flow` requirements |
| Dependencies | None new. The locked tests use `testcontainers-go`, already direct, and the images the stack already pins or builds |
| Modules, tables, endpoints, jobs, flags | None. Two seed rows |

## Depends on

| Group | Needs on `develop` |
|---|---|
| 1, the realm and the seed | Nothing |
| 2, the caller check | Nothing more: AURO-7 landed on 11 Nov (#178) |
| 3, the wiring | AURO-18 and AURO-19, and group 4's task 4.6, which sets the claim names its `extAuthz` block reads |
| 4, Entra | Group 2. It needs only the caller check, so it lands before group 3. Its task 4.6 also waits for task 0.6's re-lock |
| 5, DAE | Group 3, and AURO-18's DAE walkthrough, which shows `authorizer:9090` accepts a connection from `connect` |
| 6, UAT | Moved to AURO-122 on 15 Nov, with what it waited for: groups 3 and 4, AURO-62's `coolify.uat.yaml` with AURO-18's `authorizer` service in it, and AURO-62's `scripts/uat-reset.sh`. The person's walkthrough also needs AURO-76's people in UAT's seed, which AURO-118 brings to `develop` early, and AURO-19's group 2b (#241), which comes with AURO-19's final PR |

## Other plans

- **AURO-7** (Thahsan, B-001, on `develop` since 11 Nov in #178, and archived). This change edits its two config files and its `agentgateway` services, and starts from its design's decisions 8 and 9. It makes some of AURO-7's spec text false, which task 7.1 modifies. Its locked tests run only on its own final PR (ADR-008), so this change doesn't break them.
- **AURO-18** (Thahsan, D-001, plan merged in #163). It names AURO-8 for the wiring. This plan builds against its "What AURO-8 builds against": the block, the four values, routing by registry key and the header strip. It also builds against two of its answers: a call with an approval token or a pending answer gets `unavailable` until approvals exist, and a call with no model gets `invalid_request`.
  - **Task 0.3.** It's one run with this plan's task 0.2.
  - **DAE.** Its DAE walkthrough runs after its final PR merges. It checks that `authorizer:9090` accepts a connection from `connect`, and puts the result on AURO-8's ticket. Group 5 waits for it.
  - **The p95.** It closes "p95 added latency logged" itself, and doesn't wait for this change.
  - **The threat model.** TM-GW-7 goes In place with this change, once `failureMode` is set, not with AURO-18.
  - **The person.** It reads `auro_obo_issuer` and `auro_obo_subject` as no person when both are empty, a person when both are set, and invalid when only one is. This change sends both or neither, so on a person's token the decision gets an `on_behalf_of`. A person the registry doesn't know is observed by `ObservePrincipal`, as an agent is.
  - **The actor's type.** It types every gateway actor `agent` (its design's table of what `ExtAuthz` sets), and its open question on the actor's type left it to D-003. AURO-19's #241 answers it for Demo 1: on the gateway, `Resolve` takes the actor's agent type from the registry. AURO-18's code doesn't change.
- **`deploy-flow`'s "Coolify's compose file fails loudly".** AURO-62, AURO-7 and AURO-18 all edit it, and whichever archives later carries the earlier text. This change adds a required value to `keycloak` in `coolify.yaml`, but doesn't change the requirement's text, so it has no delta for it.
- **AURO-114** (Thahsan, the MCP route, created on 11 Nov, plan PR #239). It takes what AURO-7 handed AURO-8 for MCP: the MCP gateway, the ExtMcp processor and the approval-token header. It passes the same four identity values, with decision 4's expression and the same three claim names, and it needs a case-system MCP server, which nobody builds yet. Demo 1's calls take that route, so Copilot Studio's MCP connection is its too: OAuth 2.0, Manual, with the connector app this change records, and "End user credentials" (design.md, decision 14).
- **AURO-25** (Kishon, MCP routes, plan merged in #92 and amended in #145). Its expected YAML sets the person's two values to `""` "until D-003". Its ExtMcp config now takes decision 4's expression and the deployment's claim map instead, and its code reads a non-empty person: both values set is a person, and two empty strings are none, as AURO-18 reads them. AURO-7 has asked Kishon for a plan PR that moves the MCP route, and it now moves to AURO-114.
- **AURO-107** (Sabesan, plan merged in #153). Scene 4's MCP route and its `case-system` name come from AURO-114, not AURO-8, as #190 says. Its D-003 risk, a person on the gateway token, is now real: #233 adds the Applicant helper's `call` grant and the delegated person's `call` permit it deferred to D-003, and names this change among the demo's dependencies.
- **AURO-106** (Sabesan, on `develop` since 11 Nov). It put `delegated` in the Cedar request context, and AURO-19's `Evaluate` sets it from the person this change sends. Without a person, `vendor-agents-act-for-a-person` denies every Applicant helper call.
- **AURO-20** (D-003, the agent identity ADR, draft, due 30 Nov). This change decides its question for Entra's delegated tokens, and gives its draft the line ("What this decides for D-003").
- **AURO-62** (Kasun, plan merged in #132, implementing). Since 15 Nov UAT's compose file gets `agentgateway` from AURO-122, with this change's config and Entra's claim map, and its allow-list changes with it. That file also needs AURO-18's `authorizer` service, which AURO-18 adds only if AURO-62 lands first. Without it, every call on UAT gets 403, so AURO-122 waits for it. Its `scripts/uat-reset.sh` reads a fixed list of seed values, and AURO-122 adds the intake agent's and the connector app's client IDs to it. Its `AURO_SEED_ISSUER` has to be the demo tenant's v2.0 issuer, the same string AURO-76 builds for the people, or the agents and the person sit under different issuers from the tokens. Its proposal says this ticket "builds on the issuer file and `Check`" from the assertion ticket. It doesn't: the gateway reads neither.
- **AURO-19** (Sabesan, the Cedar evaluator). Group 3's walkthrough and end-to-end tests need its rules and the Northwind packs.
  - **The gateway's actor type.** Its `Resolve` maps an identity only to a principal of the type the request names. AURO-18 and AURO-25 type every gateway caller `agent`, and the Applicant helper is a `vendor_agent`, so every one of its calls, and every tool in its `tools/list`, would be denied `unknown_principal` before the person is read. #241, merged into AURO-19's feature branch on 13 Nov, amends that: on the gateway, an identity registered as an `agent` or a `vendor_agent` resolves as that type, and the `Call` carries it. The code is its group 2b (`-Gateway-Actor`), so it reaches `develop` with AURO-19's final PR, which group 3 already waits for.
  - **What shows it.** "Entra's claim map" sends the Applicant helper and fails on `unknown_principal`, and so does UAT's "a person on UAT", which is AURO-122's since 15 Nov.
- **AURO-73** (the approved-model list, on `develop`). Its `models.yaml` names models by keys such as `gpt-4o-canada-east`, but nothing loads it into the registry until R-003 (AURO-17). Until then the seed's `model-x` and `model-y` are the registry keys, so they're the names callers ask for and the `route` values the targets match. Whichever change replaces those keys, R-003 or DM-002 (AURO-63), has to rename the virtual models and targets in both config files too.
- **AURO-76** (Piyal) and **AURO-64** (Kishon) also add to `seed.sql`, `coolify.yaml`, `coolify.env.example`, `deploy/.env.example` and `docs/DEPLOYMENT.md`. All sides only add.
  - **AURO-76's people** are the persons this change names. It seeds each with issuer `https://login.microsoftonline.com/<tenant>/v2.0` and the object ID as subject, which is a v2.0 token's `iss` and `oid`.
  - **AURO-118** (no owner yet) seeds the demo tenant's people on `develop` early, for UAT, as AURO-62's open question 6 planned. Without it Maya isn't in UAT's seed, and AURO-122's walk with her on UAT is denied `unknown_principal`.
  - **AURO-76's row id.** Its branch gives Microsoft 365 Copilot's identity `5eed0200-...0004`, which group 1 also used for the intake agent. This change moves its own to `...0005`, so AURO-76 needs no change.
- **AURO-4** (Thahsan, threat model). After this change, TM-GW-1 holds for the agent. For the person on a user's Entra token, the locked tests show it under Entra's claim names, and AURO-122's walkthroughs show it on a real token.
- **AURO-122** (Thahsan, created on 15 Nov). It takes what this change can't do without the demo tenant (AURO-78) and UAT: tasks 4.1 to 4.3 and group 6, with "The demo tenant's tokens pass the same check", "UAT runs the gateway with Entra and its managed identity", and AURO-62's allow-list delta. It builds on this change's shipped config, claim map, seed rows and READMEs, and changes none of them unless a walkthrough finds a fault. AURO-114's UAT group, its group 2, needs `agentgateway` in UAT's compose file, so it moves to AURO-122 too, through AURO-114's own amendment.
