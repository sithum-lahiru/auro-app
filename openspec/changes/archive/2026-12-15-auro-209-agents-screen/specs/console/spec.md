## ADDED Requirements

### Requirement: The Agents and MCP servers screen

`/agents` SHALL show the registry in one grid, "Agents and MCP servers", under a heading of the same name, with the columns Name, Type, Owner and Tools. Its row groups SHALL be Agents, from `GET /api/v1/agents` with `source` `declared` and `seeded`, then MCP servers, from `GET /api/v1/mcp-servers`. Each group SHALL load, page and fail on its own, with its state or Load more as a row in the grid (ADR-017). The page SHALL have no Register or Block action.

#### Scenario: the agents (unit test)

- **WHEN** an admin opens `/agents` and the agent list answers an agent "Intake assistant" owned by "Northwind intake team", and a vendor agent with no display name, key `applicant-helper` and no owner
- **THEN**
  - the request names `source` `declared` and `seeded`
  - the grid "Agents and MCP servers" has the columns Name, Type, Owner and Tools
  - the Agents group's rows read "Intake assistant", Agent, "Northwind intake team", no tools and "applicant-helper", Vendor agent, "No owner", no tools

#### Scenario: the MCP servers (unit test)

- **WHEN** the MCP server list answers "Case system", with 3 tools and no owner
- **THEN** the MCP servers group, below the Agents group, has one row reading "Case system", MCP server, "No owner", 3

#### Scenario: more than a page (unit test)

- **WHEN** the agent list's first page has a `nextCursor`
- **THEN** the Agents group's Load more asks again with that cursor and the same `source`, appends the rows to the Agents group, above the MCP servers group, and moves focus to the first new row

#### Scenario: an empty registry (unit test)

- **WHEN** the agent list and the MCP server list each answer no items
- **THEN** each group shows its empty row, and neither shows an error

#### Scenario: not served yet (unit test)

- **WHEN** the agent list answers 503 with a `Problem` titled "This list isn't served yet.", and the MCP server list answers rows
- **THEN** the Agents group shows that title with Try again, and the MCP servers group still shows its rows

#### Scenario: an approver opens Agents (unit test)

- **WHEN** a session whose only role is `approver` opens `/agents`
- **THEN** the page shows the denied state naming admin and auditor, makes no request to `/api/v1/agents` or `/api/v1/mcp-servers`, and shows no grid

#### Scenario: a direct load

- **WHEN** a signed-in admin loads `/agents` directly, with both lists stubbed
- **THEN** the heading "Agents and MCP servers" shows beside the sidebar, with Agents and MCP current, and both of the grid's groups have rows

#### Scenario: the seeded registry (walkthrough)

- **WHEN** an admin opens `/agents` on the seeded database, after AURO-16 serves the operations
- **THEN** Agents lists Northwind's agents and vendor agents with their owners, and MCP servers lists the case system with its tools

### Requirement: How the registry names its entries

On `/agents`, an agent's name SHALL be its display name, then its key, then its external id, then "Unnamed agent". A server's name SHALL be its display name, then its key, then "Unnamed server". An owner SHALL be the owner's display name, or "No owner". Type SHALL read "Agent", "Vendor agent" or "MCP server", and no label SHALL name a vendor (ADR-009).

#### Scenario: names and owners fall back (unit test)

- **WHEN** the agent list answers an agent with no display name, key or external id, and the MCP server list a server with no display name or key
- **THEN** they read "Unnamed agent" and "Unnamed server", each with "No owner"

### Requirement: Found, not registered

`/agents` SHALL show a card "Found, not registered" below the grid. It SHALL list `GET /api/v1/agents` with `source` `observed`: the agents Auro has seen that nobody declared. Its columns SHALL be Name, Type and First seen. It SHALL load, page and fail on its own, like the grid's groups. This requirement depends on decision 3 of the 10 Dec sprint plan, and comes out by amendment if that decision says no.

#### Scenario: an agent found but not registered (unit test)

