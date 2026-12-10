# intake-agent-client Specification

## Purpose
The Northwind intake agent's demo client (AURO-150, AURO-122 decision 5): four commands, `search`, `send`, `update` and `retry`, each one MCP tool call through the gateway's `/mcp` route, as the intake agent alone or, with `AURO_ACT_FOR=person`, for a person who signs in to it, through the device grant on Keycloak or a browser sign-in on Entra (AURO-20, ADR-035). Each says in plain words what Auro did and fails loudly on anything else. Its settings come only from the environment, and it prints or logs nothing identifying. It's the demo client's, not part of Auro, and no service imports it.

## Requirements

### Requirement: The client runs the demo's three beats as the intake agent

The client SHALL run each beat as one MCP `tools/call` through the gateway's `/mcp` route, after an `initialize` it sends itself. It SHALL send back `Mcp-Session-Id` when the gateway sets one. With `AURO_ACT_FOR` unset or empty, it SHALL use the intake agent's own token and act for no person. With `AURO_ACT_FOR` `person`, it SHALL use the delegated token of the person who signs in to it (ADR-035), and never its own.

#### Scenario: the handshake (unit test)

- **WHEN** `search` runs against a fake gateway that answers `initialize` with `Mcp-Session-Id` `session-canary-41`
- **THEN** the fake receives `initialize`, `notifications/initialized` and `tools/call` for `search_cases` with `{"query": "A-1042"}`, in that order, each with the bearer token, and the last two with `Mcp-Session-Id` `session-canary-41`

#### Scenario: the notification's answer (unit test)

- **WHEN** `search` runs against a fake gateway that answers `notifications/initialized` with HTTP 400 and a JSON-RPC error
- **THEN** the client still sends the `tools/call`, and the beat prints the tool's text

#### Scenario: a stateless gateway (unit test)

- **WHEN** `search` runs against a fake gateway that sets no `Mcp-Session-Id`
- **THEN** no request carries `Mcp-Session-Id`, and the beat prints the tool's text

#### Scenario: acting alone is unchanged (unit test)

- **WHEN** `search` runs with `AURO_TOKEN_SOURCE` `keycloak` and `AURO_ACT_FOR` unset, then set to the empty string
- **THEN** each run sends one client-credentials request to `KEYCLOAK_TOKEN_URL`, sends nothing to `KEYCLOAK_DEVICE_URL`, and prints no sign-in prompt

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

The client SHALL take its settings only from the environment. It SHALL never print or log any token, the client secret, the tenant or client ID, the certificate's path, a device code, or the subject or name of the person who signs in. A missing setting SHALL stop it before any request, naming the setting. When it acts for a person through Keycloak, the only sign-in values it SHALL print are the verification URL and the user code, once, on standard error. Through Entra, it SHALL print only the line saying a browser window has opened.

#### Scenario: canaries (unit test)

- **WHEN** each command runs, allowed, refused, pending and with a failing token endpoint, with the token `token-canary-7c1d`, the secret `secret-canary-2e8a`, the client ID `client-canary-5b3f`, the certificate path `/tmp/cert-canary-9d4e.pem` and, for `retry`, `AURO_APPROVAL_ID` `3f6aca7a-0000-4000-8000-00000ca7a3f6`, which has an approval ID's shape so `retry` sends it
- **THEN** `retry` sends that ID as `x-auro-approval-token`, and no canary appears in standard output, standard error or the captured logs, except `AURO_APPROVAL_ID` where the gateway's reply itself carries it

#### Scenario: canaries when acting for a person (unit test)

- **WHEN** each command runs with `AURO_ACT_FOR` `person`, once with `AURO_TOKEN_SOURCE` `keycloak` against a fake Keycloak that issues the device code `device-canary-3a7f`, the user code `WDJB-MJHT` and the verification URL `http://127.0.0.1:8081/realms/auro/device`, and once with `entra` against a fake browser credential, each issuing the person's token `person-canary-6e0b`, whose `sub` and `oid` are `subject-canary-1f9a` and whose `name` is `Name Canary`, with the secret `secret-canary-2e8a` and the client ID `client-canary-5b3f`
- **THEN** on Keycloak, standard error shows the verification URL and `WDJB-MJHT` once each, and neither appears in standard output or the captured logs, and on Entra, standard error shows only the browser line
- **AND** none of `device-canary-3a7f`, `person-canary-6e0b`, `subject-canary-1f9a`, `Name Canary`, `secret-canary-2e8a` or `client-canary-5b3f` appears in standard output, standard error or the captured logs

#### Scenario: a missing setting (unit test)

- **WHEN** `AURO_TOKEN_SOURCE` is `entra` and `INTAKE_AGENT_CLIENT_ID` is empty
- **THEN** the client names `INTAKE_AGENT_CLIENT_ID`, sends no request and exits 2

#### Scenario: a missing setting for a person (unit test)

- **WHEN** `AURO_ACT_FOR` is `person` and, in turn, `AURO_TOKEN_SOURCE` is `keycloak` with `KEYCLOAK_DEVICE_URL` empty, then `entra` with `AURO_GATEWAY_PERSON_SCOPE` empty, then `AURO_ACT_FOR` is `maya.chen`
- **THEN** each run names `KEYCLOAK_DEVICE_URL`, `AURO_GATEWAY_PERSON_SCOPE` or `AURO_ACT_FOR` in turn, sends no request and exits 2

### Requirement: The beats run against a real gateway

The three beats SHALL run against a real gateway with each environment's own token source, and each decided call SHALL be recorded with actor `intake-agent` and no person.

