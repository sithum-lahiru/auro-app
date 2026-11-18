# Console

## MODIFIED Requirements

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
