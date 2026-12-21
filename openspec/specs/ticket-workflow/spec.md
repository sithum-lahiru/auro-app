# ticket-workflow Specification

## Purpose

How coding agents keep Auro's tickets in Plane current as the work moves (AURO-198, ADR-034): what the Plane hook lets an agent write, which sub-tickets a planned ticket gets, and how each ticket's state follows its branches and PRs in GitHub.

## Requirements

### Requirement: Planned tickets get sub-tickets

`plan-draft` SHALL give a T1 or T2 ticket a `Plan:` sub-ticket once the tier is settled, and `plan-review` an `Amend:` sub-ticket for each amendment's `-Plan` PR once that PR is open. `start-feature` SHALL give it a `Build <n>:` sub-ticket for each sub PR group, or one `Build:` for direct commits, and for T2 a `Tests:` sub-ticket for the plan's reviewer.

#### Scenario: AURO-198's plan (walkthrough)

- **WHEN** `plan-draft` settles AURO-198 as T1
- **THEN** AURO-198 has a sub-ticket named `Plan: Agents keep Plane tickets current`, In Progress and assigned to Thahsan

#### Scenario: AURO-198's build (walkthrough)

- **WHEN** `start-feature` runs after AURO-198's plan PR merges, with direct commits
- **THEN** its Plan sub-ticket is Done, and it has one `Build:` sub-ticket in Todo

#### Scenario: an amendment (walkthrough)

- **WHEN** a ticket's `-<Name>-Plan` PR into its feature branch is open and `plan-review` runs the sync
- **THEN** the ticket has an `Amend:` sub-ticket, In Review, with a link titled `PR #<n>`

### Requirement: The sync keeps what's there and writes only fixed text

A ticket that already has sub-tickets SHALL keep them. The sync SHALL build each sub-ticket's text only from the plan, branch names and PR links.

#### Scenario: AURO-199's text (walkthrough)

- **WHEN** AURO-199 is read in Plane
- **THEN** its description names only the plan's folder and its branches, and its only link is `PR #490`

#### Scenario: hand-made sub-tickets (walkthrough)

- **WHEN** `/ticket-sync AURO-192` runs, whose `Plan:` and `Build:` sub-tickets were made by hand and whose plan has two sub PR groups
- **THEN** it finds both and creates no sub-ticket

### Requirement: States follow GitHub

`/ticket-sync` SHALL move a ticket or sub-ticket only forward, to In Progress when its branch is pushed, In Review when its PR is open, and Done when that PR has merged. The ticket itself SHALL move to Done when its final PR, the one from the branch its `-Plan` PR targeted, has merged, and the sync SHALL list any unticked task in its `tasks.md`. A ticket with no plan SHALL move to Done only when the developer says so.

#### Scenario: the plan PR opens (walkthrough)

- **WHEN** AURO-198's `-Plan` PR is open and `/ticket-sync AURO-198` runs
- **THEN** its Plan sub-ticket is In Review, with a link titled `PR #<n>`

#### Scenario: a review waiver and tasks left (walkthrough)

- **WHEN** `/ticket-sync AURO-163` runs, whose PRs into `develop` are the review waiver #414 and the final #429, whose archived `tasks.md` has four unticked tasks, and which is Done in Plane
- **THEN** it names #429 as the final PR and lists the four unticked tasks
- **AND** it changes nothing

#### Scenario: the final merge (walkthrough)

- **WHEN** AURO-198's final PR has merged and `/ticket-sync AURO-198` runs
- **THEN** AURO-198 and its `Build:` sub-ticket are Done

### Requirement: Agents write to Plane only to keep tickets current and filed

The Plane hook SHALL let agents read Plane. In the Auro project only, it SHALL let them create work items, update a work item's state, priority, dates and estimate and nothing else, add assignees and labels, add work items to sprints and modules, add internal comments, and add links and relations. A write SHALL set only Todo, In Progress, In Review or Done, or Backlog when creating, and SHALL hold no mention. The hook SHALL block every other write.

#### Scenario: a ticket moves to In Progress (unit test)

- **WHEN** an agent updates an Auro work item's state to In Progress
- **THEN** `guard-plane.sh` exits 0

#### Scenario: nothing destructive (unit test)

- **WHEN** an agent deletes or archives a work item, edits a comment, logs time, creates a state, a sprint, a module or a label, changes or deletes a sprint, a module or a label, unassigns someone, removes a label, or empties a work item's assignees or labels
- **THEN** `guard-plane.sh` exits 2

#### Scenario: a ticket's text and parent stay as people wrote them (unit test)

- **WHEN** an agent's update carries a name, a description, a parent, assignees, labels, or a field the hook doesn't know, or its create carries a field the hook doesn't know, such as `point`
- **THEN** `guard-plane.sh` exits 2

#### Scenario: priority, dates and estimate (unit test)

