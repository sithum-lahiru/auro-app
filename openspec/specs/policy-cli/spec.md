# policy-cli Specification

## Purpose

The `auro` CLI's policy commands: `auro test-policy` checks a policy repo's rules against its cases with the Authorizer's own evaluator, and `auro apply` writes a policy repo's rules and policies into the registry as one recorded apply (ADR-003, ADR-026, ADR-029).

## Requirements

### Requirement: test-policy runs a repo's cases with the Authorizer's evaluator

`auro test-policy [dir]` SHALL read the client policy repo at `dir`, `.` by default, with Auro's defaults built into the CLI. It SHALL take the principals, groups and resources its cases name from the registry database at `DATABASE_URL`, build the ruleset as the Authorizer builds it, and answer every case in `<dir>/cases.yaml`, or in `--cases <path>`, as the Authorizer's evaluator answers it. It SHALL write no decision row.

#### Scenario: Northwind's repo passes

- **WHEN** `auro test-policy demo/northwind/policy --cases demo/northwind/cases.yaml` runs against a database loaded by `make db-reset`
- **THEN** it exits 0, prints a line for each of the file's cases, names no rule as matched by no case, and `decisions.decision` holds as many rows as before

#### Scenario: a refused repo names its file

- **GIVEN** a copy of `demo/northwind/policy/` whose `northwind-access.yaml` names `no-such-rule`
- **WHEN** `auro test-policy` runs it
- **THEN** it exits 1 before answering any case, and its error names `policies/northwind-access.yaml` and `no-such-rule`

#### Scenario: no database

- **WHEN** `auro test-policy` runs Northwind's repo with `DATABASE_URL` unset, and again with it naming a server that refuses the connection
- **THEN** each run exits 2 and prints no case line

### Requirement: test-policy compares each answer with its case

`auro test-policy` SHALL compare `expect` with the result, and, when the case gives them, `rule` with the winning rule, `reason_code` with the reason code and `routed_to` with the model the call is routed to. It SHALL print one line per case, and for each failing case its name, the field, what was expected and what came back. It SHALL exit 0 when every case passes, 1 when any fails or the repo or ruleset is refused, and 2 on a usage, file, configuration or database error.

#### Scenario: a broken rule fails

- **GIVEN** a copy of `demo/northwind/policy/` in which `case-files-stay-in-the-agency.cedar`'s `forbid` is changed to `permit`
- **WHEN** `auro test-policy` runs it with `demo/northwind/cases.yaml`
- **THEN** it exits 1, and names each case that expected `case-files-stay-in-the-agency` to deny, with `deny` expected and the result it got

#### Scenario: each kind of mismatch is reported

- **GIVEN** a case file with three cases that each match Northwind's answer except for one field: a `rule` naming another rule, a `reason_code` of `no_permit` where the answer is `forbidden`, and a `routed_to` of `model:model-x` where the call is routed to `model:model-y`
- **WHEN** `auro test-policy` runs it against Northwind's repo
- **THEN** it exits 1, and names all three cases, each with the field that differs, what was expected and what came back

### Requirement: a known failure that passes fails the run

A case marked `known_failure` SHALL count as passing while its answer differs from what it expects, and SHALL be reported as a known failure. When its answer matches, the run SHALL fail, naming the case, so the mark is removed.

#### Scenario: the mark outlives the bug

- **GIVEN** a case file whose one case is a Northwind case that passes, with `known_failure: "fixed by AURO-0"` added
- **WHEN** `auro test-policy` runs it against Northwind's repo
- **THEN** it exits 1, and names the case as a known failure that now passes

#### Scenario: a known failure still failing

- **GIVEN** that case with its `expect` reversed, and still marked `known_failure`
- **WHEN** `auro test-policy` runs it
- **THEN** it exits 0, and reports the case as a known failure

### Requirement: a rule that no case matches fails the run

Every rule held by an active policy SHALL appear in the matched rules of at least one case's answer. Otherwise the run SHALL fail, naming each such rule (ADR-029).

#### Scenario: a rule with no case

- **GIVEN** a copy of `demo/northwind/policy/` with `rules/staff-read-payroll-on-sundays.cedar`, a `forbid` whose condition no Northwind case meets, added to `northwind-access.yaml`'s rules
- **WHEN** `auro test-policy` runs it with `demo/northwind/cases.yaml`
- **THEN** it exits 1 and names `staff-read-payroll-on-sundays` as matched by no case

