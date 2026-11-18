Tier: T2

# AURO-114: the MCP route through agentgateway, checked by the Authorizer

Plane: AURO-114, "MCP route through agentgateway, checked by the Authorizer". Author: Thahsan (`mthahzan`). Reviewer: Thahsan, who also writes its locked tests, under ADR-008's exception for AURO-114 (13 Nov, #259). So the `approvals` check fails on the plan PR and the final PR.

## Problem

Demo 1 (Tue 1 Dec) is one flow. Maya Chen asks the Applicant helper, a Copilot Studio agent in Teams, to work a case. Its tools reach the case system through Auro's gateway, and each call gets one answer:

- **Allow:** `search_cases` goes through.
- **Deny:** `send_case_file` is refused with a plain reason.
- **Pending:** `update_case` waits for Jordan Blake's approval.

AURO-25 built the Authorizer's side of tool access: ExtMcp filters `tools/list` and decides `tools/call`. AURO-107's amendment (#233) seeds the three tools under connector `case-system`, with their rules. AURO-8 (#230) names the agent and the person from the token. Nothing yet puts an MCP route in the gateway, so no tool call reaches the Authorizer, and Copilot Studio has nothing to connect to.

Who has it: Demo 1, and the gate on Mon 23 Nov (moved from Fri 20 Nov on 17 Nov), where the Applicant helper either calls tools through the gateway on UAT or the intake agent takes its place. Why now: the route is the last gateway piece of the demo's flow, and the freeze is Thu 26 Nov.

Tier T2: it adds a listener on the request path, public on UAT, and changes requirements AURO-7 and AURO-8 locked.

## What changes

- **A second listener, `mcp`, on port 4002,** in both gateway config files. It runs AURO-8's caller check, the same `jwtAuth` and `authorization` as the model listener, and no `extAuthz` (AURO-7's decision 9).
- **One MCP route with one target, `case-system`,** whose name equals `registry.tool.connector` in the seed. AURO-25's ExtMcp processor runs on it, calling the Authorizer with `failClosed`, `tools/list` in the response phase and `tools/call` in the request phase.
- **The identity values** are AURO-8's, from the deployment's claim map (#230), so the person Maya is named on the MCP route as on the model route.
- **Where it listens.** A laptop publishes `127.0.0.1:4002` beside 4000. DAE publishes nothing. On UAT, `auro-northwind-gateway.typeb-lab.online/mcp` reaches port 4002. No plan routes the rest of that name, and this change doesn't either.
- **The Applicant helper's MCP connection** in Copilot Studio is decided here: Streamable transport, OAuth 2.0 Manual through AURO-8's connector app, and "End user credentials". Since 18 Nov AURO-122 records it, routes `/mcp` on UAT and walks it there, with this change's group 2.
- **The case system's MCP server stays AURO-117's.** This plan fixes what that server must offer (design.md, "What AURO-117 builds to"), and its locked tests run against a stub of it.

## Non-goals

- **The case system's MCP server.** AURO-117 builds it, to the contract in design.md.
- **Building the Applicant helper** in Copilot Studio, or publishing it to Teams. Piyal builds it, as its maker (AURO-122's Depends on). This change only decides its MCP connection.
- **UAT.** The `/mcp` route on UAT, the Copilot Studio README and the UAT walkthroughs moved to AURO-122 on 18 Nov.
- **Approvals.** Opening, notifying and consuming them is AURO-28, AURO-29 and AURO-30. Until they land, `update_case` is refused as `unavailable` (AURO-18's decision 8), not held.
- **Retrying without a token.** Copilot Studio can't send `x-auro-approval-token`. How the Authorizer counts a retry after approval is AURO-30's, amending ADR-024. This route passes a token when one comes, and nothing else.
- **ExtMcp, `Preview`, the rules and registering `extmcp`** on the Authorizer. Those are AURO-25, AURO-107 and AURO-18.
- **The token check itself, the claim map and the Entra apps.** AURO-8.
- **More than one target on a route,** prompts, resources, or deciding on tool arguments.
- **The live hook in the demo agent's environment.** Decided against for Demo 1 on 12 Nov.

## Blast radius

| Kind | Touched |
|---|---|
| Config | `config/agentgateway/config.yaml` and `config.local.yaml`: `gateways.mcp` and a top-level `mcp` block, the same in both |
| Compose | `deploy/compose/compose.yaml`: `agentgateway` publishes `127.0.0.1:4002` too. `coolify.yaml`: nothing, DAE stays unpublished. `coolify.uat.yaml` is AURO-122's, since 18 Nov |
| Docs | `deploy/compose/README.md` ("Call the case system through the gateway") and `docs/DEPLOYMENT.md` (the MCP route on DAE). UAT's sections and the new `deploy/copilot-studio/README.md` are AURO-122's, since 18 Nov |
| Specs | New `mcp-route`. `model-gateway`: "Only the model port is reachable" is replaced by `mcp-route`'s "Only the model and MCP ports are published on a laptop". `gateway-decisions`: AURO-8's four requirements that named one listener, modified for two (tasks.md, 3.1) |
| Code, tables, migrations, endpoints, jobs, flags | None |
| Dependencies | None new. The pinned agentgateway v1.7.0 serves the route |

About 400 changed lines, excluding locked tests, in two groups of under 600 (tasks.md).

## Clashes with active plans

- **AURO-8** (Thahsan, landed 16 Nov, #293). The identity values and claim map come from its decision 4, and its decision 14 gives the MCP connection to this change. Four of its requirements say "every gateway" or "only port 4000", or read the one `auro` expression, because there was one listener: "Every model call asks the Authorizer, and fails closed", "The Authorizer gets the agent from the token's client", "The Authorizer gets the person from a user's token", and "The Authorizer runs in the local stack". Its locked tests loop every listener, so a second one without `extAuthz` fails them. AURO-8 landed first, so those tests passed on its final PR, and this change modifies the four requirements. AURO-8's UAT group moved to AURO-122 on 15 Nov, which adds the gateway to UAT's compose file with no public route; this change adds only the `/mcp` path.
- **AURO-25** (Kishon). Its design's "expected gateway config" is this change's target, with three updates: the person's two values follow #230's claim map, not `""`; the approval token is stripped on the target, not the route, because #213 showed that a route strip hides the token from the processor; and the processor has a 500 ms timeout. Its #234 lists a tool `Preview` forbids, so `send_case_file` is offered and its deny is recorded.
- **AURO-107** (Sabesan, final PR #368, approved 18 Nov). It seeds `search_cases`, `update_case` and `send_case_file` under connector `case-system`, and the Applicant helper's and people's grants, and registers `extmcp`. This change's target name must stay `case-system`. It handed AURO-25's walk "agent sees only permitted tools" to task 1.6 here.
- **AURO-18** (Thahsan). It serves `authorizer:9090`, and `extmcp` is registered by whichever of AURO-18, AURO-25 and AURO-107 lands last. Its `Approvals` is nil until AURO-30.
- **AURO-117** (Sabesan, landed 18 Nov, #348). It built the server this route reaches, to design.md's contract: the service name, port, path and three tools.
- **AURO-122** (Thahsan, plan merged 18 Nov, #360). It took this change's group 2 on 18 Nov: UAT's `/mcp` route, the Copilot Studio README and connection, and the walks of "the path" and "the demo's three beats". It puts the gateway on UAT and changes `coolify.uat.yaml` and `docs/DEPLOYMENT.md`'s UAT sections. Its final PR comes after this one's, and `release-0.2.0` takes both.
- **AURO-62** (archived 16 Nov). Its UAT files are AURO-122's to change now. Its `WALKTHROUGH.md` step 17's check of the gateway's name became an `initialize` to `/mcp` with no token, which the gateway answers with 401.
- **AURO-118** (closed). Maya's Entra identity on UAT comes from AURO-76's seed and AURO-123's values. Without it every UAT beat is `unknown_principal`.
- **AURO-30, AURO-28, AURO-29.** The pending beat needs them, and the retry without a token amends ADR-024 in AURO-30.
- **AURO-4** (Thahsan, held). UAT's gateway becomes public on a second path. The threat model's gateway rows cover this listener too.
- **AURO-7** (archived). "Only the model port is reachable" is replaced. Its locked test no longer runs (ADR-008).
- **`docs/DEPLOYMENT.md`** is also edited by AURO-18, AURO-19, AURO-62, AURO-64 and AURO-76, each in its own section. Whichever lands second rebases.
