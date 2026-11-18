# Design: AURO-114 the MCP route through agentgateway

## Context

AURO-25 built ExtMcp's server side, `internal/extmcp` over `internal/toolaccess`, and gave this ticket the gateway config to call it. AURO-8 checks the caller on the model listener, and #230 names the agent and the person from each deployment's claim map. AURO-107's #233 seeds the case system's three tools. This change joins them: an MCP route, behind the same caller check, whose tool lists and calls the Authorizer decides.

## Interfaces

No TypeSpec or `.proto` change. Other tickets build on the listener, the route, the service the route reaches, and the Copilot Studio connection.

### What a caller sees

```
agent ─► :4002 /mcp, Bearer <token>        UAT: https://auro-northwind-gateway.typeb-lab.online/mcp
          ├─ no token, bad token, wrong issuer or audience ─► 401
          ├─ valid, no agent claim ──────────────────────────► 403
          ├─ initialize, ping, notifications ────────────────► case-system, unchecked
          ├─ tools/list ─► case-system ─► Authorizer: Preview per tool, no row ─► only the tools it may see
          └─ tools/call ─► Authorizer: Decide, one row
                ├─ allow ──────────────► case-system, without the bearer token or x-auro-approval-token
                ├─ deny ───────────────► a tool result holding the rule's reason
                ├─ pending ────────────► the reason and "Approval ID: <id>"
                └─ Authorizer down, erroring or past 500 ms ─► refused (failClosed)
```

Until AURO-30 and AURO-28 land, `update_case`'s pending is `unavailable`, refused with a plain reason and no row (AURO-18, decision 8).

### The config

Both files gain the same lines. `gateways.default` is AURO-8's, unchanged. Task 0.1 validated this against v1.7.0's schema and ran it ("Checked on 13 Nov").

```yaml
gateways:
  default:                              # AURO-7 and AURO-8's model listener, unchanged
    port: 4000
    # ...jwtAuth, authorization and extAuthz as AURO-8 ships them
  mcp:
    port: 4002
    jwtAuth:                            # the same block as gateways.default's
      mode: strict
      providers:
        - issuer: ${AGENTGATEWAY_JWT_ISSUER}
          audiences: ["${AGENTGATEWAY_JWT_AUDIENCE}"]
          jwks:
            url: ${AGENTGATEWAY_JWKS_URL}
    authorization:
      rules:
        - require: '"${AGENTGATEWAY_AGENT_CLAIM}" in jwt && jwt["${AGENTGATEWAY_AGENT_CLAIM}"] != ""'
    # No extAuthz: AURO-18's adapter refuses a request with no model (AURO-7, decision 9).

llm:
  gateways: [default]                   # new: model routes stay off port 4002
  # ...models and virtualModels as AURO-8 ships them

mcp:
  gateways: [mcp]
  statefulMode: stateless
  targets:
    - name: case-system                 # equals registry.tool.connector (AURO-107)
      mcp:
        host: http://case-system:8090/mcp
      policies:
        requestHeaderModifier:
          remove: [x-auro-approval-token]   # after the processor reads it (decision 4)
  policies:
    mcpGuardrails:
      processors:
        - kind: remote
          host: authorizer:9090
          failureMode: failClosed
          policies:
            http:
              requestTimeout: 500ms         # as the model route's extAuthz
          methods:
            tools/list: response
            tools/call: request
          metadata:
            auro_issuer: jwt.iss
            auro_subject: 'jwt["${AGENTGATEWAY_AGENT_CLAIM}"]'
            auro_obo_issuer: '"${AGENTGATEWAY_DELEGATION_CLAIM}" in jwt && "${AGENTGATEWAY_PERSON_CLAIM}" in jwt && jwt["${AGENTGATEWAY_PERSON_CLAIM}"] != "" && !(has(jwt.idtyp) && jwt.idtyp == "app") ? jwt.iss : ""'
            auro_obo_subject: '"${AGENTGATEWAY_DELEGATION_CLAIM}" in jwt && "${AGENTGATEWAY_PERSON_CLAIM}" in jwt && jwt["${AGENTGATEWAY_PERSON_CLAIM}"] != "" && !(has(jwt.idtyp) && jwt.idtyp == "app") ? jwt["${AGENTGATEWAY_PERSON_CLAIM}"] : ""'
            auro_approval_token: request.headers["x-auro-approval-token"]
```

