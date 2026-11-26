# console Specification

## Purpose
The console's three demo screens for Scene 5 (AURO-64, ADR-016, ADR-017): `/decisions`, labelled Audit trail, with filters and the open decision kept in the URL so a shared link opens the same view and a bad value falls back to the default; `/approvals`, an inbox by status where an admin or approver can approve or deny a pending approval (AURO-132); and `/evidence`, with a download for a ready pack. Every screen sits beside the mockup's sidebar (AURO-38): the built screens are links, the unbuilt ones are shown but disabled, and a person sees only what their roles can read, with the approvals waiting beside Approvals for the roles that can read the summary, and the organisation's name in the footer. `/` lands an approver on `/approvals`.

## Requirements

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

### Requirement: Decisions list

`/decisions` SHALL show a table with the columns Time, Who, Did what, Rule and Result. Who SHALL show the actor and, when present, "for" the on-behalf-of person. Result SHALL show Allowed, Blocked or Sent for approval, and Flagged or No issue for an observation, in text, not by colour alone. The screen SHALL show where each row came from, with vendor-neutral labels: Auro gateway, Live hook or Activity check. No label SHALL name a vendor (ADR-009).

#### Scenario: Scene 5's list

- **WHEN** an admin opens `/decisions` on the seeded database
- **THEN** rows from all three sources are listed, newest first, each with its rule key and reason

#### Scenario: load more

- **WHEN** an admin opens `/decisions` and the first page has a `nextCursor`
- **THEN** a Load more action appends the next page below the first, and the URL doesn't change

#### Scenario: an observation reads as flagged

- **WHEN** a Connect observation with `result` `deny` is listed
- **THEN** its Result reads "Flagged", not "Blocked"

### Requirement: Filters and selection live in the URL

The entry-point and result filters, and the selected decision, SHALL be search params on `/decisions`. A bad value SHALL fall back to the default, and defaults SHALL stay out of the URL (ADR-017). The cursor SHALL NOT be in the URL, so a reload starts at the first page (ADR-030).

#### Scenario: a shared link

- **WHEN** a colleague opens `/decisions?entryPoint=hook&result=deny&decision=<id>`
- **THEN** they see the same filtered list with the same decision open in the detail panel

#### Scenario: a bad value

- **WHEN** someone opens `/decisions?result=maybe`
- **THEN** the list shows all results, and the URL drops `result`

### Requirement: Decision detail

Selecting a row SHALL open a detail panel. It SHALL show who, acting for whom, the action and resource, the rule with its description and policy, the decision and reason, and the record's hash. For a pending decision it SHALL show the approval's status and expiry. For a corrected observation it SHALL show the earlier rows.

#### Scenario: the pending approval in context

- **WHEN** an admin selects the seeded pending decision
- **THEN** the panel shows "Sent for approval", and the approval's status and when it expires

### Requirement: Approvals inbox

`/approvals` SHALL list pending approvals with who asked, for whom, what action on which resource, which rule, and when it expires. The `admin`, `approver` and `auditor` roles SHALL see it. On the pending list, a session with the `admin` or `approver` role SHALL see Approve and Deny on each row. Each SHALL open a dialog with an optional note of up to 500 characters. On success the dialog SHALL close and the inbox SHALL refresh. On a refusal the dialog SHALL stay open, keep the note, and show the API Problem's `title`. A 409 or 404 SHALL refresh the inbox too, because the row is stale. An `auditor` with no other role SHALL see no buttons. The API enforces who may decide; the console only hides the buttons (AURO-132).

#### Scenario: an approver reads the inbox

- **WHEN** a signed-in approver opens `/approvals`
- **THEN** the pending approvals are listed, each with Approve and Deny buttons

#### Scenario: an admin reads the inbox

- **WHEN** a signed-in admin with only that role opens `/approvals`
- **THEN** the pending approvals are listed, each with Approve and Deny buttons

#### Scenario: an auditor reads the inbox

- **WHEN** a signed-in auditor with only that role opens `/approvals`
- **THEN** the pending approvals are listed, with no Approve or Deny buttons

#### Scenario: Jordan approves scene 4's approval

- **WHEN** `jordan.blake` selects Approve on scene 4's pending approval and confirms with no note
- **THEN** the console posts `{}` to its `approve`, the dialog closes, the approval is no longer in the pending list, and `/approvals?status=approved` lists it decided by Jordan Blake

#### Scenario: Jordan denies, with a note

- **WHEN** `jordan.blake` selects Deny, types "Add the case number first." and confirms
- **THEN** the console posts `{"note": "Add the case number first."}` to its `deny`, the approval is no longer in the pending list, and `/approvals?status=denied` lists it

#### Scenario: the note is capped

- **WHEN** an approver types more than 500 characters in the note
- **THEN** the field holds 500, and its count says 500 of 500

#### Scenario: a refusal shows the Problem's title

- **WHEN** the API answers 403 `not-an-approver`, 409 `already-decided` or 409 `expired`
- **THEN** the dialog stays open with the note kept, and shows that Problem's `title`

#### Scenario: decided elsewhere first

- **GIVEN** the dialog is open on a pending approval that Teams has since decided
- **WHEN** the approver confirms and the API answers 409 `already-decided`
- **THEN** the dialog shows that title, the inbox refetches, and once the dialog closes the approval is no longer in the pending list

#### Scenario: the session ended

- **WHEN** the API answers 401 to a decision
- **THEN** the dialog stays open with the note kept, and says the session ended, with a way to sign in

#### Scenario: no buttons on other statuses

- **WHEN** an approver opens `/approvals?status=approved`
- **THEN** no row has Approve or Deny

### Requirement: Evidence packs

`/evidence` SHALL list packs with their period, status and date. A `ready` pack SHALL have a Download action.

#### Scenario: download the demo pack

- **WHEN** an admin selects Download on the seeded pack
- **THEN** the browser saves the file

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
