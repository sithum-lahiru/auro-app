## MODIFIED Requirements

### Requirement: The demo screens

The console SHALL have five screens, `/overview`, `/decisions`, `/approvals`, `/policies` and `/evidence`, reached from the sidebar. The sidebar SHALL label `/decisions` "Audit trail", and that screen's heading SHALL read "Audit trail". `/` SHALL redirect to `/approvals` for a session whose only role is `approver`, and to `/overview` otherwise. Each screen SHALL show the loading, empty, error and denied states (ADR-017). A screen that needs a role the session lacks MAY show its denied state from the session's roles, before any request, naming the roles it needs. Otherwise the denied and error states SHALL show the API Problem's `title`, read through `shared/services/api-error.ts`.

#### Scenario: the frame

- **WHEN** a signed-in admin opens `/`
- **THEN** the browser lands on `/overview`, the heading reads "Overview", and the sidebar's live links, the ones with an `href`, are Overview, Approvals, Audit trail, Policies and Evidence, in that order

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

Every screen SHALL sit beside a sidebar with four groups, in this order: Platform (Overview, Insights, Approvals, Requests, Audit trail, Assist), Govern (Policies, Rules, Models), Catalogue (Catalogue, Agents and MCP, Microsoft, Vendor drift) and Spend and proof (Costs and keys, Evidence). Overview, Approvals, Audit trail, Policies and Evidence SHALL be live links, with an `href`.

#### Scenario: an admin's sidebar (unit test)

- **WHEN** an admin's session renders the frame
- **THEN** the four groups show all fifteen items in the order above, only Overview, Approvals, Audit trail, Policies and Evidence have an `href`, and the other ten have `aria-disabled="true"`

### Requirement: Unbuilt screens are disabled

Every sidebar item that isn't a live link SHALL be disabled: out of the tab order, marked `aria-disabled`, and with no tag such as "later".

#### Scenario: a disabled item (unit test)

- **WHEN** someone tabs through the sidebar's navigation
- **THEN** focus reaches Overview, Approvals, Audit trail, Policies and Evidence and no other item, and Insights has the `link` role, `aria-disabled="true"` and no `href`

## ADDED Requirements

### Requirement: The Overview's tiles

`/overview` SHALL show four tiles from the summary, for today from local midnight to one `now` the tiles share: decisions, every checked call with observations included, with the change from yesterday's local midnight to the same time of day yesterday; blocked decisions; approvals waiting, with the oldest one's age; and AI in use, the sum of apps, agents and vendor agents. The subtitle SHALL name the organisation when the deployment has one.

#### Scenario: the tiles (unit test)

- **WHEN** an admin opens `/overview` at 13:59:30, the summary from today's midnight to 14:00 answers `decisions.all: 30`, `decisions.blocked: 2`, `approvalsWaiting: 1` and AI in use of 3 apps, 2 agents and 1 vendor agent, and yesterday's midnight to 14:00 answers `decisions.all: 24`
- **THEN** the tiles read 30 with "+25% vs yesterday", 2 blocked, 1 waiting, and 6 AI in use

#### Scenario: the spans stay equal (unit test)

- **WHEN** the tiles have rendered at 13:59:30, the clock moves to 16:00 without the window losing focus, and the summary is invalidated
- **THEN** the console asks each span once more with the same `from` and `to`, both ending at 14:00, and makes no other summary request

#### Scenario: a new `now` on focus (unit test)

- **WHEN** the tiles have rendered at 13:59:30, and the window regains focus at 15:59:30
- **THEN** both spans are asked again ending at 16:00, today's and yesterday's, and no summary request ends at 14:00

#### Scenario: a focus in the same minute (unit test)

- **WHEN** the tiles have rendered at 14:00:10, and the window regains focus at 14:00:50
- **THEN** both spans are asked again, ending at 14:01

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

When an approval is pending, `/overview` SHALL show the oldest one as a banner, with who asked, for whom, what, and when it expires. Review SHALL open it in the approval panel the Approvals screen uses, beside the Overview, with the open approval in the URL as `?approval=<id>`. The panel's own rules decide who sees Approve and Deny. With none pending, there SHALL be no banner.

#### Scenario: the oldest is shown (unit test)

- **WHEN** three approvals are pending, requested at 09:00, 10:00 and 11:00
- **THEN** the banner shows the 09:00 one, and the waiting tile reads its age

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