#### Scenario: an unapplied default's rules need no case

- **GIVEN** a copy of `demo/northwind/policy/` whose `defaults.yaml` pins only `privacy-act-starter`
- **WHEN** `auro test-policy` runs it with `demo/northwind/cases.yaml`
- **THEN** no rule of `approved-models` is named as matched by no case

### Requirement: apply reads one commit and refuses what the Authorizer would

`auro apply --ref <ref>` SHALL resolve the ref to one commit, and read the repo as that commit holds it, not as the working tree holds it. It SHALL refuse anything the Authorizer's build would refuse, before it writes. It SHALL print a summary, and exit 0 when applied, 1 when refused or failed, and 2 on a usage, configuration or database error.

#### Scenario: an uncommitted edit isn't applied

- **GIVEN** Northwind's repo committed unchanged, with `finance-reads.cedar` then edited in the working tree and not committed
- **WHEN** `auro apply --ref HEAD` runs over the seed
- **THEN** `finance-reads`' `content_hash` is the committed file's, and the summary changes no rule

#### Scenario: a ref that doesn't resolve

- **WHEN** `auro apply --ref no-such-branch` runs
- **THEN** it exits 2, and `registry.apply` gains no row

### Requirement: each apply is recorded

`auro apply` SHALL open a `registry.apply` row with the ref as given, the commit, the repo's name and the person `--by` names. In the same transaction as its writes, it SHALL close the row as `applied`, with a summary of what it added, changed and retired per kind and the CLI's version, and notify `auro_apply` with the apply's id. When the latest applied apply before it recorded a version other than the CLI's, or none, it SHALL print a warning naming both, and apply as usual.

#### Scenario: Northwind's repo over the seed

- **GIVEN** a database loaded by `make db-reset`, and Northwind's repo committed unchanged
- **WHEN** `auro apply --ref <that commit> --by person:jordan.blake` runs
- **THEN** it exits 0, a new `registry.apply` row is `applied` with that commit and Jordan's principal as `applied_by_id`, the summary adds and retires no rule or policy and changes no rule, the latest applied apply is the new row, and a listener on `auro_apply` receives its id

#### Scenario: an apply by another version of the CLI warns

- **GIVEN** a database whose latest applied apply recorded an `auro_version` other than the CLI's
- **WHEN** Northwind's repo is applied
- **THEN** it exits 0, its row is `applied`, and its output holds one warning naming both versions

### Requirement: apply records who applied

`--by person:<key>` SHALL name a registered person: declared or seeded, active and keyed. `--by` MAY be left out only while the registry holds no registered person, and then the row SHALL record no one and the output SHALL say so. A `--by` naming no registered person, or left out while one exists, SHALL exit 2 before any row is written.

#### Scenario: the first apply to a migrated, unseeded registry

- **GIVEN** a database with the migrations run and no seed, and a committed repo holding only `rules/staff-use-models.cedar`, a `policies/staff-models.yaml` holding it with no scope, and a `defaults.yaml` that pins no default
- **WHEN** `auro apply --ref <that commit>` runs without `--by`
- **THEN** it exits 0, its row is `applied` with no `applied_by_id`, its output says no one was recorded, and the next build of the ruleset holds `staff-use-models` and no Auro default's rule

#### Scenario: who applied is required once people are registered

- **WHEN** `auro apply` runs over the seed without `--by`, and again with `--by person:no-such-person`
- **THEN** each run exits 2, and `registry.apply` gains no row

### Requirement: apply writes rules and policies by key

In the apply's transaction, `auro apply` SHALL insert new rules and policies and update those whose content hash differs, setting `last_apply_id` on each row it writes. It SHALL retire the active rules and policies the repo no longer holds, deleting none, and rebuild the `policy_rule` and `policy_scope` rows of the policies it holds.

#### Scenario: the same commit twice

- **WHEN** Northwind's repo is applied at one commit, then again at the same commit
- **THEN** the second apply is `applied` with nothing added, changed or retired, and no rule's or policy's `last_apply_id` names it

#### Scenario: a changed rule

