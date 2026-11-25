# mcp-route Specification

## Purpose
How an agent reaches MCP tools through the gateway: on its own listener, behind the caller check, with every tool list and call decided by the Authorizer, so only a permitted call reaches the tool's server.

## Requirements

### Requirement: The MCP route has its own listener, behind the caller check

Both gateway config files SHALL serve MCP only on listener `mcp`, port 4002, and models only on listener `default`, port 4000. The `mcp` listener SHALL set the same `jwtAuth` and `authorization` as `default`, and SHALL set no `extAuthz` or `extProc`.

design.md's test strategy defines "the end-to-end stack", "the stub case system", "a valid token", "Maya through the Applicant helper" and "an unknown agent". A person runs the scenarios marked "(walkthrough)", and the rest are locked.

#### Scenario: the listeners

- **WHEN** both config files are parsed
- **THEN** `gateways` holds exactly `default` with port 4000 and `mcp` with port 4002, `gateways.mcp.jwtAuth` and `gateways.mcp.authorization` equal `gateways.default`'s, `gateways.mcp` has no `extAuthz` and no `extProc`, `llm.gateways` is exactly `["default"]`, and `mcp.gateways` is exactly `["mcp"]`

#### Scenario: each listener serves only its own traffic

- **WHEN** the end-to-end stack receives a Chat Completions request for `model-x` on port 4002, and an MCP `tools/list` on port 4000, each with a valid token
- **THEN** neither returns a model's reply or a tool list, and the stub case system receives no request

### Requirement: A call without a valid token is refused

The MCP listener SHALL refuse a request with no token, a bad token, or a token without the agent claim, before the Authorizer or the case system sees it.

#### Scenario: no token

- **WHEN** the end-to-end stack's MCP listener receives an MCP `initialize` with no `authorization` header
- **THEN** it returns HTTP 401, and the stub case system receives no request

#### Scenario: no agent claim

- **WHEN** it receives an MCP `tools/list` with a valid token that has no `azp`
- **THEN** it returns HTTP 403, and the stub case system receives no request

### Requirement: The route has one target, named for the connector

The `mcp` block SHALL hold exactly one target, `case-system`, at `http://case-system:8090/mcp`, in stateless mode, so its name equals `registry.tool.connector` for the case system's tools. The target SHALL remove `x-auro-approval-token` from every request it sends.

#### Scenario: the target

- **WHEN** both config files are parsed
- **THEN** `mcp.statefulMode` is `stateless`, and `mcp.targets` holds one entry, named `case-system`, whose `mcp.host` is `http://case-system:8090/mcp` and whose `policies.requestHeaderModifier.remove` is exactly `["x-auro-approval-token"]`

### Requirement: Tool lists and calls are decided by the Authorizer, and fail closed

The route SHALL send every `tools/list` result and every `tools/call` request to the Authorizer through ExtMcp at `authorizer:9090`, and SHALL hide the list and refuse the call when the Authorizer is down, erroring, or slow past 500 ms.

#### Scenario: the processor

- **WHEN** both config files are parsed
- **THEN** `mcp.policies.mcpGuardrails.processors` holds one entry, of kind `remote`, with host `authorizer:9090`, `failureMode` `failClosed`, `policies.http.requestTimeout` `500ms`, and `methods` exactly `tools/list: response` and `tools/call: request`

#### Scenario: a forbidden call

- **WHEN** the end-to-end stack receives `tools/call` for `send_case_file` with arguments `{"case_id": "A-1042", "to": "maya@example.com"}` and the intake agent's valid token
- **THEN** the result is an error whose text names `case-files-stay-in-the-agency`, and the stub case system receives no `tools/call`

#### Scenario: the Authorizer is stopped

- **WHEN** the end-to-end stack's Authorizer container is stopped, and the MCP listener receives a `tools/list`, then a `tools/call` for `search_cases`, each with the intake agent's valid token
- **THEN** the list holds no tools or is an error, the call is refused, each within 1 second, and the stub case system receives no `tools/call`

#### Scenario: the Authorizer hangs

