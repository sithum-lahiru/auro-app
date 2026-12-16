## ADDED Requirements

### Requirement: The agent list

`GET /api/v1/agents` SHALL answer a page of the active agents and vendor agents, ordered by key, then id, keyless last. `externalId` SHALL be the subject of the earliest identity, by `created_at`, then `id`. `source` SHALL keep only the sources it names.

Unmarked scenarios are locked, sent through `api.NewHandler` against Postgres seeded with `demo/northwind/seed.sql`. Rows a scenario adds are its own.

#### Scenario: Northwind's agents

- **WHEN** an auditor lists the agents with no parameters
- **THEN**
  - the items with a key are exactly the seed's active agents and vendor agents with a key, read from the database at test time, in key order, and every item with no key comes after them
  - `applicant-helper`, `intake-agent` and `m365-copilot` are among them
  - `applicant-helper` is a `vendor_agent` named "Applicant helper", with source `seeded` and owner Jordan Blake, a `person`
  - `intake-agent` is an `agent` with owner Maya Chen
  - `m365-copilot` has no `owner`
  - no item is a `person` or an `app`

#### Scenario: an agent Auro has seen that nobody declared

- **WHEN** the test adds an active observed `vendor_agent` with no key and no name, first seen at a known time, with two identities whose subjects are `client-b` and then, created a second later, `client-c`
- **THEN** its item comes after every item with a key, with no `key`, no `displayName` and no `owner`, `externalId` `client-b`, source `observed`, and `firstSeenAt` the known time

#### Scenario: retired agents stay out

- **WHEN** the test adds a retired agent with the key `old-intake-agent`
- **THEN** no item has the key `old-intake-agent`, with or without a `source`

#### Scenario: filtered by source

- **WHEN** the test adds an observed agent, and the auditor lists with `source=observed`, then with `source=declared&source=seeded`
- **THEN** the first page holds the observed agent and no item whose source isn't `observed`; the second holds `applicant-helper`, `intake-agent` and `m365-copilot` and no item whose source is `observed`

#### Scenario: following the cursor across the keyless agents

- **WHEN** the test adds 120 active observed agents with no key, and the auditor lists with `limit=50`, then follows `nextCursor` until it's absent
- **THEN** the pages hold every agent from the unpaged list exactly once, in the same order, the keyed ones first, and only the last page has no `nextCursor`

#### Scenario: a page that ends on the last keyed agent

- **WHEN** the test adds one observed agent with no key, and the auditor lists with `source=seeded&source=observed` and `limit` set to the number of active seeded agents and vendor agents with a key, read from the database at test time, then follows `nextCursor`
- **THEN** the first page is exactly those keyed agents, in key order, and the second holds the observed agent, with no repeats

#### Scenario: a cursor from another list

- **WHEN** the auditor lists the agents with a `nextCursor` from `GET /api/v1/policies`, and then lists the policies with a `nextCursor` from the agents
- **THEN** each response is 400 with a `Problem` of type `invalid-request`, and no items

### Requirement: The MCP server list

`GET /api/v1/mcp-servers` SHALL answer a page of the active systems in `registry.resource` that have at least one active tool with a `registry.tool` row, ordered by key, then id, with the ones that have no key last. `toolCount` SHALL count those tools. `owner` SHALL be the system's `owner_id`'s principal, and absent when it has none.

#### Scenario: Northwind's MCP servers

- **WHEN** an auditor lists the MCP servers
- **THEN** the one item is `case-system`, named "Case system", with source `seeded`, `toolCount` 3, and owner Jordan Blake; `hr-payroll` and `northwind-m365` aren't listed

#### Scenario: only the tools with a route count

- **WHEN** the test retires `case-system.update-case`, and adds to `case-system` an active tool resource with no `registry.tool` row
- **THEN** `case-system`'s `toolCount` is 2

#### Scenario: a system with no routed tool, and a retired one

- **WHEN** the test adds an active system whose only tool has no `registry.tool` row, and a retired system with an active routed tool
- **THEN** neither is listed

#### Scenario: following the cursor across the MCP servers

- **WHEN** the test adds 60 active systems, each with one active routed tool, a third of them with no key, and the auditor lists with `limit=25`, then follows `nextCursor` until it's absent
- **THEN** the pages hold every system from the unpaged list exactly once, in the same order, the keyed ones first, and only the last page has no `nextCursor`

### Requirement: Key-and-id cursors are opaque and checked

`internal/page` SHALL turn a position in a list ordered by a key that may be absent, then by id, into an opaque cursor and back, and SHALL refuse anything it didn't make.

#### Scenario: a round trip (unit test)

- **WHEN** a `KeyIDCursor` with a key, and then one with no key, is turned into a string and parsed
- **THEN** each result has the same key, or none, and the same id, and the string is base64url with no padding

#### Scenario: refused input (unit test)

- **WHEN** `ParseKeyID` gets an empty string, text that isn't base64url, a `KeyCursor`'s string, a `Cursor`'s string, or `kid:` followed by anything but a UUID
- **THEN** it returns `ErrInvalid`

## MODIFIED Requirements

### Requirement: Who reads the rules, agents and MCP servers

`GET /api/v1/rules`, `GET /api/v1/rules/{key}`, `GET /api/v1/agents` and `GET /api/v1/mcp-servers` SHALL require a console session, and SHALL be readable by `admin` and `auditor` only. Until a ticket serves an operation, it SHALL answer 503 `unavailable` to those roles, before any query. AURO-16 serves the agents and MCP servers.

#### Scenario: no session

- **WHEN** any of the four operations is called without a session cookie
- **THEN** the response is 401 with a `Problem` of type `no-session`, and no data

#### Scenario: an approver

- **WHEN** a session whose only role is `approver` calls `GET /api/v1/rules`, `GET /api/v1/rules/case-files-stay-in-the-agency`, `GET /api/v1/agents` or `GET /api/v1/mcp-servers`
- **THEN** each response is 403 with a `Problem` of type `no-role`

#### Scenario: the readers before the operations are served (unit test)

- **WHEN** a session with only the `admin` role, and then one with only `auditor`, calls `GET /api/v1/rules` and `GET /api/v1/rules/case-files-stay-in-the-agency`
- **THEN** each response is 503 with a `Problem` of type `unavailable`

#### Scenario: the readers once agents and MCP servers are served

- **WHEN** a session with only the `admin` role, and then one with only `auditor`, calls `GET /api/v1/agents` and `GET /api/v1/mcp-servers`
- **THEN** each response is 200 with a page

#### Scenario: the role table has no leftovers (unit test)

- **WHEN** `TestEveryOperationHasARole` runs
- **THEN** it passes, the four operations' entries name `admin` and `auditor`, and no entry names an empty `roles` slice