- **WHEN** the observed list answers one agent with no display name or key, external id `finance-faq-bot`, first seen on 2 Dec 2026 at 09:14
- **THEN**
  - the request names only `source` `observed`
  - the grid "Found, not registered" has the columns Name, Type and First seen
  - its row reads "finance-faq-bot", Agent, and the date and time in the console's format

#### Scenario: nothing found (unit test)

- **WHEN** the observed list answers no items
- **THEN** the card reads "Every agent Auro has seen is registered.", with no table

#### Scenario: the found list fails (unit test)

- **WHEN** the observed list answers 500 and the other two lists answer rows
- **THEN** the card shows the error state with Try again, and both of the grid's groups still show their rows

### Requirement: The Rules and Microsoft placeholders

`/rules` and `/microsoft` SHALL show the mockup's layout and its fictional Northwind content, hard-coded in the console, until their real screens replace them. The pages SHALL make no API request of their own. The frame's requests are unchanged. Every button and filter on them SHALL be disabled. A session without the admin or auditor role SHALL see the denied state, naming those roles.

#### Scenario: the Rules page (unit test)

- **WHEN** an admin opens `/rules`
- **THEN** the heading reads "Rules", the table's columns are Rule, Source and Used in, with rules 2, 14, 15 and 31, and a card beside the table shows Rule 2 and its three policies

#### Scenario: the Microsoft page (unit test)

- **WHEN** an admin opens `/microsoft`
- **THEN** the heading reads "Microsoft", and the page shows the live decisions with one Blocked and one Allowed, and one Flagged interaction

#### Scenario: no request (unit test)

- **WHEN** an admin opens each of the two pages
- **THEN** the page's container makes no request, and every button on the page is disabled

#### Scenario: an approver opens a placeholder (unit test)

- **WHEN** a session whose only role is `approver` opens `/rules` or `/microsoft`
- **THEN** the page shows the denied state naming admin and auditor, and no table

#### Scenario: a direct load

- **WHEN** a signed-in admin loads `/rules` and `/microsoft` directly
- **THEN** each shows its heading beside the sidebar, with its own item current

## MODIFIED Requirements

### Requirement: The demo screens

The console SHALL have six screens, `/overview`, `/decisions`, `/approvals`, `/policies`, `/agents` and `/evidence`, and two placeholder screens, `/rules` and `/microsoft`, all reached from the sidebar. The sidebar SHALL label `/decisions` "Audit trail", and that screen's heading SHALL read "Audit trail". `/` SHALL redirect to `/approvals` for a session whose only role is `approver`, and to `/overview` otherwise. Each of the six screens SHALL show the loading, empty, error and denied states (ADR-017). A screen that needs a role the session lacks MAY show its denied state from the session's roles, before any request, naming the roles it needs. Otherwise the denied and error states SHALL show the API Problem's `title`, read through `shared/services/api-error.ts`.

#### Scenario: the frame

- **WHEN** a signed-in admin opens `/`
- **THEN** the browser lands on `/overview`, the heading reads "Overview", and the sidebar's live links, the ones with an `href`, are Overview, Approvals, Audit trail, Policies, Rules, Agents and MCP, Microsoft and Evidence, in that order

#### Scenario: an approver's landing screen

- **WHEN** a signed-in approver with only that role opens `/`
- **THEN** the browser lands on `/approvals`

#### Scenario: the denied state

- **WHEN** a signed-in approver opens `/decisions`
- **THEN** the screen shows the denied state with the Problem's title, and no table

#### Scenario: the error state

- **WHEN** the decisions request fails with a 500
- **THEN** the screen shows the error state with the Problem's title and a retry action, and no raw error code

## REMOVED Requirements

### Requirement: Placeholder screens

**Reason**: `/agents` is a real screen now (AURO-209), so its placeholder scenario goes, and the requirement covers only `/rules` and `/microsoft`.

**Migration**: "The Rules and Microsoft placeholders" replaces it, with the same text and scenarios for the two remaining pages. "The Agents and MCP servers screen" covers `/agents`.