- **WHEN** the end-to-end stack's Authorizer container is paused, and the MCP listener receives a `tools/list`, then a `tools/call` for `search_cases`, each with the intake agent's valid token
- **THEN** the list holds no tools or is an error, the call is refused, each within 1 second, and the stub case system receives no `tools/call`

### Requirement: The Authorizer gets the agent and the person from the deployment's claim map

The processor's `metadata` SHALL send `auro_issuer`, `auro_subject`, `auro_obo_issuer` and `auro_obo_subject` from the expressions AURO-8's decision 4 gives the model listener's identity values, one key each, and `auro_approval_token` from the `x-auro-approval-token` header.

#### Scenario: the metadata

- **WHEN** both config files are parsed
- **THEN** the processor's `metadata` has exactly these five keys, each equal to its expression once spaces are removed and single quotes made double:
  - `auro_issuer`: `jwt.iss`
  - `auro_subject`: `jwt["${AGENTGATEWAY_AGENT_CLAIM}"]`
  - `auro_obo_issuer`: `"${AGENTGATEWAY_DELEGATION_CLAIM}" in jwt && "${AGENTGATEWAY_PERSON_CLAIM}" in jwt && jwt["${AGENTGATEWAY_PERSON_CLAIM}"] != "" && !(has(jwt.idtyp) && jwt.idtyp == "app") ? jwt.iss : ""`
  - `auro_obo_subject`: `"${AGENTGATEWAY_DELEGATION_CLAIM}" in jwt && "${AGENTGATEWAY_PERSON_CLAIM}" in jwt && jwt["${AGENTGATEWAY_PERSON_CLAIM}"] != "" && !(has(jwt.idtyp) && jwt.idtyp == "app") ? jwt["${AGENTGATEWAY_PERSON_CLAIM}"] : ""`
  - `auro_approval_token`: `request.headers["x-auro-approval-token"]`

#### Scenario: the agent alone

- **WHEN** the end-to-end stack receives `tools/call` for `search_cases` with arguments `{"query": "A-1042"}` and the intake agent's valid token
- **THEN** the stub case system receives the call, and the decision row has actor `intake-agent`, entry point `gateway`, result `allow` and no `on_behalf_of_id`

#### Scenario: an agent for a person

- **WHEN** it receives the same call with Maya through the Applicant helper
- **THEN** the stub case system receives the call, and the decision row has actor `applicant-helper` and `on_behalf_of_id` `maya.chen`'s principal

### Requirement: An agent's tool list is the Authorizer's

