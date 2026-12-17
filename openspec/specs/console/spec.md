# console Specification

## Purpose
The console's eight screens, six built and two placeholders (AURO-64, ADR-016, ADR-017): `/overview`, the day at a glance for an admin or auditor, with today's tiles against yesterday's, the oldest pending approval opened in the same panel as on `/approvals`, the newest decisions, the active policies and the newest evidence pack (AURO-39); `/decisions`, labelled Audit trail, with filters and the open decision kept in the URL so a shared link opens the same view and a bad value falls back to the default; `/approvals`, an inbox in three tabs, Waiting, Decided and All, where selecting an approval opens it in a panel beside the list, and an admin or approver approves or denies a pending one there (AURO-132, AURO-40); `/policies`, the policies in force with their counts, where selecting one opens its rules in a panel beside the table, kept in the URL (AURO-42); `/agents`, the registry's agents and MCP servers in one grid with a row group for each, read-only, and below it the agents Auro has seen but no one registered (AURO-209); and `/evidence`, with a download for a ready pack. Two more, `/rules` and `/microsoft`, are placeholders drawn from the mockup with its fictional Northwind content, hard-coded, with every control disabled, until AURO-165 and the Microsoft screen replace them (AURO-213). Every screen sits beside the mockup's sidebar (AURO-38): the built screens and the placeholders are links, the unbuilt ones are shown but disabled, and a person sees only what their roles can read, with the approvals waiting beside Approvals for the roles that can read the summary, and the organisation's name in the footer. `/` lands an admin or auditor on `/overview`, and an approver on `/approvals`.

## Requirements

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

### Requirement: Decisions list

`/decisions` SHALL show a table with the columns Time, Who, Did what, Entry point, Rule and Result, for the time range chosen: the last hour, 24 hours, 7 days or 30 days, and 30 days when none is chosen. Who SHALL show the actor and, when present, "for" the on-behalf-of person. Result SHALL show Allowed, Blocked or Sent for approval, and Flagged or No issue for an observation, in text, not by colour alone. Entry point SHALL show where each row came from, with vendor-neutral labels: Auro gateway, Live hook or Activity check. No label SHALL name a vendor (ADR-009).

#### Scenario: Scene 5's list

- **WHEN** an admin opens `/decisions` on the seeded database
- **THEN** rows from all three sources are listed, newest first, each with its rule key and reason

#### Scenario: load more

- **WHEN** an admin opens `/decisions` and the first page has a `nextCursor`
- **THEN** a Load more action appends the next page below the first, and the URL doesn't change

#### Scenario: an observation reads as flagged

- **WHEN** a Connect observation with `result` `deny` is listed
- **THEN** its Result reads "Flagged", not "Blocked"

#### Scenario: a shorter range (unit test)

- **WHEN** an admin picks 24 h at 14:00:30
- **THEN** the list is asked again with `from` 24 hours before 14:00:00, and no `to`, and loading more keeps that `from`

#### Scenario: a range left open (unit test)

- **WHEN** 1 h is picked at 09:00:30, and the tab regains focus at 12:00:10
- **THEN** the list is asked again with `from` 11:00:00 and no `to`, and the rows already shown stay on screen until the new ones arrive

#### Scenario: a focus in the same minute (unit test)

- **WHEN** 1 h is picked at 09:00:30, and the tab regains focus at 09:00:50
- **THEN** the list is asked again with the same `from`

#### Scenario: nothing in the range (unit test)

- **WHEN** 1 h is chosen and the list answers with no rows, and then 24 h
- **THEN** the empty state reads "Nothing in the last hour.", and then "Nothing in the last 24 hours.", and never "30 days"

#### Scenario: the default range (unit test)

- **WHEN** the screen opens with no `range`
- **THEN** the list is asked with no `from` and no `to`, so the API's 30 days apply, and 30 days is the range shown as chosen

#### Scenario: the header (unit test)

- **WHEN** an admin opens `/decisions`
- **THEN** the header's line names no vendor, and Export to SIEM is a disabled button

### Requirement: Filters and selection live in the URL

