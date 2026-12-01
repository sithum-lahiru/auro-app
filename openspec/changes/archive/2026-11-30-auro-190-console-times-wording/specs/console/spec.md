## ADDED Requirements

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

## MODIFIED Requirements

### Requirement: Approvals inbox

`/approvals` SHALL list approvals in a table with the columns Who, Request, Status and Waiting, under the tabs of "The approval tabs". Who SHALL show the actor and, when present, "for" the on-behalf-of person. Request SHALL read as an order: a call to a resource with a name SHALL read as that name, and any other action as its verb, the word between when it has one, and its resource, such as "Write to Case system". Status SHALL read Needs approval, Approved, Denied, Expired or Cancelled, in text. Waiting SHALL show how long the approval waited: for a pending one, from its request to now; for an approved or denied one, to its decision; for an expired one, to its expiry; and with no end, as for a cancelled one or a decided one with no `decidedAt`, "—". Waiting's title SHALL give when the approval was asked, and when it was decided or expired. The `admin`, `approver` and `auditor` roles SHALL see it. Selecting a row SHALL open the approval's panel beside the table. For a pending approval, a session with the `admin` or `approver` role SHALL see an optional note of up to 500 characters, "Deny with reason" and Approve in the panel. On success the panel SHALL close and the inbox SHALL refresh. On a refusal the panel SHALL stay open, keep the note, and show the API Problem's `title`. A 409 or 404 SHALL refresh the inbox too, because the row is stale. An `auditor` with no other role SHALL see no note and no buttons. The API enforces who may decide; the console only hides the buttons (AURO-132).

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
