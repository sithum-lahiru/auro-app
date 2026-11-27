## MODIFIED Requirements

### Requirement: Approvals inbox

`/approvals` SHALL list approvals in a table with the columns Who, Request, Status and Waiting, under the tabs of "The approval tabs". Who SHALL show the actor and, when present, "for" the on-behalf-of person. Request SHALL show the action asked for and its resource. Status SHALL read Needs approval, Approved, Denied, Expired or Cancelled, in text. Waiting SHALL show how long ago the approval was requested. The `admin`, `approver` and `auditor` roles SHALL see it. Selecting a row SHALL open the approval's panel beside the table. For a pending approval, a session with the `admin` or `approver` role SHALL see an optional note of up to 500 characters, "Deny with reason" and Approve in the panel. On success the panel SHALL close and the inbox SHALL refresh. On a refusal the panel SHALL stay open, keep the note, and show the API Problem's `title`. A 409 or 404 SHALL refresh the inbox too, because the row is stale. An `auditor` with no other role SHALL see no note and no buttons. The API enforces who may decide; the console only hides the buttons (AURO-132).

#### Scenario: an approver reads the inbox

- **WHEN** a signed-in approver opens `/approvals` and selects a pending approval
- **THEN** the pending approvals are listed, and the panel has the note, "Deny with reason" and Approve

#### Scenario: an admin reads the inbox

- **WHEN** a signed-in admin with only that role opens `/approvals` and selects a pending approval
- **THEN** the pending approvals are listed, and the panel has the note, "Deny with reason" and Approve

#### Scenario: an auditor reads the inbox

- **WHEN** a signed-in auditor with only that role opens `/approvals` and selects a pending approval
- **THEN** the pending approvals are listed, and the panel shows the approval with no note and no buttons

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

#### Scenario: the table's columns (unit test)

- **GIVEN** scene 4's approval, requested 9 minutes ago
- **WHEN** an approver opens `/approvals`
- **THEN** its row reads Applicant helper for Maya Chen, "Call update_case", Needs approval and "9 min"

#### Scenario: focus after a decision (unit test)

- **WHEN** an approver approves the first of two pending approvals from its panel
- **THEN** the panel closes, and focus is on the row that is now first

## ADDED Requirements

### Requirement: The approval tabs

`/approvals` SHALL have three tabs: Waiting, the default, for pending approvals, Decided for the other four statuses, and All for all five. Decided and All SHALL ask through `statuses`, never with `status`. The tab SHALL be `tab` in the URL, with Waiting left out and a bad value falling back to it (ADR-017). Waiting SHALL show its count on every tab, from the first pending page at `limit=200`, or "200+" when that page has a `nextCursor`. Each tab SHALL have its own empty state.

#### Scenario: the Waiting count (unit test)

- **WHEN** the pending list's first page holds 2 approvals and no `nextCursor`
- **THEN** the Waiting tab shows 2, its accessible name is "Waiting, 2", and the console made one request to `/api/v1/approvals`

#### Scenario: more than 200 waiting (unit test)

- **WHEN** the pending list's first page at `limit=200` has a `nextCursor`
- **THEN** the Waiting tab shows "200+"

#### Scenario: the Decided tab (unit test)

- **WHEN** an approver selects Decided
- **THEN** the console asks for the approvals list with `statuses` approved, denied, expired and cancelled and no `status`, the URL is `/approvals?tab=decided`, and the Waiting tab still shows its count

#### Scenario: the All tab (unit test)

- **WHEN** someone opens `/approvals?tab=all`
- **THEN** the console asks for the approvals list with all five `statuses` and no `status`

#### Scenario: a tab the API can't serve yet (unit test)

- **WHEN** the Decided tab's request answers 503 `unavailable`
- **THEN** the tab shows the error state with the Problem's title and a retry, and selecting Waiting lists the pending approvals

#### Scenario: an old status link

- **WHEN** someone opens `/approvals?status=approved`
- **THEN** the screen opens on Waiting, and the URL is `/approvals`

#### Scenario: a bad tab

- **WHEN** someone opens `/approvals?tab=maybe`
- **THEN** the screen opens on Waiting, and the URL drops `tab`

#### Scenario: an empty tab (unit test)

- **WHEN** the Decided tab's list has no rows, and then the All tab's has none
- **THEN** Decided reads "No decided approvals", and All reads "No approvals"

### Requirement: The open approval follows the URL

The open approval SHALL be `approval` in the URL. Opening a row SHALL add a history entry, and closing the panel SHALL add another, as on `/decisions`, except that the close after a decision SHALL replace its entry. A tab change SHALL drop `approval`. Once the panel has found its approval among the rows, it SHALL stay on it until it's closed, even when the row leaves the list. An id that was never among the rows SHALL get a not-found state.

#### Scenario: a shared approval link

- **WHEN** a colleague opens `/approvals?approval=<id>` for an approval on the Waiting tab's first page
- **THEN** the panel is open on that approval

#### Scenario: an approval not in the list (unit test)

- **WHEN** someone opens `/approvals?approval=<id>` for an id that isn't among the loaded rows
- **THEN** the panel says the approval isn't in this list, and Close leaves `/approvals` with no `approval`

#### Scenario: the row leaves the list with the panel open (unit test)

- **GIVEN** the panel is open on a pending approval, with a note typed
- **WHEN** the list refetches without that row
- **THEN** the panel still shows the approval as Needs approval, with Approve, "Deny with reason" and the note

#### Scenario: a tab change closes the panel (unit test)

- **GIVEN** the panel is open on the Waiting tab
- **WHEN** someone selects Decided
- **THEN** the URL is `/approvals?tab=decided`, with no `approval`, and no panel is open

#### Scenario: Back closes the panel (unit test)

- **WHEN** someone opens a row's panel and then goes Back
- **THEN** the panel is closed, and the URL has no `approval`

#### Scenario: Back after a decision (unit test)

- **WHEN** an approver opens a pending approval's panel, approves it, and then goes Back
- **THEN** no panel is open, the URL has no `approval`, and nothing says the approval isn't in this list

### Requirement: The approval panel

The panel SHALL show the request, its status, acting for, the action, the resource and the rule, with when a pending approval expires, or who decided a decided one and when. For `admin` or `auditor` it SHALL show the identity check, from the pending decision's `identification`, and for anyone else it SHALL make no request for it. No label SHALL name a vendor (ADR-009), or say the note is recorded in the evidence log.

#### Scenario: scene 4 in the panel (unit test)

- **GIVEN** scene 4's approval, which expires in 23 hours
- **WHEN** an approver selects it
- **THEN** the panel shows "Call update_case", Needs approval, "Expires in 23 hours", acting for Maya Chen, the action Call, the resource update_case and the rule `case-updates-need-approval`, and the URL's `approval` is its id

#### Scenario: an admin sees the identity check (unit test)

- **WHEN** an admin selects scene 4's approval, and its pending decision's `identification` is `signed`
- **THEN** the panel shows "Identity verified"

#### Scenario: an approver sees no identity check (unit test)

- **WHEN** a session whose only role is `approver` selects scene 4's approval
- **THEN** the panel has no identity line, and the console makes no request to `/api/v1/decisions`

#### Scenario: a decided approval (unit test)

- **WHEN** someone selects an approval that Jordan Blake approved
- **THEN** the panel shows Approved, and that Jordan Blake decided it, with the time