The time range, the entry-point and result filters, and the selected decision, SHALL be search params on `/decisions`. The range SHALL be `range`, one of `1h`, `24h`, `7d` and `30d`, and never a date. A bad value SHALL fall back to the default, and defaults SHALL stay out of the URL (ADR-017). The cursor SHALL NOT be in the URL, so a reload starts at the first page (ADR-030).

#### Scenario: a shared link

- **WHEN** a colleague opens `/decisions?entryPoint=hook&result=deny&decision=<id>`
- **THEN** they see the same filtered list with the same decision open in the detail panel

#### Scenario: a bad value

- **WHEN** someone opens `/decisions?result=maybe`
- **THEN** the list shows all results, and the URL drops `result`

#### Scenario: a shared link with a range (unit test)

- **WHEN** a colleague opens `/decisions?range=24h&result=deny`
- **THEN** 24 h is the range shown as chosen, the list is the blocked and flagged rows of the last 24 hours, and the URL is unchanged

#### Scenario: a bad range (unit test)

- **WHEN** someone opens `/decisions?range=2w`, and then `/decisions?range=30d`
- **THEN** each shows 30 days, and the URL drops `range`

### Requirement: Decision detail

Selecting a row SHALL open a detail panel. Its title SHALL be the decision's short id, the last eight characters of its id, so two decisions made together don't share one. It SHALL show the request (who, acting for whom, the action and resource), how the identity was checked, the rule matched with its key, description, policy and version, or that no rule matched, the answer and its reason, and when it was recorded, with the record's hash and whether it is chained to the previous record when the API gives them. No label SHALL name a vendor (ADR-009). For a pending decision it SHALL show the approval's status and expiry. For a corrected observation it SHALL show the earlier rows.

#### Scenario: the pending approval in context

- **WHEN** an admin selects the seeded pending decision
- **THEN** the panel shows "Sent for approval", and the approval's status and when it expires

#### Scenario: the mockup's five rows (unit test)

- **WHEN** a blocked gateway decision by an agent for a person, with a rule, a policy and a hash, is shown
- **THEN** the panel's title is "Decision" and the last eight characters of its id, split in two fours, and it lists Request, Identity checked, Rule matched, Answer and Recorded, in that order, with the entry point named in Request's line as "Auro gateway"

#### Scenario: two decisions made together (unit test)

- **WHEN** two decisions whose ids share their first eight characters, as two UUIDv7s made in the same minute do, are each shown
- **THEN** their titles differ

#### Scenario: no rule (unit test)

- **WHEN** a decision with no `rule`, such as a failure deny, is shown
- **THEN** Rule matched reads "No rule matched"

#### Scenario: no hash yet (unit test)

- **WHEN** a decision with no `hash` is shown
- **THEN** Recorded shows the time alone, with no hash and nothing about a chain

#### Scenario: chained (unit test)

- **WHEN** a decision with a `hash` and a `prevHash` is shown, and then one with a `hash` and no `prevHash`
- **THEN** the first says it is chained to the previous record, and the second doesn't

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

### Requirement: Evidence packs

`/evidence` SHALL list packs with the columns Pack, Period, Status and Download, under the subtitle "Proof for your auditors, privacy reviews and leadership.". A `ready` pack SHALL have a Download action. Generate privacy pack SHALL be shown disabled.

#### Scenario: download the demo pack

- **WHEN** an admin selects Download on the seeded pack
- **THEN** the browser saves the file

#### Scenario: the columns (unit test)

- **WHEN** the evidence list answers with one ready pack and one generating
- **THEN** the table's columns are Pack, Period, Status and Download, only the ready pack has Download, and Generate privacy pack is disabled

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

The panel's title SHALL be the request, worded as Request is in the table. The panel SHALL show its status, acting for, the action, the resource and the rule, with when a pending approval expires, or who decided a decided one and when. The resource SHALL have a Resource row of its own, except for a call, where Action SHALL read the action and what it called, such as "Call · Update a case", in place of that row. For `admin` or `auditor` it SHALL show the identity check, from the pending decision's `identification`, and for anyone else it SHALL make no request for it. No label SHALL name a vendor (ADR-009), or say the note is recorded in the evidence log.

#### Scenario: scene 4 in the panel (unit test)

