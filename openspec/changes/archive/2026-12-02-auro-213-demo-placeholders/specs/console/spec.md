## MODIFIED Requirements

### Requirement: The demo screens

The console SHALL have five screens, `/overview`, `/decisions`, `/approvals`, `/policies` and `/evidence`, and three placeholder screens, `/rules`, `/microsoft` and `/agents`, all reached from the sidebar. The sidebar SHALL label `/decisions` "Audit trail", and that screen's heading SHALL read "Audit trail". `/` SHALL redirect to `/approvals` for a session whose only role is `approver`, and to `/overview` otherwise. Each of the five screens SHALL show the loading, empty, error and denied states (ADR-017). A screen that needs a role the session lacks MAY show its denied state from the session's roles, before any request, naming the roles it needs. Otherwise the denied and error states SHALL show the API Problem's `title`, read through `shared/services/api-error.ts`.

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

### Requirement: The sidebar

Every screen SHALL sit beside a sidebar with four groups, in this order: Platform (Overview, Insights, Approvals, Requests, Audit trail, Assist), Govern (Policies, Rules, Models), Catalogue (Catalogue, Agents and MCP, Microsoft, Vendor drift) and Spend and proof (Costs and keys, Evidence). Overview, Approvals, Audit trail, Policies, Rules, Agents and MCP, Microsoft and Evidence SHALL be live links, with an `href`.

#### Scenario: an admin's sidebar (unit test)

- **WHEN** an admin's session renders the frame
- **THEN** the four groups show all fifteen items in the order above, only Overview, Approvals, Audit trail, Policies, Rules, Agents and MCP, Microsoft and Evidence have an `href`, and the other seven have `aria-disabled="true"`

### Requirement: Unbuilt screens are disabled

Every sidebar item that isn't a live link SHALL be disabled: out of the tab order, marked `aria-disabled`, and with no tag such as "later".

#### Scenario: a disabled item (unit test)

- **WHEN** someone tabs through the sidebar's navigation
- **THEN** focus reaches Overview, Approvals, Audit trail, Policies, Rules, Agents and MCP, Microsoft and Evidence and no other item, and Insights has the `link` role, `aria-disabled="true"` and no `href`

## ADDED Requirements

### Requirement: Placeholder screens

`/rules`, `/microsoft` and `/agents` SHALL show the mockup's layout and its fictional Northwind content, hard-coded in the console, until their real screens replace them. The pages SHALL make no API request of their own. The frame's requests are unchanged. Every button and filter on them SHALL be disabled. A session without the admin or auditor role SHALL see the denied state, naming those roles.

#### Scenario: the Rules page (unit test)

- **WHEN** an admin opens `/rules`
- **THEN** the heading reads "Rules", the table's columns are Rule, Source and Used in, with rules 2, 14, 15 and 31, and a card beside the table shows Rule 2 and its three policies

#### Scenario: the Microsoft page (unit test)

- **WHEN** an admin opens `/microsoft`
- **THEN** the heading reads "Microsoft", and the page shows the live decisions with one Blocked and one Allowed, and one Flagged interaction

#### Scenario: the Agents and MCP servers page (unit test)

- **WHEN** an admin opens `/agents`
- **THEN** the heading reads "Agents and MCP servers", the registry lists its five entries with their owners, and "Found, not registered" lists two

#### Scenario: no request (unit test)

- **WHEN** an admin opens each of the three pages
- **THEN** the page's container makes no request, and every button on the page is disabled

#### Scenario: an approver opens a placeholder (unit test)

- **WHEN** a session whose only role is `approver` opens `/rules`, `/microsoft` or `/agents`
- **THEN** the page shows the denied state naming admin and auditor, and no table

#### Scenario: a direct load

- **WHEN** a signed-in admin loads `/rules`, `/microsoft` and `/agents` directly
- **THEN** each shows its heading beside the sidebar, with its own item current