#### Scenario: on a laptop stack (walkthrough)

- **WHEN** on a laptop stack (`make up`, `make db-reset`), with the Keycloak token, the presenter runs `search`, `send` and `update`, Jordan approves in the console's inbox, and the presenter runs `retry`
- **THEN** the beats print allowed, refused naming `case-files-stay-in-the-agency`, pending, then allowed, and the console's decisions show actor `intake-agent` with no person: `allow` on `case-system.search-cases`, `deny` on `case-system.send-case-file`, and `pending` then `allow` on `case-system.update-case`

#### Scenario: on UAT (walkthrough)

- **WHEN** on UAT, after AURO-122's tasks 5.1, 5.2 and 5.3, the same with the Entra certificate token, and Jordan approves on UAT
- **THEN** the same results and rows, and the intake agent app still lists no secret

### Requirement: The client acts for a person who signs in to it

With `AURO_ACT_FOR` `person`, the client SHALL get the person's token as the intake agent's own client, before its first request to the gateway: on Keycloak through the device grant (RFC 8628), and on Entra through a browser sign-in with PKCE and a `http://localhost` redirect, never the device code or the password grant. It SHALL keep the token in memory for the one command, and write it nowhere. A sign-in that doesn't end in a token SHALL be a setup failure.

#### Scenario: Keycloak's device grant (unit test)

- **WHEN** `search` runs with `AURO_TOKEN_SOURCE` `keycloak` and `AURO_ACT_FOR` `person`, against a fake Keycloak whose device endpoint answers the device code `device-canary-3a7f`, the user code `WDJB-MJHT`, a verification URL, `interval` 1 and `expires_in` 600, and whose token endpoint answers `authorization_pending` once, then the token `person-canary-6e0b`
- **THEN** the fake's device endpoint receives one form request with `client_id` `intake-agent` and the secret
- **AND** its token endpoint receives two requests, each with `grant_type` `urn:ietf:params:oauth:grant-type:device_code`, that device code, the client ID and the secret, and no client-credentials request, and the client waits at least the `interval`, 1 second, before each
- **AND** the fake gateway's `tools/call` carries `person-canary-6e0b` as its bearer token, and the beat prints the tool's text

#### Scenario: the IdP asks the client to slow down (unit test)

- **WHEN** the fake token endpoint answers `slow_down`, then the token
- **THEN** the client waits at least 6 seconds, the `interval` plus 5, before the second token request, as RFC 8628 says

#### Scenario: no one finishes the sign-in (unit test)

- **WHEN** the fake token endpoint answers `expired_token`, then, in a second run, `access_denied`, then, in a third whose device endpoint answers `expires_in` 3, `authorization_pending` to every poll
- **THEN** each run prints "The sign-in for a person didn't finish.", sends nothing to the gateway, never says "Auro refused this call", and exits 2
- **AND** the third run stops polling once 3 seconds have passed

#### Scenario: Entra's browser sign-in (unit test)

- **WHEN** `search` runs with `AURO_TOKEN_SOURCE` `entra`, `AURO_ACT_FOR` `person`, `AURO_GATEWAY_PERSON_SCOPE` `api://gateway-canary/Gateway.CallForUser`, `AURO_GATEWAY_SCOPE` unset, and `INTAKE_AGENT_CERTIFICATE` naming a file that doesn't exist, with a fake browser credential
- **THEN** the fake is built with the tenant and client IDs and a timeout of 120 seconds, asked once for `api://gateway-canary/Gateway.CallForUser`, and the browser line reaches standard error before it's asked
- **AND** the client never opens the certificate's path, and the fake gateway's `tools/call` carries the fake's token

#### Scenario: no browser to sign in with (unit test)

- **WHEN** `search` runs as in "Entra's browser sign-in", with a fake browser credential that fails as if no browser could open, then, in a second run, as if 120 seconds passed with no sign-in
- **THEN** each run prints "The sign-in for a person didn't finish.", sends nothing to the gateway, never says "Auro refused this call", and exits 2

### Requirement: The beats run for a person against a real gateway

The four commands SHALL run for a person who signs in, against a real gateway with each environment's IdP. Each decided call SHALL be recorded with actor `intake-agent` and the person who signed in, with the same results as when it acts alone.

#### Scenario: on a laptop stack, for Maya (walkthrough)

- **WHEN** on a laptop stack (`make up`, `make db-reset`), with Keycloak's realm imported from this change's file, `AURO_TOKEN_SOURCE` `keycloak` and `AURO_ACT_FOR` `person`, the presenter runs `search`, `send` and `update`, signing in as `maya.chen` at each prompt, Jordan approves in the console's inbox, and the presenter runs `retry` and signs in as Maya again
- **THEN** the beats print allowed, refused naming `case-files-stay-in-the-agency`, pending, then allowed
- **AND** the console's decisions show actor `intake-agent` acting for Maya Chen: `allow` on `case-system.search-cases`, `deny` on `case-system.send-case-file`, and `pending` then `allow` on `case-system.update-case`

#### Scenario: on UAT, for Maya (walkthrough)

- **WHEN** on UAT, with the demo tenant's intake agent app set up as `deploy/entra/README.md` says, the same runs with `AURO_TOKEN_SOURCE` `entra`, signing in with Maya's demo-tenant account in the browser window that opens, and Jordan approves on UAT
- **THEN** the same results and rows, each naming Maya as the person acted for
- **AND** the intake agent app still lists no secret, and its public client flows are off