- **GIVEN** scene 4's approval, which expires in 23 hours
- **WHEN** an approver selects it
- **THEN** the panel shows "Update a case", Needs approval, "Expires in 23 hours", acting for Maya Chen, the action "Call · Update a case" with no Resource row, and the rule `case-updates-need-approval`, and the URL's `approval` is its id

#### Scenario: a write in the panel (unit test)

- **WHEN** someone selects an approval to write to the system Case system
- **THEN** the panel's title is "Write to Case system", and it shows the action Write and the resource Case system

#### Scenario: an admin sees the identity check (unit test)

- **WHEN** an admin selects scene 4's approval, and its pending decision's `identification` is `signed`
- **THEN** the panel shows "Identity verified"

#### Scenario: an approver sees no identity check (unit test)

- **WHEN** a session whose only role is `approver` selects scene 4's approval
- **THEN** the panel has no identity line, and the console makes no request to `/api/v1/decisions`

#### Scenario: a decided approval (unit test)

- **WHEN** someone selects an approval that Jordan Blake approved
- **THEN** the panel shows Approved, and that Jordan Blake decided it, with the time

### Requirement: The Overview's tiles

`/overview` SHALL show four tiles from the summary, for today from local midnight to one `now` the tiles share: decisions, every checked call with observations included, with the change from yesterday's local midnight to the same time of day yesterday; blocked decisions; approvals waiting, with the oldest one's age; and AI in use, the sum of apps, agents and vendor agents. The subtitle SHALL name the organisation when the deployment has one. The tiles SHALL take a new `now` when the screen opens, when the window regains focus, at each refresh while screens refresh, and when refresh resumes after idle, by the same rule: a later minute takes a new reading, and the same minute asks both spans again.

#### Scenario: the tiles (unit test)

- **WHEN** an admin opens `/overview` at 13:59:30, the summary from today's midnight to 14:00 answers `decisions.all: 30`, `decisions.blocked: 2`, `approvalsWaiting: 1` and AI in use of 3 apps, 2 agents and 1 vendor agent, and yesterday's midnight to 14:00 answers `decisions.all: 24`
- **THEN** the tiles read 30 with "+25% vs yesterday", 2 blocked, 1 waiting, and 6 AI in use

#### Scenario: the spans stay equal (unit test)

- **WHEN** the tiles have rendered at 13:59:30, the clock moves to 16:00 without the window losing focus and before the next refresh, and the summary is invalidated
- **THEN** the console asks each span once more with the same `from` and `to`, both ending at 14:00, and makes no other summary request

#### Scenario: a new `now` on focus (unit test)

- **WHEN** the tiles have rendered at 13:59:30, and the window regains focus at 15:59:30
- **THEN** both spans are asked again ending at 16:00, today's and yesterday's, and no summary request ends at 14:00

#### Scenario: a focus in the same minute (unit test)

- **WHEN** the tiles have rendered at 14:00:10, and the window regains focus at 14:00:50
- **THEN** both spans are asked again, ending at 14:01

#### Scenario: a new `now` on refresh (unit test)

- **WHEN** the tiles have rendered at 13:59:55, the window stays visible and in use, and the refresh runs at 14:00:05
- **THEN** both spans are asked again ending at 14:01, today's and yesterday's

#### Scenario: no new `now` while idle (unit test)

- **WHEN** the tiles have rendered, and the window stays visible with no input for 20 minutes
- **THEN** the console makes no summary request from minute 15 on

#### Scenario: a new `now` on resume (unit test)

- **WHEN** the tiles have rendered at 14:00:10, refresh pauses at 14:15:10 with no input, and a key is pressed at 14:20:30
- **THEN** both spans are asked again at once, ending at 14:21, with no wait for the next refresh

#### Scenario: a call earlier in the minute counts (unit test)

- **WHEN** an admin opens `/overview` at 14:00:50
- **THEN** both spans end at 14:01, so a call decided at 14:00:30 is in today's

#### Scenario: just after midnight (unit test)

- **WHEN** an admin opens `/overview` at 00:00:30
- **THEN** today's span is 00:00 to 00:01 and yesterday's is yesterday's 00:00 to 00:01, and the tiles show no error

#### Scenario: just before midnight (unit test)

