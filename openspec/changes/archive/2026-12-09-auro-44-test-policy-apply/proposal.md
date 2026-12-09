Tier: T2

# AURO-44: `auro test-policy` and `auro apply`

Plane: AURO-44 (L-001, "auro test-policy and auro apply") and AURO-22 (D-005, "Policy test runner in CI"), as one change, by Thahsan's call on 3 Dec. Author: Kasun (`kasun`). Reviewer: Thahsan, who also writes the locked tests (ADR-008). The plan is to be approved and its tests locked before Fri 11 Dec. The build starts once AURO-74's loader is on `develop`, which is due by 11 Dec, and the change is due merged by Wed 16 Dec.

## Why

A policy repo can't reach the registry or be tested on its own today.

- **Nothing writes the registry from a policy repo.** Northwind's rules and policies reach Postgres only through `demo/northwind/seed.sql`, copied from the Cedar files by hand, with a unit test holding the copy equal. So `docs/data-model.md`'s first principle, that the registry is loaded from the client's repo by `auro apply`, isn't true yet. Nor is ADR-003's "a person makes it live with `auro apply --ref <sha>`".
- **Nothing tests a policy repo in its own CI.** `demo/northwind/cases.yaml` runs only inside this repo's Go tests, through `authorizer -cases`. That command prints answers and compares nothing. ADR-026 puts the runner in the `auro` CLI, with the Authorizer's own evaluator, and ADR-029 says a rule that no case matches fails CI. Neither exists, so a client's policy repo has no gate, and `cmd/auro` has only `--version`.

Who has it:
- The tech lead, who applies a policy change.
- A compliance officer, whose policy PR needs a gate that fails on a broken rule.
- AURO-165's Rules screen and the console's Policies screen, which show what the last apply wrote.

Why now: AURO-74 (PL-001) gives both commands the repo they read. That's `repo.Load` over `rules/` and `policies/`, with each rule's registry fields and hash, and the client's pins in `defaults.yaml`. Its loader lands by Fri 11 Dec, and the sprint plan has this change merged by Wed 16 Dec.

Tier T2: apply writes the rules that every decision is made under, and both commands carry locked acceptance tests.

## What Changes

- **`auro test-policy [dir]`** reads the client repo at `dir` (default `.`) with Auro's defaults embedded in the CLI, through `repo.Load`. It takes the principals, groups and resources its cases name from the registry database at `DATABASE_URL`, as `authorizer -cases` does. It builds the ruleset with `policy.Build`, runs every case in `cases.yaml` (or `--cases <path>`) through `policy.Evaluate`, and compares each answer with the case. It fails on:
  - a case that answers wrongly
  - a `known_failure` case that now passes
  - an active rule that no case matched
  - a repo or ruleset that `repo.Load` or `Build` refuses, named by file
- **`auro apply --ref <ref>`** resolves the ref to one commit and loads the repo at that commit. It builds the ruleset first and refuses whatever the Authorizer would refuse. Then, in one transaction, it:
  - opens a `registry.apply` row
  - upserts `registry.rule` and `registry.policy` by key, as changed only when the content hash differs
  - retires the rules and policies the repo no longer holds
  - rebuilds the `policy_rule` and `policy_scope` rows of the policies it holds
  - closes the row as `applied`, with counts per kind, and notifies `auro_apply`

  A failed apply leaves a `failed` row and changes nothing else. Applies run one at a time, in the order their rows start. The CLI writes Postgres directly, and `--by` names who applied (design.md, decision 1).
- **`internal/policycases`** keeps each case's expectations as well as its call. It also gains one compare, which `test-policy` and Northwind's Go test share.
- **Northwind's cases and seed:** four cases in `cases.yaml`, one for each rule no case matched, and one seeded model, Model E, which `pii-stays-in-canada` needs (decision 8).
- **CI:** a Go test in the `go` job runs `test-policy` on Northwind's repo against seeded Postgres. A rule change that breaks a case fails the PR.
- **Docs:** `cmd/auro/README.md` covers both commands. `docs/data-model.md` notes that apply writes rules and policies only, until a later ticket. Its apply flow, and `flow-apply.svg`, show the CLI writing.

## Non-goals

- **Principals, groups, resources, models, approvals and label mappings from the repo.** They stay seeded, and apply never writes them. A policy's scope may name one, and apply resolves its key or refuses. `docs/data-model.md`'s full apply needs a repo layout for each of those, which no plan has.
- **The list of policies a rule change touches,** D-005's "plain-language diff summary on PR". It's AURO-227, on `repo.Load` and `repo.Hash`.
- **The Authorizer reloading on `auro_apply`.** That's AURO-144. Until it lands, the Authorizer's five-minute rebuild picks up an apply.
- **The policy version on each decision.** That's AURO-224. AURO-74's plan marks it as blocking apply, and decision 2 in design.md records that it doesn't block.
- **Apply through the registry binary,** as `docs/data-model.md`'s flow draws it. That's F1, a follow-up ticket.
- **More than one shipped version of an Auro default.** `packs/` ships one, and a pin can only confirm it, as in AURO-74.
- **Changing an existing case in `cases.yaml`, or any seed row but Model E's.** Adding cases is part of this change.
- **The console,** and publishing the CLI for clients' CI. No release pipeline builds `auro` yet, and `make build-go` builds it here.

## Capabilities

### New Capabilities

- `policy-cli`: `auro test-policy`, which runs a policy repo's cases with the Authorizer's evaluator and fails on a broken rule, and `auro apply`, which writes a policy repo's rules and policies into the registry as one versioned apply.

### Modified Capabilities

None. `demo-environment`'s "HR payroll is out of the agents' reach" already names `auro test-policy` running `demo/northwind/cases.yaml`, and this change makes it literal without changing it.

## Impact

- **Go:**
  - `cmd/auro`: two subcommands.
  - `internal/policycases`: the expectations and the compare.
  - `internal/registry`: apply's writes, and a read of the non-rule rows for `test-policy`, in `queries.sql`, generated by `make generate`.
  - `cmd/authorizer`: the cases test uses the shared compare.
- **Demo data:** four cases in `demo/northwind/cases.yaml`, and Model E's three rows in `demo/northwind/seed.sql`. DAE and UAT gain Model E at their next reset.
- **Tables:** `registry.apply`, `rule`, `policy`, `policy_rule` and `policy_scope` are written by code for the first time. No migration. `auro_registry` already has SELECT, INSERT and UPDATE on `registry`, and DELETE on `policy_rule` and `policy_scope`.
- **Contracts:** none.
- **Jobs, flags and the request path:** no change to any. Apply changes what the Authorizer decides at its next rebuild.
- **Depends on:** AURO-74's `internal/policy/repo`, `packs.Repo`, `Source.Scopes` and `RuleRow.Version`, all on `develop` before the build starts.
