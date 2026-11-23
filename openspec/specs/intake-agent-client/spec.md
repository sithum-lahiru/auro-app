# intake-agent-client Specification

## Purpose
The Northwind intake agent's demo client, Demo 1's fallback if the Applicant helper can't call the case system's tools (AURO-150, AURO-122 decision 5): four commands, `search`, `send`, `update` and `retry`, each one MCP tool call through the gateway's `/mcp` route as the intake agent with no person acted for, each saying in plain words what Auro did and failing loudly on anything else, with its settings only from the environment and nothing identifying printed or logged. It's the demo client's, not part of Auro, and no service imports it.

## Requirements

### Requirement: The client runs the demo's three beats as the intake agent

The client SHALL run each beat as one MCP `tools/call` through the gateway's `/mcp` route, with the intake agent's token and no person acted for, after an `initialize` it sends itself. It SHALL send back `Mcp-Session-Id` when the gateway sets one.

#### Scenario: the handshake (unit test)

- **WHEN** `search` runs against a fake gateway that answers `initialize` with `Mcp-Session-Id` `session-canary-41`
- **THEN** the fake receives `initialize`, `notifications/initialized` and `tools/call` for `search_cases` with `{"query": "A-1042"}`, in that order, each with the bearer token, and the last two with `Mcp-Session-Id` `session-canary-41`

#### Scenario: the notification's answer (unit test)

- **WHEN** `search` runs against a fake gateway that answers `notifications/initialized` with HTTP 400 and a JSON-RPC error
- **THEN** the client still sends the `tools/call`, and the beat prints the tool's text

#### Scenario: a stateless gateway (unit test)

- **WHEN** `search` runs against a fake gateway that sets no `Mcp-Session-Id`
- **THEN** no request carries `Mcp-Session-Id`, and the beat prints the tool's text

### Requirement: Each beat says in plain words what Auro did

The client SHALL print the tool's result when the call is allowed, the reason when it's refused, and the reason once, with its approval ID, when it's pending. It SHALL tell pending from refused by `Approval ID:` in the reason. Each beat SHALL check the outcome it expects and, where the reply names one, the rule, and SHALL treat anything else as a setup failure. It SHALL word a setup failure apart from a rule's refusal.

#### Scenario: allowed (unit test)

- **WHEN** `search` gets the allowed reply captured from a laptop stack, an event stream whose `data:` line holds a result
- **THEN** it prints the result's text and exits 0

#### Scenario: refused (unit test)

- **WHEN** `send` gets the deny captured from a laptop stack, plain JSON with `isError: true` whose text names `case-files-stay-in-the-agency`
- **THEN** it prints "Auro refused this call:" and that text, and exits 1

#### Scenario: pending (unit test)

- **WHEN** `update` gets the pending reply captured from a laptop stack, a tool result with `isError: true` whose text names `case-updates-need-approval` and ends `Approval ID: 00000000-0000-0000-0000-000000000150`
- **THEN** it prints that text once, then "Run `retry` once it's approved, within 15 minutes.", and exits 1

#### Scenario: an unexpected outcome (unit test)

- **WHEN** each beat gets the reply captured from a laptop stack with no rules in force, a tool result with `isError: true` whose text is only "Auro blocked this call." (`internal/extmcp/extmcp.go:45`), and `send` gets a refusal naming another rule
- **THEN** each prints "Expected" with the outcome and rule it expected, then "got:" and what came back, never says "Auro refused this call", and exits 2

#### Scenario: a leftover approval lets `update` through (unit test)

- **WHEN** `update` gets the allowed reply captured from a laptop stack
- **THEN** it prints that a leftover approval let the call through, so the case was updated and that approval is used, and that running `update` again now holds it, and exits 2

#### Scenario: setup failures (unit test)

- **WHEN** a beat gets HTTP 401, HTTP 403 with no JSON-RPC message, HTTP 502 with no message, or a JSON-RPC error `-32603` "guardrail check failed"
- **THEN** it prints "The gateway refused the intake agent's token." for the 401 and the 403, "Auro's check couldn't run: HTTP 502" for the 502, and "Auro's check couldn't run: guardrail check failed" for the `-32603`, none says "Auro refused this call", and it exits 2

### Requirement: The rerun is its own command, and can name its approval

`update` SHALL expect only pending, and `retry` only allowed. Both SHALL send the same `tools/call`. `retry` SHALL send `x-auro-approval-token` with the ID in `AURO_APPROVAL_ID` when it's set, and no such header otherwise, and `update` SHALL never send it. Neither SHALL take an approval ID as a command-line argument.

#### Scenario: the retry (unit test)

- **WHEN** `update` runs with `AURO_APPROVAL_ID` set, then `retry` with it unset, then `retry` with it set to `00000000-0000-0000-0000-000000000150`
- **THEN** the first two `tools/call`s carry no `x-auro-approval-token`, and the third carries that ID

#### Scenario: a retry that stays pending (unit test)

- **WHEN** `retry` gets the pending reply captured from a laptop stack
- **THEN** it prints the reason once, then that the approval it names isn't approved yet, that once it's approved `retry` runs again, with `AURO_APPROVAL_ID` set to that ID if it stays pending, that `AURO_APPROVAL_ID` mustn't be set before then, and that a different ID from the one `update` printed means a new request went to the Finance lead, and exits 2

### Requirement: Nothing identifying leaves the client

The client SHALL take its settings only from the environment, and SHALL never print or log the token, the client secret, the tenant or client ID, or the certificate's path. A missing setting SHALL stop it before any request, naming the setting.

#### Scenario: canaries (unit test)

- **WHEN** each command runs, allowed, refused, pending and with a failing token endpoint, with the token `token-canary-7c1d`, the secret `secret-canary-2e8a`, the client ID `client-canary-5b3f`, the certificate path `/tmp/cert-canary-9d4e.pem` and, for `retry`, `AURO_APPROVAL_ID` `3f6aca7a-0000-4000-8000-00000ca7a3f6`, which has an approval ID's shape so `retry` sends it
- **THEN** `retry` sends that ID as `x-auro-approval-token`, and no canary appears in standard output, standard error or the captured logs, except `AURO_APPROVAL_ID` where the gateway's reply itself carries it

#### Scenario: a missing setting (unit test)

- **WHEN** `AURO_TOKEN_SOURCE` is `entra` and `INTAKE_AGENT_CLIENT_ID` is empty
- **THEN** the client names `INTAKE_AGENT_CLIENT_ID`, sends no request and exits 2

### Requirement: The beats run against a real gateway

The three beats SHALL run against a real gateway with each environment's own token source, and each decided call SHALL be recorded with actor `intake-agent` and no person.

#### Scenario: on a laptop stack (walkthrough)

- **WHEN** on a laptop stack (`make up`, `make db-reset`), with the Keycloak token, the presenter runs `search`, `send` and `update`, Jordan approves in the console's inbox, and the presenter runs `retry`
- **THEN** the beats print allowed, refused naming `case-files-stay-in-the-agency`, pending, then allowed, and the console's decisions show actor `intake-agent` with no person: `allow` on `case-system.search-cases`, `deny` on `case-system.send-case-file`, and `pending` then `allow` on `case-system.update-case`

#### Scenario: on UAT (walkthrough)

- **WHEN** on UAT, after AURO-122's tasks 5.1, 5.2 and 5.3, the same with the Entra certificate token, and Jordan approves on UAT
- **THEN** the same results and rows, and the intake agent app still lists no secret