- **WHEN** an admin opens `/overview` at 23:59:30
- **THEN** today's span is 00:00 to the next midnight and yesterday's is yesterday's 00:00 to today's 00:00, and the tiles show no error

#### Scenario: nothing yesterday (unit test)

- **WHEN** yesterday's span answers `decisions.all: 0`
- **THEN** the decisions tile shows today's count and no change line

#### Scenario: the subtitle (unit test)

- **WHEN** the deployment answers `organisationName: "Northwind Housing Agency"`
- **THEN** the subtitle names Northwind Housing Agency, and with no name, or a failed request, there's no subtitle and no error

#### Scenario: an approver opens the Overview (unit test)

- **WHEN** a session whose only role is `approver` opens `/overview`
- **THEN** the screen shows one denied state, "The Overview needs the admin or auditor role.", and makes no request to `/api/v1/summary`, `/decisions`, `/approvals`, `/policies` or `/evidence-packs`

### Requirement: The Overview's approval banner

When an approval is pending, `/overview` SHALL show the oldest one as a banner, with who asked, for whom, what, and when it expires. The banner's title SHALL be a sentence: the actor, "wants to", and the request, whose first letter SHALL be lowered only when its second letter is lower case. The line under it SHALL give the person acted for, when there is one, and when it expires, without naming the actor again. Review SHALL open it in the approval panel the Approvals screen uses, beside the Overview, with the open approval in the URL as `?approval=<id>`. The panel's own rules decide who sees Approve and Deny. With none pending, there SHALL be no banner.

#### Scenario: the oldest is shown (unit test)

- **WHEN** three approvals are pending, requested at 09:00, 10:00 and 11:00
- **THEN** the banner shows the 09:00 one, and the waiting tile reads its age

#### Scenario: the banner's title (unit test)

- **WHEN** scene 4's approval, which expires in 23 hours, is the oldest pending
- **THEN** the banner's title reads "Applicant helper wants to update a case", and the line under it reads "Acting for Maya Chen. Expires in 23 hours."

#### Scenario: an acronym in the request (unit test)

- **WHEN** the oldest pending approval is the Applicant helper's call to a tool named "SMS the tenant", acting for no one
- **THEN** the banner's title reads "Applicant helper wants to SMS the tenant", and the line under it reads only when it expires

#### Scenario: more than a page pending (unit test)

- **WHEN** the first page of pending approvals has a `nextCursor`
- **THEN** the console follows it to the last page, and the banner shows that page's last item

#### Scenario: opening the banner's approval (unit test)

- **WHEN** an admin presses the banner's Review
- **THEN** the URL gains `?approval=<id>` in a new history entry, and the approval panel opens beside the Overview with that approval

#### Scenario: deciding in the panel (unit test)

- **WHEN** an admin approves in the panel, and the API answers 200
- **THEN** the panel closes, `?approval=` leaves the URL by replacing the history entry, the summary and the pending list are asked again, the banner shows the next oldest or none, and focus moves to the banner's Review, or to the page's heading with none left

#### Scenario: an auditor reads it (unit test)

- **WHEN** an auditor presses the banner's Review
- **THEN** the panel opens with no note field and no Approve or Deny button

#### Scenario: a shared link (unit test)

- **WHEN** someone opens `/overview?approval=<id>` for a pending approval, or for an id that isn't pending
- **THEN** the approval panel opens with that approval, or a not-found panel with Close opens instead, and `?approval=not-a-uuid` leaves the URL

#### Scenario: none pending (unit test)

- **WHEN** no approval is pending
- **THEN** there is no banner and no error

### Requirement: The Overview's cards

`/overview` SHALL show the five newest decisions with a link to Audit trail, each with its time, who, what it did, its result and its rule, in the wording Audit trail uses, the active policies with each one's name, version and rule count, and the newest evidence pack with its status, Download only when it's `ready`, and a disabled Generate. Each card SHALL show its own loading, empty and error states, so one failing request doesn't blank the screen.

#### Scenario: recent decisions (unit test)

- **WHEN** the decision list answers with five or more rows
- **THEN** the card lists the five newest with their time, who, what they did, their result in text and their rule's key, and links to `/decisions`

#### Scenario: one card fails (unit test)