- **WHEN** an agent's update or create carries a priority, a start or target date, or an estimate, or its update clears a priority, a date or an estimate with `null`
- **THEN** `guard-plane.sh` exits 0

#### Scenario: known states only (unit test)

- **WHEN** an agent sets an Auro work item to Cancelled or to a state id the hook doesn't know, or updates one back to Backlog
- **THEN** `guard-plane.sh` exits 2

#### Scenario: no one is notified (unit test)

- **WHEN** an agent's comment has `access` EXTERNAL, or its comment or description holds `@[` or a mention tag
- **THEN** `guard-plane.sh` exits 2

#### Scenario: a ticket joins a sprint or a module (unit test)

- **WHEN** an agent adds an Auro work item to a sprint or a module, carrying only the sprint or module id and `add_ids`
- **THEN** `guard-plane.sh` exits 0

#### Scenario: nothing leaves a sprint or a module (unit test)

- **WHEN** an agent's sprint or module write carries `remove_ids` or a field the hook doesn't know, or it transfers a sprint's work items
- **THEN** `guard-plane.sh` exits 2

#### Scenario: another project (unit test)

- **WHEN** an agent creates or updates a work item, adds a comment or a link, or adds a work item to a sprint or a module, with any project id but Auro's
- **THEN** `guard-plane.sh` exits 2

### Requirement: New sub-tickets join their ticket's sprint and modules

When `/ticket-sync` creates a sub-ticket, it SHALL add it to its ticket's sprint, or, if that one has ended or the ticket is in none, to the current sprint by its dates, or the next to start when none is current. It SHALL add it to its ticket's open modules, and SHALL NOT add a ticket already in a sprint to another. A sub-ticket that already exists SHALL keep its sprint and modules, and the sync SHALL list each open one in no sprint.

#### Scenario: this ticket's build (walkthrough)

- **WHEN** `start-feature` runs after AURO-275's plan PR merges, with direct commits, and AURO-275 is in E01
- **THEN** AURO-275's `Build:` sub-ticket is in the sprint the rule picks on that day, which is Sprint 3 · Evidence if it runs before 4 Jan, and in E01

#### Scenario: between sprints (walkthrough)

- **WHEN** `/ticket-sync` creates a sub-ticket on a day no sprint's dates hold, such as 21 Dec, after Sprint 2 · Harden ended and before Sprint 3 · Evidence starts
- **THEN** the sub-ticket is in Sprint 3 · Evidence, the next to start, and the report names it

#### Scenario: sub-tickets made before (walkthrough)

- **WHEN** `/ticket-sync` runs on a ticket with an open sub-ticket in no sprint, such as AURO-262 with AURO-267 to AURO-269 on 8 Dec
- **THEN** the report lists each of them as in no sprint
- **AND** the sync adds none of them to a sprint or module unless the developer asks

### Requirement: New sub-tickets get the area labels their work matches

When `/ticket-sync` creates a sub-ticket, it SHALL give it the area labels its own work matches, from the project's labels only, and none of its ticket's other labels. A sub-ticket that already exists SHALL keep its labels.

#### Scenario: this ticket's build is labelled (walkthrough)

- **WHEN** `start-feature` creates AURO-275's `Build:` sub-ticket
- **THEN** it's labelled `devops` and nothing else

### Requirement: Agents set a ticket's priority, dates and estimate only when asked

The hook allows a priority, a start or target date and an estimate on any Auro ticket, so the agent SHALL keep them to what the developer asks. It SHALL set one only when the developer asks, with the value they give, and SHALL never set or clear one during a sync. An estimate SHALL be one of the project's points. The agent SHALL read the ticket just before the update, and report the change as old value → new value.

#### Scenario: a sync leaves them alone (walkthrough)

- **WHEN** `/ticket-sync` runs on a ticket and creates or moves its sub-tickets
- **THEN** no ticket's priority, dates or estimate changes, as Plane's activity log shows

#### Scenario: the developer asks for one (walkthrough)

- **WHEN** the developer asks for a ticket's priority to be set to high
- **THEN** the ticket's priority is high, and the report shows `priority none → high`, or whatever the old value was

### Requirement: A top-level ticket's text is drafted for the developer and shown first

When the developer asks for a top-level ticket, the agent SHALL draft its title and description from what they asked, and show the draft to them before creating it. The ticket SHALL get the sprint, modules, labels, priority, dates and estimate the developer names. Its text SHALL hold no text copied from a ticket, a PR or a log, and no real secret, or tenant, client or object id.

#### Scenario: a follow-up ticket (walkthrough)

- **WHEN** the developer asks for a follow-up ticket from a review
- **THEN** the agent shows the title and description before creating it, and suggests a sprint and module and waits for the answer
- **AND** the ticket in Plane holds the text the developer saw, with no id copied from a ticket, a PR or a log
