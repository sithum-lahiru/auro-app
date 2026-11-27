## MODIFIED Requirements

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