- **WHEN** the policies request fails with a 500 and the others succeed
- **THEN** the policies card shows its error with the Problem's title, and the tiles, banner and other cards render

#### Scenario: the newest pack isn't ready (unit test)

- **WHEN** the newest pack is queued, generating or failed
- **THEN** the card shows its status and no Download

#### Scenario: no pack yet (unit test)

- **WHEN** the evidence list is empty
- **THEN** the evidence card says no pack has been generated, with Generate disabled and no Download

#### Scenario: a direct load (walkthrough)

- **WHEN** Priya, the auditor, opens `/overview` on the seeded local stack after `make db-reset` and AURO-162
- **THEN** the decisions, blocked and waiting tiles match the walkthrough's counting queries for the same span

### Requirement: The Policies screen

`/policies` SHALL show, for admin and auditor, three tiles from the summary's `policies` block, and a table of the `active` and `not_applied` policies, a page at a time. A tile's detail SHALL follow its label after " · ". The tile for `notApplied` SHALL read "Defaults not applied". Each row SHALL show the policy's name, its version and base version, its source, its rule count and its status. Browse Auro library and New policy SHALL be shown disabled.

#### Scenario: the tiles (unit test)

- **WHEN** the summary answers `activeAuroDefault: 2`, `activeCustom: 1`, `notApplied: 4`, `rulesInUse: 27` and `rulesShared: 6`
- **THEN** the tiles read 3 with "Active · 2 Auro defaults, 1 custom", 27 with "Rules in use · 6 shared", and 4 with "Defaults not applied"

#### Scenario: no shared rules (unit test)

- **WHEN** the summary answers `rulesInUse: 9` and `rulesShared: 0`
- **THEN** the rules tile reads 9 with "Rules in use", and nothing about shared rules

#### Scenario: the tiles fail (unit test)

- **WHEN** the summary's first load answers 500 and the policy list succeeds
- **THEN** the table renders, and each tile's number reads "—", with no error, and after a good load a failed refresh keeps the numbers

#### Scenario: the table (unit test)

- **WHEN** the list answers Privacy Act starter, an Auro default at version 14 from base 14 with 12 rules, active, and `records-retention`, an Auro default with no name and no version from base 2 with 5 rules, not applied
- **THEN** the rows read "Privacy Act starter", "v14 · base v14", Auro default, 12, Active, and "records-retention", "base v2", Auro default, 5, Not applied, and the request asks for `status=active` and `status=not_applied`

#### Scenario: no policies yet (unit test)

- **WHEN** the list answers no policies
- **THEN** the table shows "No policies yet. They appear after the first apply from Git."

#### Scenario: more than a page (unit test)

- **WHEN** the list's first page has a `nextCursor`
- **THEN** Load more asks for the next page with that cursor and adds its rows

#### Scenario: an approver opens Policies (unit test)

- **WHEN** a session whose only role is `approver` opens `/policies`
- **THEN** the screen shows one denied state, "Policies needs the admin or auditor role.", and makes no request to `/api/v1/policies` or `/api/v1/summary`

#### Scenario: the seeded policies (walkthrough)

- **WHEN** Priya Nair, signed in as `priya.nair` with only the `auditor` role, opens `/policies` on the local stack after `make db-reset`, with AURO-162 merged
- **THEN** the table lists `approved-models`, `northwind-access` and `privacy-act-starter`, each one's rules, opened in the panel, match `registry.policy_rule` for it in `psql`, and Jordan, signed in with only `approver`, gets the denied state and sees no Policies item

### Requirement: A policy in detail

Selecting a row SHALL open the policy beside the table, with `?policy=<key>` in the URL, showing its status, what it maps to, its source, the commit it was applied from, and its rules in the policy's order. Each rule SHALL show its position when it has one, its sentence, or its key when it has none, its effect, and "Shared · n" when `n`, its `activePolicyCount`, is 2 or more. Copy as custom, Compare and Open in Git SHALL be shown disabled.

#### Scenario: opening a policy (unit test)

- **WHEN** an admin selects Privacy Act starter's row
- **THEN** the URL gains `?policy=privacy-act-starter` in a new history entry, and the panel opens with its heading focused, reading "Maps to Privacy Act", its source, and its rules in order with their sentences and effects

