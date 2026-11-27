## MODIFIED Requirements

### Requirement: The demo screens

The console SHALL have four screens, `/decisions`, `/approvals`, `/policies` and `/evidence`, reached from the sidebar. The sidebar SHALL label `/decisions` "Audit trail", and that screen's heading SHALL read "Audit trail". `/` SHALL redirect to `/approvals` for a session whose only role is `approver`, and to `/decisions` otherwise. Each screen SHALL show the loading, empty, error and denied states (ADR-017). A screen that needs a role the session lacks MAY show its denied state from the session's roles, before any request, naming the roles it needs. Otherwise the denied and error states SHALL show the API Problem's `title`, read through `shared/services/api-error.ts`.

#### Scenario: the frame

- **WHEN** a signed-in admin opens `/`
- **THEN** the browser lands on `/decisions`, the heading reads "Audit trail", and the sidebar's live links, the ones with an `href`, are Approvals, Audit trail, Policies and Evidence, in that order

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

Every screen SHALL sit beside a sidebar with four groups, in this order: Platform (Overview, Insights, Approvals, Requests, Audit trail, Assist), Govern (Policies, Rules, Models), Catalogue (Catalogue, Agents and MCP, Microsoft, Vendor drift) and Spend and proof (Costs and keys, Evidence). Approvals, Audit trail, Policies and Evidence SHALL be live links, with an `href`.

#### Scenario: an admin's sidebar (unit test)

- **WHEN** an admin's session renders the frame
- **THEN** the four groups show all fifteen items in the order above, only Approvals, Audit trail, Policies and Evidence have an `href`, and the other eleven have `aria-disabled="true"`

### Requirement: Unbuilt screens are disabled

Every sidebar item that isn't a live link SHALL be disabled: out of the tab order, marked `aria-disabled`, and with no tag such as "later".

#### Scenario: a disabled item (unit test)

- **WHEN** someone tabs through the sidebar's navigation
- **THEN** focus reaches Approvals, Audit trail, Policies and Evidence and no other item, and Overview has the `link` role, `aria-disabled="true"` and no `href`

### Requirement: Evidence packs

`/evidence` SHALL list packs with the columns Pack, Period, Status and Download, under the subtitle "Proof for your auditors, privacy reviews and leadership.". A `ready` pack SHALL have a Download action. Generate privacy pack SHALL be shown disabled.

#### Scenario: download the demo pack

- **WHEN** an admin selects Download on the seeded pack
- **THEN** the browser saves the file

#### Scenario: the columns (unit test)

- **WHEN** the evidence list answers with one ready pack and one generating
- **THEN** the table's columns are Pack, Period, Status and Download, only the ready pack has Download, and Generate privacy pack is disabled

## ADDED Requirements

### Requirement: The Policies screen

`/policies` SHALL show, for admin and auditor, three tiles from the summary's `policies` block, and a table of the `active` and `not_applied` policies, a page at a time. Each row SHALL show the policy's name, its version and base version, its source, its rule count and its status. Browse Auro library and New policy SHALL be shown disabled.

#### Scenario: the tiles (unit test)

- **WHEN** the summary answers `activeAuroDefault: 2`, `activeCustom: 1`, `notApplied: 4`, `rulesInUse: 27` and `rulesShared: 6`
- **THEN** the tiles read 3 active with "2 Auro defaults, 1 custom", 27 rules in use with "6 shared", and 4 not applied

#### Scenario: no shared rules (unit test)

- **WHEN** the summary answers `rulesInUse: 9` and `rulesShared: 0`
- **THEN** the rules tile reads 9 rules in use, with no "shared" line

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
