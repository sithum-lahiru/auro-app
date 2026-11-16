# console Specification

## Purpose
The console's three demo screens for Scene 5 (AURO-64, ADR-016, ADR-017): `/decisions`, with filters and the open decision kept in the URL so a shared link opens the same view and a bad value falls back to the default; `/approvals`, a read-only inbox by status; and `/evidence`, with a download for a ready pack. The frame links the screens a person's roles can read, and `/` lands an approver on `/approvals`. Approve and Deny come with AURO-125.

## Requirements

### Requirement: The demo screens

The console SHALL have three screens, `/decisions`, `/approvals` and `/evidence`, reached from links in the session frame. `/` SHALL redirect to `/approvals` for a session whose only role is `approver`, and to `/decisions` otherwise. Each screen SHALL show the loading, empty, error and denied states (ADR-017). The denied and error states SHALL show the API Problem's `title`, read through `shared/services/api-error.ts`.

#### Scenario: the frame

- **WHEN** a signed-in admin opens `/`
- **THEN** the browser lands on `/decisions`, and links to Decisions, Approvals and Evidence are visible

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

`/approvals` SHALL list pending approvals with who asked, for whom, what action on which resource, which rule, and when it expires. The `admin`, `approver` and `auditor` roles SHALL see it. The inbox SHALL be read-only, with no Approve or Deny buttons for any role. They come with a follow-up ticket, once T-004's operation is on `develop`.

#### Scenario: an approver reads the inbox

- **WHEN** a signed-in approver opens `/approvals`
- **THEN** the pending approvals are listed, with no Approve or Deny buttons

#### Scenario: an auditor reads the inbox

- **WHEN** a signed-in auditor with only that role opens `/approvals`
- **THEN** the pending approvals are listed, with no Approve or Deny buttons

### Requirement: Evidence packs

`/evidence` SHALL list packs with their period, status and date. A `ready` pack SHALL have a Download action.

#### Scenario: download the demo pack

- **WHEN** an admin selects Download on the seeded pack
- **THEN** the browser saves the file