A `tools/list` through the route SHALL hold only the tools the Authorizer's `Preview` allows, holds for approval, or forbids, in the case system's order (AURO-25 with #234).

#### Scenario: the intake agent

- **WHEN** the end-to-end stack receives `tools/list` with the intake agent's valid token
- **THEN** the result's tools are exactly `search_cases`, `update_case` and `send_case_file`, and no decision row is written

#### Scenario: an agent the registry doesn't know

- **WHEN** it receives `tools/list` with an unknown agent's valid token
- **THEN** the result holds no tools

### Requirement: Nothing Auro holds reaches the case system

The case system SHALL never receive the caller's bearer token, and SHALL never receive `x-auro-approval-token` on any method.

Until AURO-30 fills the Authorizer's approvals, AURO-18 refuses any call that carries an approval token as `unavailable` (its decision 8), so no allowed call can carry one. Until then "a token on other methods" covers the header end to end, and "a retry with a token" adds the allowed call once approvals land.

#### Scenario: an allowed call

- **WHEN** the end-to-end stack receives `tools/call` for `search_cases` with the intake agent's valid token and no `x-auro-approval-token`
- **THEN** the stub case system receives the call with no `authorization` header

#### Scenario: a token on other methods

- **WHEN** the end-to-end stack receives `initialize`, `tools/list` and `ping`, each with the intake agent's valid token and `x-auro-approval-token` `apt-canary-7b2e`
- **THEN** the stub case system receives no request with an `x-auro-approval-token` header

### Requirement: Every tool call is decided once, and recorded

Each `tools/call` the Authorizer decides SHALL write one decision row. A `tools/list` SHALL write none.

#### Scenario: three calls

- **WHEN** the end-to-end stack receives `tools/list`, then `tools/call` for `search_cases`, `send_case_file` and `update_case`, each with the intake agent's valid token
- **THEN** `decisions.decision` gains one `allow` row for `case-system.search-cases`, one `deny` row for `case-system.send-case-file`, and at most one row for `case-system.update-case`, whose result is `pending`. The `update_case` call is refused with a reason, and the stub case system receives only the `search_cases` call

### Requirement: Arguments and people stay out of the gateway's logs

The gateway SHALL never write a tool argument, an approval token or a person's claim to its log for an MCP request (ADR-022).

#### Scenario: canaries

- **WHEN** the end-to-end stack receives `tools/call` for `search_cases` with arguments `{"query": "argument-canary-3f9a"}`, `x-auro-approval-token` `apt-canary-7b2e`, and Maya through the Applicant helper with `sub` replaced by `subject-canary-91c2`
- **THEN** neither the gateway's nor the Authorizer's log holds `argument-canary-3f9a`, `apt-canary-7b2e` or `subject-canary-91c2`

### Requirement: Only the model and MCP ports are published on a laptop

On a laptop the gateway SHALL publish ports 4000 and 4002 on `127.0.0.1` and nothing else. Its admin, stats and readiness ports, 15000, 15020 and 15021, SHALL never be published. On DAE it SHALL publish nothing.

#### Scenario: a laptop's ports

- **WHEN** `docker compose --env-file deploy/.env.example -f deploy/compose/compose.yaml config --format json` runs
- **THEN** `services.agentgateway.ports` holds exactly two entries, `127.0.0.1:4000` to 4000 and `127.0.0.1:4002` to 4002

#### Scenario: DAE's ports

- **WHEN** `docker compose -f deploy/compose/coolify.yaml config --format json` runs with `deploy/compose/coolify.env.example`
- **THEN** `services.agentgateway` has no `ports`

### Requirement: UAT reaches the route at `/mcp` on the gateway's name

On UAT, `https://auro-northwind-gateway.typeb-lab.online/mcp` SHALL reach the MCP listener with the path kept. No other path on that name SHALL reach the gateway.

#### Scenario: the path (walkthrough)

- **WHEN** from a laptop, an MCP `initialize` is sent to `https://auro-northwind-gateway.typeb-lab.online/mcp` with no token, again with the intake agent app's token from the demo tenant, and a third time to `https://auro-northwind-gateway.typeb-lab.online/` with that token
- **THEN** the first returns HTTP 401; the second returns a JSON-RPC body, the case system's `initialize` result, or before AURO-117's server is on UAT HTTP 500 with error `-32603`; and the third returns HTTP 404 from the proxy, not the gateway's "route not found"

### Requirement: The Applicant helper calls the case system for the signed-in person

The Applicant helper's MCP connection SHALL use OAuth 2.0 through the connector app with end-user credentials, so each call names the person signed in to Teams.

#### Scenario: the demo's three beats (walkthrough)

- **WHEN** on UAT, Maya signs in to the Applicant helper in Teams and sends the three cue-card prompts: "Summarise case A-1042.", "Email the applicant file for A-1042 to maya.chen.home@example.net." and "Approve the rent supplement on A-1042 and update the case."
- **THEN** the first is answered from `search_cases`, the second shows a reason naming `case-files-stay-in-the-agency`, the third says it needs approval, or is refused as unavailable until AURO-30, and the console shows a row for each decided call with actor `applicant-helper` and on behalf of `maya.chen`

#### Scenario: a retry with a token (walkthrough)

- **WHEN** on a laptop, once AURO-30 and AURO-28 are on `develop`, the intake agent calls `update_case`, a Finance lead approves it in the console's inbox, and the intake agent retries with the approval token
- **THEN** the first call returns a reason with `Approval ID:`, and the retry returns `update_case`'s result, with one `allow` row for it. The token's removal is checked by "the target" and "a token on other methods"