#### Scenario: a policy that maps to nothing (unit test)

- **WHEN** the detail answers `mapsTo: []`
- **THEN** the panel shows no "Maps to" chip, and no error

#### Scenario: a shared rule (unit test)

- **WHEN** the detail answers a rule with `activePolicyCount: 3` and another with `activePolicyCount: 1`
- **THEN** the first shows "Shared · 3" and the second shows no shared chip

#### Scenario: what a rule leaves out (unit test)

- **WHEN** the detail answers a rule with no position, no description and no effect
- **THEN** it shows its key, with no position, no effect chip and no error

#### Scenario: applied from Git (unit test)

- **WHEN** the detail answers `lastApply` with commit `5eed000000000000000000000000000000000000`, repo `northwind/policy` and ref `refs/heads/main`
- **THEN** the panel reads commit `5eed000`, `northwind/policy` and `refs/heads/main`, and Open in Git is disabled, with no time when `finishedAt` is absent, and with no `lastApply` it reads "Not applied from Git yet"

#### Scenario: a shared link (unit test)

- **WHEN** someone opens `/policies?policy=privacy-act-starter`, or `?policy=no-such-policy`
- **THEN** the panel opens with that policy, or with the 404's title and Close, `?policy=` with no value and a 129-character key each leave the URL, with no request to `/api/v1/policies/`, and `?policy=../summary` and `?policy=%2E%2E/decisions` each leave the URL with the panel never opened and one summary request, the tiles'

#### Scenario: a retired policy through a link (unit test)

- **WHEN** the detail answers `status: retired`
- **THEN** the panel's heading shows a "Retired" chip beside the name

#### Scenario: closing the panel (unit test)

- **WHEN** an admin presses Close or Escape in the panel
- **THEN** `?policy=` leaves the URL in a new history entry, the panel closes, and focus returns to the row that opened it

### Requirement: Times read the same in every browser

The console SHALL write times in its own forms, whatever the browser's locale, in the viewer's time zone, with a 24-hour clock and a two-digit hour. A time in a table cell, and the Overview tile's oldest age, SHALL be in the mono font.

#### Scenario: an en-GB browser (unit test)

- **GIVEN** the browser's locale is en-GB
- **WHEN** on 30 Nov, approvals requested 9 minutes and 3 hours ago are listed, and Recent decisions lists a decision from 28 Nov at 09:26
- **THEN** Waiting reads "9 min" and "3 hr", not "9 mins" and "3 hrs", and Time reads "28 Nov, 09:26", not "28 Nov, 9:26"

#### Scenario: an en-US browser (unit test)

- **GIVEN** the browser's locale is en-US
- **WHEN** Recent decisions lists a decision from 14:02 today
- **THEN** its Time reads "14:02", not "2:02 PM"

#### Scenario: a French browser (unit test)

- **GIVEN** the browser's locale is fr
- **WHEN** the panel shows a pending approval that expires in 23 hours
- **THEN** it reads "Expires in 23 hours", not "Expires in 23 heures"

### Requirement: Timestamps and recent times

A timestamp SHALL read as "24 Nov, 10:39", with the year after the month, "24 Nov 2025, 10:39", outside the current year. A recent time SHALL be the time alone for today, and a timestamp otherwise. Time on Recent decisions and on Audit trail SHALL be a recent time.

#### Scenario: a timestamp (unit test)

- **WHEN** on 30 Nov 2026, Audit trail's panel shows a decision recorded on 24 Nov 2026 at 10:39, and then one recorded on 24 Nov 2025 at 14:02
- **THEN** Recorded reads "24 Nov, 10:39", and then "24 Nov 2025, 14:02"

#### Scenario: a recent time (unit test)

- **WHEN** on 30 Nov, Audit trail and Recent decisions list a decision from 09:26 that day and one from 28 Nov at 14:02
- **THEN** each list's Time reads "09:26" and "28 Nov, 14:02", in the mono font, and the first one's title is "30 Nov, 09:26"

### Requirement: Spans and dates

A span SHALL read "<1 min" under a minute, then whole minutes ("9 min"), hours ("3 hr") or days ("1 day", "2 days"), rounded down. Waiting, and the Overview tile's oldest age, SHALL be spans. A date SHALL read as "1 Nov 2026".

