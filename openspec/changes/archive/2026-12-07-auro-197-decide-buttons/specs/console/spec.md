## MODIFIED Requirements

### Requirement: Approvals inbox

`/approvals` SHALL list approvals in a table with the columns Who, Request, Status and Waiting, under the tabs of "The approval tabs". Who SHALL show the actor and, when present, "for" the on-behalf-of person. Request SHALL read as an order: a call to a resource with a name SHALL read as that name, and any other action as its verb, the word between when it has one, and its resource, such as "Write to Case system". Status SHALL read Needs approval, Approved, Denied, Expired or Cancelled, in text. Waiting SHALL show how long the approval waited: for a pending one, from its request to now; for an approved or denied one, to its decision; for an expired one, to its expiry; and with no end, as for a cancelled one or a decided one with no `decidedAt`, "—". Waiting's title SHALL give when the approval was asked, and when it was decided or expired. The `admin`, `approver` and `auditor` roles SHALL see it. Selecting a row SHALL open the approval's panel beside the table. When the session has the `admin` or `approver` role, the approval's `canDecide` is true, and its `expiresAt` hasn't passed by the panel's clock, the panel SHALL show an optional note of up to 500 characters, "Deny with reason" and Approve. On success the panel SHALL close and the inbox SHALL refresh. On a refusal the panel SHALL stay open, keep the note, and show the API Problem's `title`. A 409 or 404 SHALL refresh the inbox too, because the row is stale. Anyone else SHALL see no note and no buttons. The API enforces who may decide; the console only hides the buttons (AURO-132).

#### Scenario: an approver reads the inbox

- **WHEN** a signed-in approver opens `/approvals` and selects a pending approval whose `canDecide` is true
- **THEN** the pending approvals are listed, and the panel has the note, "Deny with reason" and Approve

#### Scenario: an admin reads the inbox

- **WHEN** `maya.chen`, an admin outside Finance leads, opens `/approvals` and selects scene 4's pending approval, whose `canDecide` is false for her
- **THEN** the pending approvals are listed, and the panel shows the approval with no note and no buttons, and its Approver reads Finance leads

#### Scenario: an auditor reads the inbox

- **WHEN** a signed-in auditor with only that role opens `/approvals` and selects a pending approval whose `canDecide` is false and `approverGroup` Finance leads
- **THEN** the pending approvals are listed, and the panel shows the approval with no note and no buttons, and its Approver reads Finance leads

#### Scenario: Jordan approves scene 4's approval

- **WHEN** `jordan.blake` selects scene 4's pending approval, and selects Approve in its panel with no note
- **THEN** the console posts `{}` to its `approve`, the panel closes, the approval is no longer on the Waiting tab, and the Decided tab lists it as Approved, and its panel says Jordan Blake decided it

#### Scenario: Jordan denies, with a note

- **WHEN** `jordan.blake` types "Add the case number first." in the panel's note and selects "Deny with reason"
- **THEN** the console posts `{"note": "Add the case number first."}` to its `deny`, the approval is no longer on the Waiting tab, and the Decided tab lists it as Denied

#### Scenario: the note is capped

- **WHEN** an approver types more than 500 characters in the panel's note
- **THEN** the field holds 500, and its count says 500 of 500

#### Scenario: a refusal shows the Problem's title

- **WHEN** the API answers 403 `not-an-approver`, 409 `already-decided` or 409 `expired`
- **THEN** the panel stays open with the note kept, and shows that Problem's `title`

#### Scenario: decided elsewhere first

- **GIVEN** the panel is open on a pending approval that Teams has since decided
- **WHEN** the approver selects Approve and the API answers 409 `already-decided`
- **THEN** the panel shows that title with no buttons, the inbox refetches, and once the panel closes the approval is no longer on the Waiting tab

#### Scenario: the session ended

- **WHEN** the API answers 401 to a decision
- **THEN** the panel stays open with the note kept, and says the session ended, with a way to sign in

#### Scenario: no buttons on other statuses

- **WHEN** an approver opens the Decided tab and selects an approval
- **THEN** the panel has no note and no buttons

