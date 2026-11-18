# case-system Specification

## Purpose
The Northwind Housing Agency's fictional case system: the upstream MCP server that AURO-114's gateway route reaches, with the tools Demo 1's three beats call. It's the demo client's system, not part of Auro, so it holds fictional cases only, sends nothing anywhere, logs no content, and only the stack's network reaches it (AURO-117).

## Requirements

### Requirement: The case system answers MCP to AURO-114's contract

The case system SHALL answer MCP over Streamable HTTP at `POST /mcp` on port 8090, statelessly and with no authentication of its own, and SHALL offer exactly the tools `search_cases`, `update_case` and `send_case_file`, and no prompts or resources.

#### Scenario: the tool list (unit test)

- **WHEN** `tools/list` is posted to `/mcp` with no session ID and no `initialize` before it
- **THEN** the answer is HTTP 200 with a JSON-RPC result listing exactly `search_cases`, `update_case` and `send_case_file`, and no `Mcp-Session-Id` header
- **AND** each tool, and each argument in its `inputSchema`, has design.md's description, and every argument is a required string

#### Scenario: HTTP/1.1 and h2c (unit test)

- **WHEN** `tools/list` is posted once over HTTP/1.1, and once through a client that speaks only HTTP/2 with prior knowledge
- **THEN** both answers are HTTP 200 with the three tools

#### Scenario: initialize offers tools only (unit test)

- **WHEN** `initialize` is posted to `/mcp` with `protocolVersion` `2025-03-26`, and again with none
- **THEN** the result's `capabilities` holds `tools` and nothing else, its `serverInfo` is `northwind-case-system`, version `1.0.0`, and its `protocolVersion` is `2025-03-26` the first time and `2025-06-18` the second

#### Scenario: a notification (unit test)

- **WHEN** `notifications/initialized` is posted to `/mcp`
- **THEN** the answer is HTTP 202 with no body

#### Scenario: methods it doesn't offer (unit test)

- **WHEN** `resources/list` or `prompts/list` is posted to `/mcp`
- **THEN** the answer is a JSON-RPC error with code `-32601`

#### Scenario: other paths and verbs (unit test)

- **WHEN** a `GET /mcp` and a `POST /other` are sent
- **THEN** the first answers 405 and the second 404

### Requirement: The tools act on fictional cases, and nothing leaves the server

The case system SHALL hold only fictional Northwind cases, including A-1042, in memory. `update_case` SHALL change only that memory, and `send_case_file` SHALL change nothing and open no connection.

#### Scenario: searching (unit test)

- **WHEN** `search_cases` is called with `query` `a-1042`
- **THEN** the result holds case A-1042 and `isError` is false

#### Scenario: updating, then a restart (unit test)

- **WHEN** `update_case` adds a note to A-1042, then `search_cases` finds A-1042, and then a new server is started and A-1042 is searched again
- **THEN** the first search shows the note, and the second doesn't

#### Scenario: an unknown case (unit test)

- **WHEN** `update_case` is called with `case_id` `Z-0000`
- **THEN** the result's `isError` is true

#### Scenario: sending sends nothing (unit test)

- **WHEN** `send_case_file` is called for A-1042, with the process's default HTTP transport replaced by one that fails the test if used
- **THEN** the result says the file was sent, `isError` is false, and the transport was never used

### Requirement: The case system logs no content

Each request SHALL log one line holding its JSON-RPC method, tool name, error flag and duration, and SHALL log no header, argument or result (ADR-022).

#### Scenario: a marked request (unit test)

- **WHEN** `update_case` is called with a note of `northwind-marker-note` and a header `X-Marker: northwind-marker-header`
- **THEN** exactly one log line names `tools/call` and `update_case`, and no log line holds either marker or the tool's answer

### Requirement: The case system runs on the stack's network only

`case-system` SHALL be a service in `compose.yaml`, `coolify.yaml` and `coolify.uat.yaml`, reachable at `http://case-system:8090/mcp`, with no `ports`, no `labels` and no `SERVICE_FQDN_*` or `SERVICE_URL_*` variable.

#### Scenario: the laptop stack (walkthrough)

- **WHEN** `docker compose -f deploy/compose/compose.yaml config` runs
- **THEN** `services.case-system` builds from `deploy/case-system/Dockerfile` with `pull_policy: build` and has no `ports`

#### Scenario: the Coolify files (walkthrough)

- **WHEN** `scripts/check-coolify-files.sh` runs after group 2
- **THEN** it exits 0, both files run `case-system` from the `auro-case-system` image at `IMAGE_TAG` with `pull_policy: always`, and neither has `ports`, `labels` or a `SERVICE_FQDN_`/`SERVICE_URL_` variable on it
