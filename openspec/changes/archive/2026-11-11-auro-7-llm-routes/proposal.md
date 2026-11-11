Tier: T2

# AURO-7: model routes through the gateway

Plane: AURO-7, the pack's ticket B-001, "Deploy agentgateway with LLM routes". Author: Thahsan (`mthahzan`). Reviewer: Thahsan, who also writes the locked tests. On 10 Nov 2026 Thahsan waived ADR-008's independent review for AURO-7, AURO-8 and AURO-18, to meet the demo date.

## Problem

agentgateway runs on laptops only, with one wildcard route that sends any model name to Ollama (AURO-5). No hosted model can be reached through it, and DAE has no gateway at all. ADR-018 kept agentgateway after the AURO-7 spike, and left its real configuration to this ticket.

The ticket asks for OpenAI, Anthropic, Azure OpenAI and a local model behind one OpenAI-compatible endpoint. It's done when the same client request works against four backends by changing only config, with versions pinned by digest. Where the ticket offers a choice, the ADRs have made it: Azure OpenAI and not Bedrock (ADR-010), keyless (ADR-020), and Ollama and not vLLM, on laptops only (ADR-019).

Thahsan settled how to read the criterion on 10 Nov 2026. A model's name at the gateway is its registry key (AURO-18's contract), and the registry holds two models, the seed's `model-x` and `model-y`. So the client always asks for a registered name, and "changing only config" is changing which backend that name points at. The four backends are each two config lines away from `model-x`: the provider it references, and the model it asks that provider for.

Who has it: AURO-8 (B-002), which adds JWT validation to these routes and wires them to the Authorizer. AURO-62, whose UAT compose file takes the gateway after DAE has it. Scene 3 of the demo, where the intake agent calls `model-x` through the gateway.

Why now: the demo is Tue 1 Dec 2026 and the code freeze is Thu 26 Nov. A-005 (AURO-5) is on `develop` and the spike is done. AURO-8 builds on these routes and this config, and the wiring it carries is on the demo's critical path.

Tier T2: the gateway's config is the request path for every agent's model call, and this change puts the gateway, its image and its credential slots on a server. Thahsan confirmed T2 on 10 Nov 2026, and the ticket says so.

## What this change owns

ADR-018 said B-001's config sets five unsafe defaults. Three of them belong to blocks AURO-8 adds, so the plan PR amends ADR-018's sentence to match.

| Piece | Here | Lands with |
|---|---|---|
| Routes named `model-x` and `model-y`, on OpenAI and Azure OpenAI in the shipped file and on Ollama on a laptop | Yes | |
| OpenAI, Anthropic and Azure OpenAI declared once each as providers, so a model changes backend by changing its provider reference and model ID | Yes | |
| Read-only storage, the session key, a credential named on every hosted provider, no published admin, stats or readiness port | Yes | |
| The image pinned by digest, and both config files loaded by that image in a test | Yes | |
| The gateway on DAE, with no public address and placeholder provider credentials | Yes | |
| Strict `jwtAuth`, an agent client in the realm, and the agent's identity in the seed | No | AURO-8 |
| The `extAuthz` block, its four identity values and its 500 ms timeout, the body limits, routing on the Authorizer's `route`, and stripping the `x-auro-*` headers | No | AURO-8, against AURO-18's contract (`design.md`, "What AURO-8 builds on") |
| The Authorizer in the local stack, and the `repo-scaffolding` requirement "The local stack starts with one command" | No | AURO-8 |
| The gateway walkthrough through the Authorizer, and AURO-18's criteria "gateway calls authorizer on every request" and "allow/deny honoured" | No | AURO-8 |
| Real provider credentials on DAE | No | AURO-8, once every call needs a token and an allow |
| The MCP route and its ExtMcp processor | No | AURO-8, because its metadata is the same four values |
| `extProc` redaction | No | X-001 |
| The gateway on UAT, with managed identity | No | AURO-62 and AURO-8 |

## Non-goals

- **Any caller check.** Until AURO-8, the gateway answers whoever can reach it. That's why DAE gets no public address and no real credentials here.
- **Stripping or allow-listing a caller's headers.** They reach the provider today. AURO-8 strips the three `x-auro-*` headers.
- **Names the registry doesn't hold.** AURO-73's Northwind keys join when R-003 (AURO-17) registers them.
- **A registered model on Anthropic.** It's declared and tested, and no registered name points at it.
- **Bedrock, Vertex, vLLM or any fifth backend.**
- **The Responses API, Anthropic's native API and embeddings.** agentgateway serves its standard paths, and this change checks Chat Completions only.
- **Traces on DAE.** The collector and Langfuse run on laptops only (AURO-5).
- **Rate limits, spend limits, failover between providers and prompt caching.**
- **Dependabot for agentgateway's pin.** AURO-5 left the digests in `compose.yaml` to their own ticket, and that ticket takes this image's Dockerfile too, so both move together.
- **Any Go, Python, TypeSpec, `.proto` or schema change.**

## Blast radius