- **GIVEN** a commit whose only change is `case-files-stay-in-the-agency.cedar`'s condition
- **WHEN** it's applied
- **THEN** the summary changes one rule, that rule's `condition` and `content_hash` are the file's, its `last_apply_id` is the new apply, and every other rule's `last_apply_id` is unchanged

#### Scenario: a removed rule is retired, not deleted

- **GIVEN** a commit that removes `finance-reads` from `northwind-access.yaml` and deletes its file
- **WHEN** it's applied
- **THEN** `registry.rule` still holds `finance-reads`, with status `retired` and `retired_at` set, no `policy_rule` row names it, and the next build of the ruleset holds no rule `finance-reads`

#### Scenario: a scope written from the repo

- **GIVEN** a commit that adds `policies/finance-leads-only.yaml`, holding `finance-reads` and scoped to `group: [finance-leads]` and `data_class: [internal]`
- **WHEN** it's applied
- **THEN** the policy is `active` and `custom`, and `registry.policy_scope` holds two rows for it: `group` with `target_id` naming the `finance-leads` group, and `data_class` with `target_value` `internal`

#### Scenario: an unpinned default isn't applied

- **GIVEN** a commit whose `defaults.yaml` pins only `privacy-act-starter`
- **WHEN** it's applied
- **THEN** `approved-models` has status `not_applied`, and the next build of the ruleset holds none of its rules

### Requirement: apply writes no entity

`auro apply` SHALL write no principal, identity, group, group member, resource, model, approval or label mapping row. A scope that names a group, principal or resource SHALL use the active row that already holds its key.

#### Scenario: declared and observed rows are untouched

- **WHEN** Northwind's repo is applied over the seed
- **THEN** `registry.principal`, `principal_identity`, `group`, `group_member`, `resource`, `model`, `model_approval` and `label_mapping` hold exactly the rows they held before

### Requirement: a failed apply changes nothing but its own row

An apply that is refused or fails SHALL leave its `registry.apply` row `failed`, with an `error` naming the file, policy or rule at fault and no request or rule content. It SHALL leave every other row as it was, and notify nothing. Two applies SHALL never write at once, and their rows SHALL start in the order they write, so the latest applied apply is always the one whose commit the rows hold.

#### Scenario: a scope naming an unknown group

- **GIVEN** a commit whose `northwind-access.yaml` is scoped to `group: [no-such-group]`
- **WHEN** it's applied
- **THEN** it exits 1, its apply row is `failed` with an `error` naming `northwind-access` and `no-such-group`, every rule, policy, `policy_rule` and `policy_scope` row is unchanged, the latest applied apply is the one before, and nothing arrives on `auro_apply`

#### Scenario: a rule the Authorizer would refuse

- **GIVEN** a commit whose `finance-reads.cedar` reads an attribute the Cedar schema doesn't declare
- **WHEN** it's applied
- **THEN** it exits 1, its row is `failed` naming `finance-reads`, and every other row is unchanged

#### Scenario: two applies at once

- **WHEN** two applies of different commits start together
- **THEN** one is `applied` and the other either waits and then applies on top of it, or fails naming the apply in progress, no rule or policy row holds a mix of the two commits, and the latest applied apply is the one whose commit the rows hold

### Requirement: the Authorizer decides with what apply wrote

After an apply, the ruleset the registry yields SHALL be the one the applied commit's repo builds. That's the same ruleset `auro test-policy` builds from that commit against the same database.

#### Scenario: apply and test-policy agree

- **GIVEN** Northwind's repo at a commit that changes `case-files-stay-in-the-agency.cedar`
- **WHEN** it's applied, and `authorizer -cases demo/northwind/cases.yaml` runs against the database
- **THEN** every case's answer equals the answer `auro test-policy` gives for it from that commit

### Requirement: CI runs test-policy on Northwind's repo

CI's `go` job SHALL run `auro test-policy` on `demo/northwind/policy/` with `demo/northwind/cases.yaml` against a seeded database, so a PR whose rule change breaks a case fails.

#### Scenario: the gate (unit test)

- **WHEN** `make check-go` runs
- **THEN** a test runs `auro test-policy` on Northwind's repo against a database loaded from the migrations and `seed.sql`, and fails when it doesn't exit 0
