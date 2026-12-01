# ticket-workflow Specification

## Purpose

How coding agents keep Auro's tickets in Plane current as the work moves (AURO-198, ADR-034): what the Plane hook lets an agent write, which sub-tickets a planned ticket gets, and how each ticket's state follows its branches and PRs in GitHub.

## Requirements

### Requirement: Agents write to Plane only to keep tickets current

The Plane hook SHALL let agents read Plane. In the Auro project only, it SHALL let them create work items with no priority, date or estimate, update a work item's state and nothing else, add assignees and labels, add internal comments, and add links and relations. A write SHALL set only Todo, In Progress, In Review or Done, or Backlog when creating, and SHALL hold no mention. The hook SHALL block every other write.

#### Scenario: a ticket moves to In Progress (unit test)

- **WHEN** an agent updates an Auro work item's state to In Progress
- **THEN** `guard-plane.sh` exits 0

#### Scenario: nothing destructive (unit test)

- **WHEN** an agent deletes or archives a work item, edits a comment, logs time, creates a state, unassigns someone, removes a label, or empties a work item's assignees or labels
- **THEN** `guard-plane.sh` exits 2

#### Scenario: only the state changes (unit test)

- **WHEN** an agent's update carries a name, a description, a parent, assignees, labels, a priority, a date, an estimate, or a field the hook doesn't know, or its create carries a priority, a date or an estimate
- **THEN** `guard-plane.sh` exits 2

#### Scenario: known states only (unit test)

- **WHEN** an agent sets an Auro work item to Cancelled or to a state id the hook doesn't know, or updates one back to Backlog
- **THEN** `guard-plane.sh` exits 2

#### Scenario: no one is notified (unit test)

- **WHEN** an agent's comment has `access` EXTERNAL, or its comment or description holds `@[` or a mention tag
- **THEN** `guard-plane.sh` exits 2

#### Scenario: sprints wait for the upgrade (unit test)

- **WHEN** an agent adds a work item to a sprint or a module
- **THEN** `guard-plane.sh` exits 2

#### Scenario: another project (unit test)

- **WHEN** an agent creates or updates a work item, or adds a comment or a link, with any project id but Auro's
- **THEN** `guard-plane.sh` exits 2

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