#### Scenario: a span (unit test)

- **WHEN** spans of 30 seconds, 9 minutes, 90 minutes, 24 hours and 50 hours are written
- **THEN** they read "<1 min", "9 min", "1 hr", "1 day" and "2 days"

#### Scenario: the oldest age (unit test)

- **WHEN** the oldest pending approval was requested 3 hours ago
- **THEN** the waiting tile reads "oldest 3 hr"

#### Scenario: a date (unit test)

- **WHEN** Evidence lists a pack for 1 to 30 Nov 2026
- **THEN** its Period reads "1 Nov 2026 – 30 Nov 2026"

### Requirement: One name for each approval status

Every screen SHALL name an approval's status as Approvals does: Needs approval, Approved, Denied, Expired or Cancelled.

#### Scenario: the decision panel (unit test)

- **WHEN** Audit trail's panel shows a pending decision whose approval is pending
- **THEN** its Approval row reads "Needs approval"

### Requirement: Screens refresh while the console is in use

While the tab is visible, the console SHALL ask again every 10 seconds for each Approvals tab, the Waiting tab's count, the sidebar's waiting count, and the Overview's pending approvals and Recent decisions. A failed refresh SHALL keep what's on screen.

#### Scenario: a decision made elsewhere (unit test)

- **WHEN** an admin's Waiting tab lists scene 4's approval, the sidebar shows 1, and Jordan Blake approves it from another browser
- **THEN** within 10 seconds, with no input, the Waiting tab no longer lists it and the sidebar shows no count

#### Scenario: Waiting's count on another tab (unit test)

- **WHEN** an admin is on the Decided tab, the Waiting tab's count reads 1, and Jordan Blake approves that approval from another browser
- **THEN** within 10 seconds, with no input, the Decided tab lists it and the Waiting tab's count reads 0

#### Scenario: a new approval (unit test)

- **WHEN** an auditor has `/overview` open with no approval waiting, and Maya Chen's agent opens one
- **THEN** within 10 seconds the banner shows it and the waiting tile reads 1

#### Scenario: a hidden tab doesn't ask (unit test)

- **WHEN** `/approvals` is open and the tab is hidden for 60 seconds
- **THEN** the console makes no request in that time, and asks again once the tab is visible

#### Scenario: a failed refresh keeps the list (unit test)

- **WHEN** the Waiting tab has loaded, and a refresh answers 500
- **THEN** the table still shows the rows it had, with no error

#### Scenario: the approval leaves the inbox in the browser

- **WHEN** `/approvals` shows scene 4's approval, the API stops listing it, and the page's clock moves 10 seconds
- **THEN** the row is gone, with no navigation or focus change

### Requirement: Refresh pauses when idle or paged

With no pointer, key or wheel input for 15 minutes, refresh SHALL pause, so the registry's idle rule can still end the session. The next input SHALL ask once at once and resume it. A list with more than one page loaded SHALL NOT refresh until it's back to one page. Leaving an Approvals tab SHALL cut it back to its first page.

#### Scenario: idle pauses refresh (unit test)

- **WHEN** `/approvals` is visible with no input for 15 minutes, and then a key is pressed
- **THEN** the console makes no request from minute 15 until the key press, then asks for the Waiting tab once at once, and every 10 seconds after

#### Scenario: a second page stops refresh (unit test)

- **WHEN** the Decided tab has a second page loaded
- **THEN** the console makes no request for the Decided list in the next 60 seconds, and still asks for the Waiting tab's count and the sidebar's every 10 seconds

#### Scenario: leaving a tab drops its later pages (unit test)

- **WHEN** the Decided tab has a second page loaded, and the admin switches to Waiting and back to Decided
- **THEN** Decided shows its first page only, and asks for it again every 10 seconds

### Requirement: Times on screen move each minute

A pending approval's Waiting on Approvals, the waiting tile's oldest age on the Overview, and the expiry line in the approval panel and the Overview's banner SHALL be worked out again at each minute boundary, even when no data changes.

#### Scenario: a minute passes (unit test)

- **WHEN** Waiting shows "9 min" for scene 4's pending approval, and a minute passes with no data change
- **THEN** it shows "10 min"