#### Scenario: the pool member sees the buttons (unit test)

- **WHEN** Jordan Blake, with the `approver` role, selects scene 4's approval, with `canDecide` true and `approverGroup` Finance leads
- **THEN** the panel has the note, "Deny with reason" and Approve, and its Approver reads Finance leads

#### Scenario: a pool member without a deciding role (unit test)

- **WHEN** a session whose only role is `auditor` selects a pending approval whose `canDecide` is true
- **THEN** the panel has no note and no buttons

#### Scenario: a deciding role outside the pool (unit test)

- **WHEN** a session with the `admin` and `approver` roles selects a pending approval whose `canDecide` is false and `approverGroup` Finance leads
- **THEN** the panel has no note and no buttons, and its Approver reads Finance leads

#### Scenario: the table's columns (unit test)

- **GIVEN** scene 4's approval, requested 9 minutes ago
- **WHEN** an approver opens `/approvals`
- **THEN** its row reads Applicant helper for Maya Chen, "Update a case", Needs approval and "9 min"

#### Scenario: a write's request (unit test)

- **WHEN** an approval asks to write to the system Case system, and another asks to call a tool with no name
- **THEN** the first one's Request reads "Write to Case system", and the second one's reads "Call" and the tool's id

#### Scenario: a decided row's wait (unit test)

- **GIVEN** an approval requested on 24 Nov at 10:39 and approved at 10:41
- **WHEN** the Decided tab lists it on 30 Nov
- **THEN** its Waiting reads "2 min", and its title reads "Asked 24 Nov, 10:39 · decided 24 Nov, 10:41"

#### Scenario: an expired row's wait (unit test)

- **GIVEN** an approval requested on 24 Nov at 10:39 that expired a day later, with no `decidedAt`
- **WHEN** the Decided tab lists it on 30 Nov
- **THEN** its Waiting reads "1 day", and its title reads "Asked 24 Nov, 10:39 · expired 25 Nov, 10:39"

#### Scenario: a cancelled row (unit test)

- **WHEN** the All tab lists a cancelled approval with no `decidedAt`
- **THEN** its Waiting reads "—"

#### Scenario: focus after a decision (unit test)

- **WHEN** an approver approves the first of two pending approvals from its panel
- **THEN** the panel closes, and focus is on the row that is now first

## ADDED Requirements

### Requirement: The approval panel's approver

The approval panel's list SHALL have an Approver row after Action and Resource, reading the `approverGroup`'s display name, or its key when it has none. Everyone who opens the panel SHALL see it, on every status. With no `approverGroup`, the row SHALL be left out.

#### Scenario: a group with no display name (unit test)

- **WHEN** someone selects an approval whose `approverGroup` has the key `finance-leads` and no display name
- **THEN** its Approver reads finance-leads

#### Scenario: an approval from before the group was kept (unit test)

- **WHEN** someone selects an approval with no `approverGroup`
- **THEN** the panel has no Approver row

#### Scenario: Maya on scene 4 (walkthrough)

- **WHEN** Maya Chen opens scene 4's approval on UAT, and runs step 11's `fetch` to its `approve` from the same window
- **THEN** the panel has no buttons and its Approver reads Finance leads, and the `fetch` logs `403 not-an-approver`

### Requirement: A pending approval past its expiry

A pending approval whose `expiresAt` has passed by the panel's clock SHALL show "Expired" with the time in place of when it expires, and no note or buttons, until the registry reports its status. A decision already saving SHALL keep its buttons, whatever the clock says.

#### Scenario: past its expiry, still pending (unit test)

- **WHEN** someone selects an approval whose status is pending and whose `expiresAt` passed a minute ago, with `canDecide` true from the last poll
- **THEN** the panel shows "Expired" with the time, "Nobody can decide it now.", and no note or buttons

#### Scenario: the clock passes the expiry mid-save (unit test)

- **GIVEN** an approver has selected Approve, and the decision is saving
- **WHEN** the panel's clock passes the approval's `expiresAt`
- **THEN** the buttons stay, and focus stays on Approve
