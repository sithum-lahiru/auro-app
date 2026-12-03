## MODIFIED Requirements

### Requirement: Every PR behind a final PR was approved

The `approvals` job SHALL fail a final PR while any merged PR into its feature branch, the `-Plan` PR included, lacks an `APPROVED` review from someone other than its author. Every merged `-Plan` PR SHALL also have an `APPROVED` review from an account in the `PLAN_REVIEWERS` repository variable other than its author. For a T2 change, every `-Plan` PR opened by an account other than the tech lead SHALL also have an `APPROVED` review from the tech lead, and the job SHALL fail when the tech lead's account isn't in `PLAN_REVIEWERS`.

#### Scenario: an unapproved sub PR

- **WHEN** a final PR opens and one merged PR into its feature branch has no `APPROVED` review from someone other than its author
- **THEN** `approvals` fails, naming that PR

#### Scenario: approved afterwards

- **WHEN** that PR receives an `APPROVED` review that meets its rules and the final PR's checks rerun
- **THEN** `approvals` passes

#### Scenario: a plan needs a plan reviewer

- **WHEN** a merged `-Plan` PR has no `APPROVED` review from an account in the `PLAN_REVIEWERS` repository variable other than its author
- **THEN** `approvals` fails, naming that PR

#### Scenario: no plan reviewers set

- **WHEN** the `PLAN_REVIEWERS` repository variable is empty or unset
- **THEN** `approvals` fails, saying the variable isn't set

#### Scenario: the tech lead isn't on the list

- **WHEN** the change is T2 and the account in the `TECH_LEAD` repository variable isn't in `PLAN_REVIEWERS`
- **THEN** `approvals` fails, with a message naming both variables

#### Scenario: a T2 plan needs the tech lead

- **WHEN** the change is T2 and a `-Plan` PR opened by an account other than the one in the `TECH_LEAD` repository variable has no `APPROVED` review from the `TECH_LEAD` account
- **THEN** `approvals` fails, naming that PR

#### Scenario: a T2 plan the tech lead wrote

- **WHEN** the change is T2, the `TECH_LEAD` account opened a `-Plan` PR, that PR has an `APPROVED` review from another account in `PLAN_REVIEWERS`, and every other merged PR into the feature branch meets its rules
- **THEN** `approvals` passes

#### Scenario: a pass names each plan's reviewers

- **WHEN** `approvals` passes
- **THEN** its log names each `-Plan` PR with the accounts in `PLAN_REVIEWERS` that approved it