No variable is new. The three claim names, the issuer, the audience and the key set URL are AURO-8's. v1.7.0 expands `${...}` in comments too, and won't start on one it can't resolve, so no comment in either file names a variable that way.

### Where it listens

| | Laptop | DAE | UAT |
|---|---|---|---|
| Model listener, 4000 | `127.0.0.1:4000` | Compose network only | Compose network only. AURO-122 adds no public route, and neither does this change |
| MCP listener, 4002 | `127.0.0.1:4002` | Compose network only | `https://auro-northwind-gateway.typeb-lab.online/mcp`, through Coolify's proxy, with `/mcp` kept on the request |
| Admin, stats, readiness | Never published | Never published | Never published |

### What AURO-117 builds to

The route reaches one server. AURO-117 builds it, and this table is what the route and its walkthroughs assume:

| What | Value |
|---|---|
| Compose service | `case-system`, in `compose.yaml`, `coolify.yaml` and `coolify.uat.yaml`, on the stack's network, with no `ports`, domain or proxy label |
| Address | `http://case-system:8090/mcp`, MCP over Streamable HTTP, with no authentication of its own |
| Tools | Exactly `search_cases`, `update_case` and `send_case_file`, the names #233 seeds under connector `case-system` |
| Sessions | None. In stateless mode the gateway sends `initialize` and `notifications/initialized` before every request it forwards, with no session ID, so the server answers each request on its own |
| Nothing else | No prompts, no resources and no server-initiated requests. ExtMcp checks only `tools/list` and `tools/call`, and server-initiated messages skip it (agentgateway#4245) |
| `send_case_file` | Never sends anything anywhere. If it's ever allowed, it answers that it sent, and does nothing |
| Logs | No header, argument or result in a log line (ADR-022) |
| Data | Fictional Northwind cases only, with case A-1042 for the cue cards |
| State | AURO-117's choice. A UAT reset returns it to the demo's starting state |

### The Applicant helper's MCP connection

Recorded in `deploy/copilot-studio/README.md`, set by hand in the demo tenant's Copilot Studio, on the Applicant helper's Tools page, through the MCP onboarding wizard (Microsoft Learn, "Connect your agent to an existing Model Context Protocol server"). No tenant, client or object ID goes in the repo.

| Field | Value |
|---|---|
| Server URL | `https://auro-northwind-gateway.typeb-lab.online/mcp` |
| Authentication | OAuth 2.0, Manual |
| Client ID and secret | The Applicant helper's connector app (AURO-8, decision 14). The secret lives only in the connection, and expires within a month after the demo |
| Authorization URL | `https://login.microsoftonline.com/<tenant>/oauth2/v2.0/authorize` |
| Token URL template and Refresh URL | `https://login.microsoftonline.com/<tenant>/oauth2/v2.0/token` |
| Scopes | `api://<gateway API app's client ID>/Gateway.CallForUser offline_access` |
| Callback URL | Added to the connector app as a Web redirect URI |
| Connection | "End user credentials", Copilot Studio's default, so each call carries the signed-in person's token |

Copilot Studio reaches MCP servers through Power Platform connectors, so the environment's data policy must allow the connector.

## Decisions

### 1. A second listener, because `extAuthz` belongs to the model listener

`extAuthz` is set on a listener, and AURO-18's adapter refuses a request with no model. An MCP request on port 4000 would be refused before ExtMcp ran. So the route gets its own listener, `mcp`, on 4002, the port the AURO-7 spike used, with no `extAuthz`. `llm.gateways` names `default`, so model routes don't answer on 4002, and `mcp.gateways` names `mcp`, so MCP doesn't answer on 4000.

**Rejected:** moving `extAuthz` from the listener onto each model. That reshapes AURO-8's block and its locked tests, for no gain to the demo.

### 2. The same caller check on both listeners

The MCP listener's `jwtAuth` and `authorization` are the model listener's, field for field. AURO-8's "Every gateway checks tokens from one configured issuer" already covers every entry under `gateways`, so it holds without change, and its locked test passes with two listeners. The bearer token is removed before the request goes upstream, as on the model route.

### 3. The identity values come from the claim map, key by key

ExtMcp takes `metadata` as one CEL expression per key, where `extAuthz` takes one map. The four keys use AURO-8's expressions from decision 4 of its design, with #230's non-empty person claim: the agent from `AGENTGATEWAY_AGENT_CLAIM`, and the person's two values under the one condition, so the Authorizer gets both or neither. Under the laptop's map the intake agent names no person, and a realm user's token through an agent names them. Under Entra's map, Maya's token through the connector app names her by `oid`.

The ticket's `'""'` for the person predates #230. With it every Applicant helper call would be `forbidden` by `vendor-agents-act-for-a-person`.

### 4. The approval token is stripped on the target, not the route

`auro_approval_token` reads `x-auro-approval-token`. With no header, the key is absent, which `extmcp` reads as no token (#213). #213 showed that a route-level `requestHeaderModifier` runs before the processor reads its metadata, so an approved retry would stay pending.

A removal on the MCP target runs after the processor (task 0.1). So the target removes the header on every method, including `initialize`, `tools/list` and `ping`, and the processor still reads it on `tools/call`. `extmcp`'s own removal through `header_mutation` stays, as a second guard.

Copilot Studio sends no token at all. Its retry after approval is AURO-30's (Non-goals).

### 5. One target, stateless

One route has one target (ADR-018), because fan-out can reach a denied target (agentgateway#3586), and `extmcp` denies a call naming more than one. Its name is `case-system`, because `registry.tool.connector` is, and a different name hides every tool. `statefulMode: stateless`, as the spike ran ExtMcp. The session key from AURO-7 stays configured, so stateful mode is a one-line change if Copilot Studio needs it.

### 6. On UAT, a path on the gateway's name

Thahsan chose on 13 Nov to reach the MCP listener as `/mcp` on `auro-northwind-gateway.typeb-lab.online`, through Coolify's proxy, rather than with a fourth name. Only `/mcp` is routed. No plan routes the name's root: AURO-122 adds the gateway to UAT's compose file without a domain. If the model listener needs a public route later, it's a second domain entry on the same name. The proxy keeps `/mcp` on the request, because agentgateway serves MCP at `/mcp`. Coolify strips a domain's path by default, so `auro-uat`'s "Path prefixes" is "Keep paths as-is", and the entry puts the port before the path: `https://auro-northwind-gateway.typeb-lab.online:4002/mcp`. If Coolify can't route a path to a second port without stripping it, the fallback is `auro-northwind-mcp.typeb-lab.online`, a DNS-only record Thahsan makes, as a stop and amend.

DAE stays unpublished, as AURO-7 decided for the gateway: its walkthrough runs from inside the stack's network.

### 7. The Applicant helper's connection is recorded, not scripted

Copilot Studio has no config file this repo can hold, so the README records each field, and the UAT walkthrough checks them. "End user credentials" matters: with "Maker-provided credentials" every call carries the maker's token, and the maker becomes the person (AURO-8's risks).

## Checked on 13 Nov

Task 0.1 ran the config above against v1.7.0 (`sha256:60216aaf…`), once under each claim map, with stubs for the key set, ExtMcp, the case system and the model, and the OTel collector's debug exporter. ExtMcp's stub passed every call and removed the approval token on `tools/call`, as `extmcp` does. No stop and amend.

| Check | Result |
|---|---|
| v1.7.0's schema | Valid, with and without the timeout and the target removal. `failureMode: failShut`, an object for `mcp.gateways` and a misspelt `policies` each fail |
| Each listener serves only its own traffic | Chat and `/v1/models` on 4002 get 404. `tools/list` on 4000 gets 403 from `extAuthz`, and 400 `missing_model` with `extAuthz` taken out. With `mcp.gateways` removed, 4000 serves the tool list, so the setting does the work |
| The caller check on 4002 | No token, a key outside the set, the wrong audience or issuer, or an expired token: 401. A valid token with no or an empty `azp`: 403. The stub case system never saw `authorization`, and nor did ExtMcp |
| The person, on `tools/list` and `tools/call` | Both or neither every time. Keycloak's map: the intake agent's token, none; Maya's, her seeded `sub`; `idtyp` `app` or an empty `sub`, none. Entra's map: a person's, their `oid`; an Agent ID's or an app's, or an empty `oid`, none |
| Removal on the target | The processor read `auro_approval_token` on `tools/call`, and the stub saw the header on no method. Without it, the stub saw the header on `initialize`, `tools/list` and `ping` |
| Canaries | No argument, approval token, person's claim, `sid` or token in the access log or the spans. A `tools/call` line holds the method, target, tool name and `auro.*` |
| A timeout | `policies.http.requestTimeout`. With 500 ms and a 3-second stub, the list and the call were refused at 510 ms. Without it, both waited 3 seconds and went through |
| Down or erroring | Refused in under 50 ms, as JSON-RPC error `-32603` "guardrail check failed", and the stub got no `tools/call` |
| No case system | With the name unresolved or nothing listening, `initialize` with a token on `/mcp` gets HTTP 500 and JSON-RPC `-32603` "failed to send message". On `/`, as a stripped path would arrive, it gets 404 "route not found". With no token both get 401, so a 401 can't show the path was kept |

## Data changes

None. The tools, rules and identities are AURO-107's, AURO-8's and AURO-118's seed rows.

## Test strategy

**Locked tests** (`/tests-from-plan`, by the plan's reviewer), in Go under `tests/acceptance/auro-114-mcp-route/`, black box, needing Docker. They import nothing new.

- **Files.** Both config files: the MCP listener's check equals the model listener's, it has no `extAuthz`, `llm.gateways` and `mcp.gateways` each name one listener, and the route, target and processor are as decided, with the person's expressions equal to the model listener's after normalising spaces and quotes.
- **Compose.** `docker compose config` on the laptop's file publishes exactly `127.0.0.1:4000` and `127.0.0.1:4002`, and `coolify.yaml` publishes nothing.
- **The end-to-end stack.** AURO-8's, with the pinned gateway running a copy of the shipped `config.yaml` with AURO-7's stubbed provider changes, and one more container: **the stub case system**, the test's own MCP server at `case-system:8090`, which offers the three tools and records each request's method, tool and headers. It stands in for AURO-117's server.
- **Tokens.** AURO-8's "a valid token" for the intake agent. **Maya through the Applicant helper:** `azp` `applicant-helper`, with `sid`, and `sub` `a0000000-0000-4000-8000-000000000001`, the subject the seed gives `maya.chen`. **An unknown agent:** a valid token whose `azp` no identity names.

The end-to-end scenarios can't pass until AURO-8, AURO-18, AURO-19, AURO-25 with #234 and AURO-107 with #233 are on `develop`, and `extmcp` is registered.

**Unit tests:** none. This change adds no Go.

**Walkthroughs**, by Thahsan, each from a written script:

- **On a laptop**, with AURO-117's server: the intake agent's list, `search_cases`, `send_case_file`, `update_case`, the Authorizer stopped, and the decision rows.
- **On DAE**, after the merge, from the `connect` container on the stack's network, as AURO-7's DAE walkthrough did.
- **On UAT**, by AURO-122 since 18 Nov: Maya in Teams with the Applicant helper and the demo's three cue-card prompts. Each row names `maya.chen`. Before approvals, `update_case` is refused as `unavailable`.
- **"Agent sees only permitted tools"**, AURO-25's criterion, which AURO-107 handed here (#368): on the laptop, the intake agent's list holds all three tools, including `send_case_file`, which #234 lists so its deny is recorded, and an unknown agent's list is empty (task 1.6).

**By hand before each sub PR:** AURO-7's `TestTheLaptopsConfigIsTheShippedConfigWithLocalTargets`, because both files gain the same lines, and AURO-8's config and local-stack tests, to see which fail only because of the second listener.

## Non-functional requirements

- **Performance.** A `tools/list` asks `Preview` once per tool, three here, and a `tools/call` asks `Decide` once. The spike measured the gateway's hop to a stub under 0.4 ms at p95. The Authorizer's budget is 50 ms at p95.
- **Security.**
  - **Failing closed:** an Authorizer that's down, erroring or slower than 500 ms hides the list and refuses the call (`failClosed`). A missing identity value refuses in `extmcp`.
  - **The token:** strict mode, one issuer and audience, as on the model route. It never reaches ExtMcp or the case system, and a locked scenario checks the stub never sees an `authorization` header.
  - **The public listener on UAT:** only `/mcp` on 4002 is routed. The model listener, and the admin, stats and readiness ports, are never published.
  - **Unchecked methods:** `initialize`, `ping` and notifications reach the case system unchecked, and carry no tool. AURO-117 offers no prompts or resources, which ExtMcp wouldn't check.
  - **The case system:** it has no authentication of its own. On UAT only the gateway reaches it. On DAE, Coolify's predefined network lets other resources reach it (TM-AZ-1). It holds only fictional data.
  - **Threat model:** TM-GW-1 for the MCP listener, as AURO-8 closes it for the model listener.
- **Privacy.** No tool argument, result, token or person's claim in a log line or span (ADR-022). The decision row names the tool and the person's principal ID, never an argument. Locked scenarios look for canaries.
- **Accessibility.** N/A, because there's no UI.

## Rollout and rollback

- **Laptops.** `make down && make up`. The route answers at `127.0.0.1:4002/mcp` once AURO-117's service is in `compose.yaml`. Until then a `tools/list` fails, because the target can't be reached.
- **DAE.** The next deploy. Nothing is published, and the walkthrough runs from inside.
- **UAT.** AURO-122's, since 18 Nov: its tasks 2.1 and 2.2 probe the path and Copilot Studio's client, then, after both final PRs and on `release-0.2.0`, which takes this change and AURO-122 by cherry-pick (ADR-003), the `/mcp` path and "Keep paths as-is" in Coolify, the Applicant helper's MCP tool and connection, and the walkthrough.
- **Rollback.** Remove the `mcp` block and the listener, or revert the final PR and deploy. On UAT, remove the `/mcp` path first, so nothing outside reaches the listener while the revert deploys. Deleting the Applicant helper's MCP tool stops its calls.

## Observability

- **Logs:** each MCP request's access log line carries AURO-8's `auro.issuer` and `auro.subject`, and never `jwt.sub` or `jwt.oid`, because `frontendPolicies.logging` covers every listener. Task 0.1 found no argument on a `tools/call` line.
- **Decisions:** every `tools/call` that reaches `Decide` is a row, with entry point `gateway`, the tool and the person acted for. A `tools/list` writes none (AURO-25).
- **Refusals:** a call missing an identity value logs `extmcp.refused` (AURO-25). One the Authorizer can't decide is `unavailable`, unrecorded, logged by AURO-18.
- **Alerts:** none new.

## Risks

- **Resolved: the order with AURO-8.** AURO-8 landed on 16 Nov (#293), with its demo-tenant and UAT steps moved to AURO-122 on 15 Nov, so group 1 starts once `develop` is merged in.
- **High: the demo's flow needs other changes first.** AURO-8, AURO-18, AURO-19 and AURO-25 landed by 16 Nov, and AURO-117 on 18 Nov (#348). AURO-107's final PR (#368) was approved on 18 Nov. On UAT also AURO-122, AURO-123, the demo tenant (AURO-78), and the Applicant helper, which Piyal builds. Mitigation: the intake agent proves the route on a laptop and DAE, and is the fallback at the gate on Mon 23 Nov.
- **Medium: Coolify and a path.** Whether Coolify routes `/mcp` on one name to a second port without stripping it is unchecked. Its source strips a domain's path unless "Path prefixes" is "Keep paths as-is", and our host's version may differ. AURO-122's task 2.1 checks both settings first, with a throwaway echo server on UAT, because this change reaches UAT only on a frozen branch after the final PR (ADR-003). The fourth name is the fallback.
- **Medium: Copilot Studio's MCP client.** Copilot Studio wasn't in the spike. AURO-122's task 2.2 probes it with stateless mode and v1.7.0's Streamable HTTP on UAT before 20 Nov, with no authentication. The sign-in through the connector app is first seen in AURO-122's group 5, after both final PRs. Stateful mode is the fallback: an amendment to this change after 2.2, a new change after group 5.
- **Low: error responses skip ExtMcp** (agentgateway#4245). An upstream error reaches the agent unfiltered. No tool can be called through one.

**If this is wrong, how we'd know.** Before merge, the locked scenarios fail. On a laptop, the intake agent's list should hold the three tools and an unknown agent's none. On UAT, if Maya's list is empty, check the Applicant helper's identity, then Maya's, from AURO-76's seed and UAT's values. If every call is `forbidden` by `vendor-agents-act-for-a-person`, the person isn't named, so check the connection uses end-user credentials and the claim map is Entra's. If `send_case_file` is missing, #234 isn't on `develop`.

## Stop and amend, specific to this plan

- Task 0.1 shows the MCP listener can't run `jwtAuth` without `extAuthz`, or model routes answer on 4002 with `llm.gateways` set.
- The person's two values reach `extmcp` as anything but both or neither.
- The bearer token or an argument reaches the case system's headers, or an argument, token or person canary reaches a log line or span.
- Coolify can't route `/mcp` to port 4002 on the gateway's name. The fallback is the fourth name.
- AURO-117 needs a different service name, port, path or tool names.
- AURO-122's task 2.2 shows Copilot Studio can't use a stateless MCP listener.

## Alternatives considered

- **MCP on the model listener.** Rejected. `extAuthz` would refuse every MCP request (decision 1).
- **A fourth DNS name on UAT.** Rejected for now by Thahsan on 13 Nov, and kept as the fallback.
- **Stripping the token on the route.** Rejected. #213 showed it hides the token from the processor.
- **An API key from Copilot Studio.** Rejected. It names only the agent, and the demo needs the person (the script's decision 2).
- **Building the case system's server here.** Rejected by Thahsan on 13 Nov. AURO-117 keeps it, to this plan's contract.

## I'm not sure about

From Thahsan, 13 Nov 2026:

- **The pending reason.** ExtMcp's refusal reaches the agent as a tool result holding only the reason text (ADR-018). Whether Copilot Studio's model passes "a Finance lead must approve" to Maya faithfully, rephrases it or drops it is only seen on UAT. The reason's words come from the rule, so they should read well when quoted.
- **Retrying without a token.** Copilot Studio can't send `x-auro-approval-token`, so the pending beat's retry rests on AURO-30 amending ADR-024. This route stays token-agnostic: it passes a token when a client sends one, and changes nothing whichever way AURO-30 goes.
