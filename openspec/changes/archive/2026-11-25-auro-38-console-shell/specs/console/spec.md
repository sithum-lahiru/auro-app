## MODIFIED Requirements

### Requirement: The demo screens

The console SHALL have three screens, `/decisions`, `/approvals` and `/evidence`, reached from the sidebar. The sidebar SHALL label `/decisions` "Audit trail", and that screen's heading SHALL read "Audit trail". `/` SHALL redirect to `/approvals` for a session whose only role is `approver`, and to `/decisions` otherwise. Each screen SHALL show the loading, empty, error and denied states (ADR-017). The denied and error states SHALL show the API Problem's `title`, read through `shared/services/api-error.ts`.

#### Scenario: the frame

- **WHEN** a signed-in admin opens `/`
- **THEN** the browser lands on `/decisions`, the heading reads "Audit trail", and the sidebar's live links, the ones with an `href`, are Approvals, Audit trail and Evidence, in that order

#### Scenario: an approver's landing screen

- **WHEN** a signed-in approver with only that role opens `/`
- **THEN** the browser lands on `/approvals`

#### Scenario: the denied state

- **WHEN** a signed-in approver opens `/decisions`
- **THEN** the screen shows the denied state with the Problem's title, and no table

#### Scenario: the error state

- **WHEN** the decisions request fails with a 500
- **THEN** the screen shows the error state with the Problem's title and a retry action, and no raw error code

## ADDED Requirements

### Requirement: The sidebar

Every screen SHALL sit beside a sidebar with four groups, in this order: Platform (Overview, Insights, Approvals, Requests, Audit trail, Assist), Govern (Policies, Rules, Models), Catalogue (Catalogue, Agents and MCP, Microsoft, Vendor drift) and Spend and proof (Costs and keys, Evidence). Approvals, Audit trail and Evidence SHALL be live links, with an `href`.

#### Scenario: an admin's sidebar (unit test)

- **WHEN** an admin's session renders the frame
- **THEN** the four groups show all fifteen items in the order above, only Approvals, Audit trail and Evidence have an `href`, and the other twelve have `aria-disabled="true"`

### Requirement: Unbuilt screens are disabled

Every sidebar item that isn't a live link SHALL be disabled: out of the tab order, marked `aria-disabled`, and with no tag such as "later".

#### Scenario: a disabled item (unit test)

- **WHEN** someone tabs through the sidebar's navigation
- **THEN** focus reaches Approvals, Audit trail and Evidence and no other item, and Overview has the `link` role, `aria-disabled="true"` and no `href`

### Requirement: The sidebar follows the roles

A sidebar item SHALL be hidden from a session whose roles can't read it, and a group with no item left SHALL be hidden too. Hiding enforces nothing: the API refuses.

#### Scenario: an approver's sidebar (unit test)

- **WHEN** a session whose only role is `approver` renders the frame
- **THEN** the sidebar shows only Platform's Approvals live link, with no count, and the console makes no request to `/api/v1/summary`

### Requirement: The waiting count

Approvals in the sidebar SHALL show the number of approvals waiting, from the summary, to a session that can read the summary. With no number to show, it SHALL show none, and no error.

#### Scenario: the waiting count (unit test)

- **WHEN** an auditor's session renders the frame and `/api/v1/summary` answers `approvalsWaiting: 3`
- **THEN** Approvals shows 3, and its accessible name reads "Approvals, 3 waiting"

#### Scenario: no count to show (unit test)

- **WHEN** `/api/v1/summary` answers 403, 500 or `approvalsWaiting: 0`
- **THEN** Approvals shows no count, and the sidebar shows no error

#### Scenario: the count after a decision (unit test)

- **WHEN** an admin approves or denies a pending approval
- **THEN** the console asks `/api/v1/summary` again, and Approvals shows the new count

### Requirement: The sidebar's footer

The sidebar's footer SHALL show the organisation name when the deployment has one, the signed-in person and their roles, and sign-out.

#### Scenario: the footer (unit test)

- **WHEN** `/api/v1/deployment` answers `organisationName: "Northwind Housing Agency"` for Maya Chen, an admin
- **THEN** the footer shows "Northwind Housing Agency", Maya Chen and admin, and a Sign out button

#### Scenario: no organisation name (unit test)

- **WHEN** `/api/v1/deployment` answers with no `organisationName`, or fails
- **THEN** the footer shows the person, their roles and Sign out, with no organisation line and no error