| Kind | Touched |
|---|---|
| Adopted config | `config/agentgateway/config.yaml` becomes the shipped file. New `config/agentgateway/config.local.yaml`, the laptop's |
| Local stack | `deploy/compose/compose.yaml`: the `agentgateway` service's mount and environment. `deploy/.env.example` gains the session key. `deploy/compose/README.md`: the model names, and a new "Check the hosted routes" |
| Images | New `deploy/agentgateway/Dockerfile`, built as `auro-agentgateway`. `make/images.mk` adds it to `DAE_IMAGES` |
| DAE | `deploy/compose/coolify.yaml` gains `agentgateway`. `deploy/compose/coolify.env.example`. `docs/DEPLOYMENT.md`: a new "Adding the gateway to the running DAE", and changes to the image count, step 6, Values and Rolling back |
| CI and deploy | `ci.yml`'s `images` job and path filter, `deploy.yml`'s build step and image count, eight to nine, and `.github/CODEOWNERS` for `deploy/agentgateway/` |
| Docs | ADR-018: two lines of its Consequences and one sentence of its Decision, in the plan PR |
| Specs | New `model-gateway`. `repo-scaffolding` and `ci-gates` each change one requirement. `deploy-flow` changes three and gains one |
| Dependencies | None new. The locked tests use `testcontainers-go`, already direct |
| Modules, tables, endpoints, jobs, flags | None |

## Other plans

- **AURO-18** (Thahsan, D-001, plan drafted in Thahsan's checkout, no PR yet). Its revised draft hands "the wiring" to AURO-7. On 10 Nov 2026 Thahsan put the wiring in AURO-8 instead, because its four identity values come from AURO-8's claims and its walkthrough needs AURO-8's agent client. Its "What AURO-7 builds against", its AURO-7 rollout row and its AURO-7 clash entry change to name AURO-8, which is Thahsan's edit in that thread. This change names routes by registry key, as its decision 5 needs.
- **AURO-8** (Thahsan, B-002, plan drafted on `AURO-8/mthahzan/GatewayJwt-Plan` and being reworked to take the wiring). It takes everything in "What this change owns" marked AURO-8, and starts from `design.md`'s "What AURO-8 builds on". It edits both of this change's config files, so it starts after this change is on `develop`. Its wiring also needs AURO-18 and AURO-19 there.
- **AURO-19** (Sabesan, the Cedar evaluator, plan merged in #141, split on 10 Nov). It no longer names B-001. It adds a step to `docs/DEPLOYMENT.md`, and both add, so whichever lands second rebases.
- **AURO-107** (Sabesan, `Preview`, scene 4 through MCP and the reload loop, plan PR #153 open). Scene 4 needs the MCP route, which is AURO-8's. Its plan says the MCP service name `case-system` comes from B-001, and a task confirms it against B-001's, so both change to AURO-8.
- **AURO-25** (Kishon, MCP routes, plan merged in #92 and amended in #145). Its plan gives B-001 the MCP route, the ExtMcp processor config, and a strip for `x-auro-approval-token`. All three move to AURO-8. An approved plan changes by plan PR, so that's an amendment on AURO-25. Its expected YAML still stands, and v1.7.0 strips a named header on a model route (`design.md`, "Checked against v1.7.0").
- **AURO-62** (Kasun, demo environment, plan merged in #132, implementing). Its `scripts/check-coolify-files.sh` fails CI when a service is in `coolify.yaml` and not in `coolify.uat.yaml`, and its allow-list is fixed in its deploy-flow delta. The gateway shouldn't run on UAT before AURO-8, because UAT's managed identity is live from the first start. So AURO-62's allow-list needs `agentgateway` as absent from UAT until AURO-8. Its locked drift test runs on the repo's own two files, so if AURO-7 reached `develop` first, AURO-62's CI would go red. The change is a plan PR on AURO-62, and this change's final PR waits for it (tasks 0.6 and 4.3). AURO-62 also creates `model-y`'s deployment, with `NoAutoUpgrade` (`design.md`, decision 2). Microsoft lists `gpt-4.1-mini` 2025-04-14, ADR-020's first choice, as Deprecated, which its docs say blocks deployments in a subscription that has never had one. The trial deployed it on 10 Nov anyway, but UAT's new subscription may be refused. Both plans also modify the deploy-flow requirements "Coolify's compose file fails loudly" and "A deploy proves itself", and edit `deploy.yml` and `ci.yml` in different steps, so the second to archive carries the other's text.
- **AURO-63** (DM-002). It fixes `model-y`'s region in the seed to Canada East (ADR-020), where this change's `model-y` already points.
- **AURO-73** (Kishon, approved models, implementing). Its keys aren't route names here, because nothing registers them until R-003. When R-003 does, each gets a route, and if they replace the seed's keys, the gateway's names change with them. Microsoft lists its `gpt-4.1-mini` 2025-04-14 as Deprecated, as in the AURO-62 entry.
- **AURO-76** (Piyal, Copilot activity, implementing). It adds Connect's values to `coolify.yaml`, `coolify.env.example` and `deploy/.env.example`, and edits step 10 of `docs/DEPLOYMENT.md`. Both sides only add.
- **AURO-64** (Kishon, demo console, implementing). It also adds to `coolify.yaml`, `deploy/.env.example` and `docs/DEPLOYMENT.md`. Both sides only add.
- **AURO-4** (Thahsan, threat model, implementing). Its gateway row says "Local stack only". After this change DAE runs the gateway, with placeholder credentials and no caller check until AURO-8. Rows TM-GW-5 and TM-LF-1 point at `config/agentgateway/config.yaml` for tracing, which moves to `config.local.yaml`.
- `scripts/active-plans.sh` also lists `AURO-7/mthahzan/Gateway-Spike`. That's the spike branch, which never merges.