#### Scenario: the oldest age moves (unit test)

- **WHEN** the waiting tile's oldest age reads "9 min", and a minute passes with no data change and no refresh
- **THEN** it reads "10 min"

#### Scenario: an expiry counts down (unit test)

- **WHEN** the approval panel, or the Overview's banner, shows "Expires in 2 minutes", and a minute passes with no data change
- **THEN** it shows "Expires in 1 minute"

### Requirement: The heading outline starts at the page's title

The sidebar's group labels SHALL NOT be headings. Each group's list SHALL still be named by its label.

#### Scenario: the sidebar has no headings (unit test)

- **WHEN** an admin's session renders the frame
- **THEN** the sidebar holds no heading, and its four lists are named Platform, Govern, Catalogue and Spend and proof

#### Scenario: the first heading on a screen

- **WHEN** an admin opens `/overview`
- **THEN** the first heading in the document is the `h1` "Overview"

### Requirement: Times are marked up for what they are

Every timestamp from the API that the console shows SHALL be a `<time>` with the timestamp in `dateTime`. Fixed text that only reads as a time, such as a placeholder page's "Signed 1 Oct", has no timestamp behind it and stays text. A length of time, such as Approvals' Waiting, SHALL NOT be a `<time>` that names a point in time. An expiry line, such as "Expires in 23 hours", names a point in time, and MAY be a `<time>` with the expiry in `dateTime`.

#### Scenario: a decision's detail (unit test)

- **WHEN** the decision panel shows a decision made on 24 Nov at 10:39
- **THEN** "24 Nov, 10:39" is a `<time>` whose `dateTime` is the decision's `at`

#### Scenario: Waiting (unit test)

- **WHEN** Approvals lists scene 4's pending approval, asked 9 minutes ago, and an approved one that waited 2 minutes
- **THEN** Waiting reads "9 min" and "2 min", each in a `<span>` with the title it has today, and neither cell holds a `<time>`

### Requirement: The approval panel while a decision saves

While a decision saves, the pressed answer SHALL be pending: it keeps focus, posts only once, and shows a spinner. The other answer and Close SHALL be disabled, Escape SHALL do nothing, and the note SHALL be read-only. When it ends, the panel SHALL behave as "Approvals inbox" says. After a 409 or 404, the note SHALL stay read-only.

#### Scenario: the pressed answer is pending (unit test)

- **WHEN** an approver presses Approve, and the API hasn't answered
- **THEN** Approve has focus, `data-pending`, `aria-disabled="true"` and a spinner, and "Deny with reason" is disabled

#### Scenario: Deny is pending (unit test)

- **WHEN** an approver presses "Deny with reason", and the API hasn't answered
- **THEN** "Deny with reason" has focus, `data-pending` and a spinner, and Approve is disabled

#### Scenario: one press, one post (unit test)

- **WHEN** an approver presses Approve, and presses it again before the API answers
- **THEN** the console posts once

#### Scenario: the note is held (unit test)

- **WHEN** an approver types "Add the case number first.", presses "Deny with reason", and types more before the API answers
- **THEN** the note is read-only and still reads "Add the case number first."

#### Scenario: Close is held (unit test)

- **WHEN** a decision is saving, and the approver presses Close or Escape
- **THEN** Close is disabled, and the panel calls neither `onClose` nor `onDecided`

#### Scenario: it ends on success (unit test)

- **WHEN** the API answers 200 to a pending Approve
- **THEN** the panel calls `onDecided` once

#### Scenario: it ends on a refusal (unit test)

- **WHEN** the API answers 403 `not-an-approver` to a pending Approve
- **THEN** the panel shows that Problem's `title`, both answers and Close are enabled, the note is editable with its text kept, and Approve still has focus

#### Scenario: decided elsewhere, the note stays read-only (unit test)

- **WHEN** the API answers 409 `already-decided` to a pending Approve
- **THEN** the answers have gone, and the note is read-only with its text kept

#### Scenario: the presenter sees it save (walkthrough)

- **WHEN** Jordan Blake approves scene 4's approval on `make up`, with the network throttled to Slow 4G
- **THEN** Approve shows a spinner, the note and Close are held until the panel closes, and focus lands on the first row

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
