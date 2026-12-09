# Design: AURO-44 `auro test-policy` and `auro apply`

## Context

AURO-74 (PL-001) splits a policy repo into `rules/<key>.cedar` and `policies/<key>.yaml`, plus a client's `defaults.yaml`, and gives Go one loader:

- `repo.Load(auro fs.FS, clients ...fs.FS) (Repo, []string, error)` reads the repos.
- `Repo.Rules` and `Repo.Policies` are maps by key. `Repo.RuleRows()` and `Repo.ScopeRows()` give the rows `policy.Build` reads.
- Each `repo.Rule` carries the `registry.rule` fields apply writes, and `repo.Hash`.
- `packs.Repo` embeds Auro's defaults in every Go binary.

This change builds the two CLI commands on it. Everything in "Interfaces" follows AURO-74's approved design and its open loader PRs, #532 and #533, as of 3 Dec. If its API moves in review, this plan follows it, and the change is logged as a deviation.

Today:
- `cmd/auro` is a cobra root with `--version` only.
- `authorizer -cases` reads the latest applied ruleset from Postgres, answers each case and prints the answers. It compares nothing, so the Go tests do.
- Nothing but `seed.sql` writes `registry.apply`, `rule`, `policy`, `policy_rule` or `policy_scope`.
- The Authorizer rebuilds its ruleset every five minutes. `policy.ApplyChannel`, `auro_apply`, is declared, but nothing listens on it until AURO-144.

## Interfaces

No TypeSpec or `.proto` changes (decision 1). The CLI's surface:

```
auro test-policy [dir] [--cases <path>]
  dir       a client policy repo: rules/, policies/, defaults.yaml. Default "."
  --cases   default <dir>/cases.yaml, a PolicyCaseFile
  env       DATABASE_URL: a registry database, read only. It needn't hold an apply
  exit      0 every case passes · 1 a case fails, or the repo or ruleset is refused · 2 usage, file, config or database error

auro apply --ref <ref> --repo <name> [--by <person>] [dir]
  --ref     a branch, tag or commit in the Git checkout that holds dir
  --repo    the repository's name as config names it, such as northwind/policy
  --by      person:<key>, a registered person, recorded as applied_by_id. Required
            once the registry holds a registered person; left out only before then (decision 1)
  dir       the policy repo's folder in that checkout. Default "."
  env       DATABASE_URL: the registry, as auro_registry (decision 1)
  exit      0 applied · 1 refused or failed · 2 usage, config or database error
```

A registered person is declared or seeded, active and keyed, as AURO-89 defines it. Sign-in creates `observed` persons with no key ([queries.sql:17](../../../internal/registry/queries.sql#L17)), and apply writes no principal, so a fresh registry has none.

Go, beside AURO-74's packages:

```go
// internal/policycases
// Case is one PolicyCase: the call, and what the rules should answer.
type Case struct {
	Name         string
	Call         policy.Call
	Expect       policy.Result
	Rule         string // "" when the case names none
	ReasonCode   string
	RoutedTo     string // a model key, "" when none
	KnownFailure string
}

// Cases reads a case file as Parse does, keeping each case's expectations.
// Parse stays, as Cases with the calls only.
func Cases(b []byte) ([]Case, error)

// Check compares one answer with its case, and returns each field that
// differs as "<field>: want <x>, got <y>". Empty means it passes.
func Check(c Case, d policy.Decision) []string

// internal/registry
// Entities reads everything Ruleset reads but the rules and scopes, in the
// caller's REPEATABLE READ, read-only transaction, so test-policy and apply can
// build a repo's rules against them. It needs no applied apply, so a first
// apply can build, and it leaves ApplyID zero. Ruleset keeps ErrNoApply.
func Entities(ctx context.Context, tx pgx.Tx) (policy.Source, error)

// readSource, unexported, holds Ruleset's reads without its transaction-mode
// check. Ruleset keeps the check and calls it with the rules and scopes,
// Entities calls it without them, and Apply calls it inside its write
// transaction for the read-back (decision 5).
func readSource(ctx context.Context, q *queries.Queries, rules bool) (policy.Source, error)

// Apply writes r's rules and policies as one apply (decisions 4 to 7).
type ApplyInput struct {
	Repo      repo.Repo
	Ref       string
	CommitSHA string
	RepoName  string
	AppliedBy uuid.NullUUID // a registered person; null only while the registry holds none
	Version   string        // the binary's buildinfo.Version, kept in the summary
}

type Counts struct{ Added, Changed, Retired int }

type ApplySummary struct {
	ID       uuid.UUID
	Rules    Counts
	Policies Counts
	// PreviousVersion is the auro_version the latest applied apply before this
	// one recorded: "" when it recorded none, nil when there was none.
	PreviousVersion *string
}

func Apply(ctx context.Context, pool *pgxpool.Pool, in ApplyInput) (ApplySummary, error)
```

`registry.apply.summary` becomes `{"rules": {"added": 0, "changed": 1, "retired": 0}, "policies": {…}, "auro_version": "0.5.0"}`. The seed's `{"rules": 19, "policies": 3}` stays, because no code reads `summary` today.

Apply's output is the counts, the apply id and the commit. It adds a line saying no one was recorded when `--by` was left out. It also adds one warning line when the latest applied apply before it recorded an `auro_version` other than its own, or none, as the seed's records none. The warning names both versions and doesn't refuse (Thahsan, #531).

## Decisions

### 1. Apply writes Postgres from the CLI

Thahsan's call on #531, 3 Dec: (a). `registry.Apply` is the same under both options, and (b) needs a contract on `develop` first, Git credentials on the server and probably a dependency. `docs/data-model.md`'s flow draws (b), where the CLI asks the registry binary, which fetches the ref from the client's Git and writes. The two options:

| | (a) The CLI writes Postgres, chosen | (b) The registry binary writes, F1 |
|---|---|---|
| How | `auro apply` resolves the ref in the local checkout, reads that commit's files, and calls `registry.Apply` with a pool on `DATABASE_URL`, as `auro_registry` | `auro apply` calls a new registry endpoint with the ref. The registry fetches the commit from the client's Git and calls `registry.Apply` |
| Who applied | `--by person:<key>`, checked to be a registered person: declared or seeded, active and keyed. It's self-asserted: whoever holds the database credential is trusted | The caller's console session or token, through `internal/identity` |
| New pieces | None | An endpoint in TypeSpec, on `develop` first. Git credentials on the server. Probably a Git library, which is a new dependency |
| UAT | An ssh tunnel to UAT's Postgres, as whoever resets UAT does | A call to the registry's URL |
| Size | Fits 16 Dec | Doesn't fit 16 Dec |

So (a) now and (b) later loses nothing but the CLI's few lines. Task 2.5 redraws the data-model flow for (a). **F1**, a follow-up with its own ticket and the endpoint on `develop` first, is apply through the registry binary, as the flow drew it.

Who applied, under (a):
- `--by person:<key>` names a registered person, recorded as `applied_by_id`. It's self-asserted, which Thahsan accepted until F1, since the database credential already allows any write. F1 is where it stops being self-asserted.
- `applied_by_id` is nullable, so `--by` may be left out while the registry holds no registered person. The row then records no one, and the output says so.
- Once a registered person exists, leaving `--by` out exits 2. So does a `--by` naming no registered person. Both happen before any row is written.

Under (a), apply reads the commit, not the working tree:
1. `git -C <dir> rev-parse --verify <ref>^{commit}` gives the commit.
2. `git -C <dir> rev-parse --show-prefix` gives the folder's path in the checkout.
3. `git archive <commit> <prefix>` streams that folder.
4. Go's `archive/tar` extracts only `rules/*.cedar`, `policies/*.yaml` and `defaults.yaml` into a temporary folder, which `os.DirFS` hands to `repo.Load`.

It uses the `git` binary and the standard library only. A ref that doesn't resolve exits 2 before any row is written.

### 2. AURO-224 doesn't block apply

AURO-74's plan marks AURO-224, the policy version on each decision, as blocking apply, because `registry.policy` keeps only the current version. Thahsan's call on #531, 3 Dec: apply goes ahead, and the other options are dropped. Those were refusing a version change until AURO-224 lands, and waiting for it.

`docs/data-model.md`'s principle 5 already makes the apply row the version:
- Every decision carries `apply_id`.
- `registry.apply.commit_sha` names the commit that holds each policy's text.

That holds only if the latest applied apply is the one whose rows are deciding. Decision 6 makes that true when applies overlap.

### 3. test-policy takes its entities from a registry database

Kasun's call, 3 Dec. Cases name principals, groups and resources, and no repo declares those yet (proposal, non-goals). So `test-policy`:
1. Reads them with `registry.Entities`, in one REPEATABLE READ, read-only transaction.
2. Puts the repo's `RuleRows()` and `ScopeRows()` in their place.
3. Builds with `policy.Build`.

This is exactly what the Authorizer would hold after applying that repo to that database. Any role that can read `registry` will do, `auro_authorizer` included.

A client's policy CI therefore needs a seeded registry database, as this repo's CI has. Thahsan accepted that for the MVP on #531. When a later ticket declares entities in the repo, `test-policy` stops needing one.

### 4. Changed means the content hash differs

- **A rule's hash** is `repo.Hash`, the hash `seed.sql` already stores. So applying Northwind's repo over the seed changes no rule.
- **A policy's hash** is the hex sha256 of its canonical JSON: `key`, `name`, `origin`, `version`, `base_version`, `maps_to`, the scope with each kind's values sorted, `rules` in order, and `status`. A pin moving a default to `not_applied` is a change.

`seed.sql` hashes `"<key> <version>"`, so the first apply over the seed changes the three policies once, and the summary says so. After that, an unchanged repo changes nothing.

A row the repo holds again after it was retired is reactivated, with `retired_at` cleared, and counted as added.

### 5. Apply builds before it writes, and again before it commits

Before writing, and after its `running` row (decision 6), apply builds the ruleset it's about to write: `Entities` plus the repo's `RuleRows()` and `ScopeRows()`, through `policy.Build`. A refusal fails the apply, so it can't write a ruleset the Authorizer would refuse. `Entities` needs no applied apply, so the first apply to a registry builds too.

Inside its transaction, after the writes, it reads the ruleset back and builds it again. That catches any gap between what the repo says and what was written, such as a scope key that resolved to the wrong row, or an entity retired between the first build and the write. A refusal rolls back.

`Ruleset` refuses any transaction but a repeatable read, read-only one ([ruleset.go:28](../../../internal/registry/ruleset.go#L28)), and apply's write transaction is read-write. So `Ruleset`'s reads move into the unexported `readSource`, which has no mode check. `Ruleset` keeps its check and calls it, so the Authorizer reads exactly as it does today. Apply's read-back calls `readSource` in its own transaction, which sees its own writes, with the Authorizer's queries.

### 6. One apply at a time, in the order they write

`LatestApply` picks the applied row with the latest `started_at` ([queries.sql:112](../../../internal/registry/queries.sql#L112)), and `Ruleset` puts its id on every decision. Suppose two applies each wrote their `running` row before either held a lock, and the later row's apply wrote first. Then `LatestApply` would name the commit that isn't deciding, on every decision after it (S2 on #531). So apply serialises before it writes its row, and `started_at` follows the order applies write in:

1. Apply takes one connection from the pool and takes a session-level `pg_advisory_lock` on a fixed key. If `pg_try_advisory_lock` finds the lock held, apply first prints that it's waiting, naming the `running` apply, and then waits.
2. A short transaction on that connection inserts the `running` row, and commits, so a failure has a row to mark. Its `started_at` is Postgres's `now()`, set in the insert, never the CLI's clock. Under decision 1 the CLI runs on people's own machines, and two laptops' clocks a few minutes apart would bring this problem back through `LatestApply`'s `ORDER BY started_at`. The column has no default, so the insert has to say so.
3. The build before writing (decision 5) reads the entities in its own REPEATABLE READ, read-only transaction.
4. The write transaction is REPEATABLE READ, read-write. Its snapshot is taken at its first statement, which runs once the lock is held, so it sees every earlier apply's rows. Under READ COMMITTED, the read-back's statements could each see a different registry. Inside the transaction, apply:
   - writes
   - reads back and builds (decision 5)
   - notifies `auro_apply` with `pg_notify`, which Postgres delivers only on commit
   - sets the row `applied`
   - commits

   Nothing else writes `rule`, `policy`, `policy_rule` or `policy_scope`, so a serialisation failure is a fault, and it fails the apply.
5. On any error it rolls back, and a short transaction on the same connection sets the row `failed` with the error.
6. It releases the lock. If the unlock fails, the connection is closed rather than returned to the pool, which releases the lock.

A process killed mid-apply leaves a `running` row, and its session's end releases the lock. Nothing reads `running` rows, because `LatestApply` reads `applied` ones, and the risks say how to spot one.

### 7. What apply writes

All of this is by key, and nothing is deleted except link rows, as `docs/data-model.md` says:

- **Rules:** insert new ones with a UUIDv7 id made in Go. A rule has changed when its hash or its `origin` differs, so a key that moves between `packs/` and a client repo takes its new origin. Update the `origin`, `condition`, `action`, `effect`, `description`, `content_hash`, `status`, `updated_at` and `last_apply_id` of each changed rule. Retire active rules the repo no longer holds.
- **Policies:** the same, with `name`, `origin`, `base_version`, `version`, `maps_to`, `status` from the pins, and `content_hash`.
- **`policy_rule`:** deleted and inserted again for every policy the repo holds, with `position` in file order, and deleted for retired policies.
- **`policy_scope`:**
  - `principal_type` and `data_class` go in `target_value`.
  - `group`, `principal` and `resource` keys are resolved to their row's id in `target_id`, among active rows only. A key that resolves to nothing fails the apply, naming the policy and the key.
  - Scopes are deleted for retired policies.

A rule or policy that hasn't changed isn't written, so its `last_apply_id` keeps naming the apply that last changed it. A policy's hash already covers its `origin` (decision 4).

### 8. A rule that no case matches fails, from the start

ADR-029 says so, and Thahsan confirmed on #531 that there's no warning period. A rule is matched when it's in a case's answer's `Decision.Matched`, which holds what `Evaluate` reports for that answer ([evaluate.go:158](../../../internal/policy/evaluate.go#L158)):
- a `forbidden` deny holds the forbids and the routes
- an `approval_required` answer, pending at the gateway or a deny elsewhere, holds the gates, the permits and the routes
- an allow holds the permits, plus the routes when it's routed
- a `no_permit` deny holds nothing

So a permit counts only through a case it allows, and a forbid only through a case it denies. Only rules held by an `active` policy count, so a default the client doesn't apply needs no cases.

Thahsan ran the check on `develop` for #531. Northwind's 33 cases match 15 of its 19 rules. The other four are all in `northwind-access`, so this change adds one case for each to `cases.yaml`. What adding a passing case does to the tests that read the file:
- `cmd/authorizer`'s cases test counts `len(calls)`, so it still passes.
- AURO-74's locked harness reads `len(f.Cases)`, so it still passes.
- AURO-89's locked "every name is the seed's" checks names against a fixed `seedKeys` list ([cases_test.go:126](../../../tests/acceptance/auro-89-decision-contract/cases_test.go#L126)), not against the seed. The list has no `payroll`, `policy-library` or `model-e`, so each new case adds a failure there. That subtest has been red since AURO-107 took the suite out of CI, and AURO-63 logged the same failure for its payroll cases as a Low deviation. `internal/registry/northwind_test.go` checks the names against the seeded database instead. Task 0.3 logs a Low deviation like AURO-63's, and nothing in CI changes.

Changing an existing case is still out of scope. The four cases:

| Rule | Case | Answer |
|---|---|---|
| `finance-reads` | Jordan, a Finance lead, reads `data_source:payroll` | allow, `allowed`, `finance-reads` |
| `staff-read-public-and-internal` | Maya reads `data_source:policy-library` with `internal`, through Connect | allow, `allowed`, `staff-read-public-and-internal` |
| `vendor-agents-read-for-a-person` | Copilot reads `data_source:policy-library` for Maya with `internal`, through Connect | allow, `allowed`, `vendor-agents-read-for-a-person`. Maya's side matches `staff-read-public-and-internal` too |
| `pii-stays-in-canada` | The intake agent invokes `model:model-e` with `pii` | deny, `forbidden`, `pii-stays-in-canada` |

Jordan is the only Finance lead, and the staff policies library holds only `internal` data, so none of the first three matches another of Northwind's permits.

`pii-stays-in-canada` can't be reached with the seed as it is:
- `pii-to-approved-model` routes every `pii` call to a model not approved for `pii` over to Model Y, before the deciding set runs.
- Model Y is the only model approved for `pii`, and it's in Canada.
- On the hook and through Connect, the route denies first, and only the route is matched.

AURO-19's locked test reaches it by adding `model-u` on top of the seed, so the rule is a backstop that stays.

So the seed gains one model, Model E (`model-e`):
- It's hosted in the US and approved for `internal`, `public` and `pii`, as AURO-19's `model-u` is.
- Its rows are a `resource`, a `model` and a `model_approval`, like Model X's.
- It isn't keyed `model-u`, because AURO-19's test inserts that key itself.
- It has no gateway target, so no caller can ask for it, and no rule names it.

**Thahsan confirmed Model E on #531, 3 Dec.** He ran the four cases with Model E over the seed:
- Each case answers as the table says, no rule is left unmatched, and none of the 33 existing answers moves.
- With Model E in `seed.sql`, every unit suite that loads the seed passes.
- So does every locked suite that loads the seed and needs no stack, except AURO-89's, which was already red (above).

On DAE and UAT, Model E sits only in the registry's tables:
- The console has no model list. Its "Models" entry has no link, and `console.tsp` has no models route.
- Nothing reaches Model E through the gateway, because it has no target.
- `gateway-decisions`' "the routes" names its three models exactly, so it's unaffected.

Task 0.3 adds the four cases and Model E after the plan merges and before the tests lock. It also checks that `authorizer -cases` answers each case as the table says, and that no rule is left unmatched.

### 9. Two stacked sub PRs

The change is about 900 lines, so a final PR with no sub PRs would be over the 600-line cap (S4 on #531). It goes as two stacked sub PRs into the feature branch, then the final PR:
1. `AURO-44/kasun/TestPolicyAndApply-TestPolicy`, about 400 lines: `test-policy`, the shared compare and `Entities`.
2. `AURO-44/kasun/TestPolicyAndApply-Apply`, about 500 lines, stacked on the first: apply.

Task 0.3's cases and Model E are one small commit on the feature branch before the tests lock.

## Data changes

No migration and no backfill. `seed.sql` gains Model E's three rows, and `cases.yaml` gains four cases (decision 8). No existing row or case changes. Rollback is a revert. A bad apply is undone by applying the previous commit: what it retired comes back as added.

## Test strategy

Locked tests (Thahsan, `/tests-from-plan`), from `specs/policy-cli/spec.md`:
- **Every `test-policy` scenario.** They run the command's Go entry point against a testcontainers Postgres loaded from the migrations and `seed.sql`, with copies of `demo/northwind/policy/` in temporary folders.
- **Every apply scenario.** They use a temporary Git repo holding a copy of Northwind's policy folder, committed as each scenario needs. Each one checks the registry rows, the latest applied apply, and `LISTEN auro_apply`. "Two applies at once" runs two applies on one database.
- **"Apply and test-policy agree"** runs both against one database.

CI needs `git` and Docker, and the `go` job has both. On Kasun's Windows laptop, the locked tests run in WSL from a Linux test binary, as AURO-210's did.

Unit tests:
- `policycases.Check`, field by field.
- `Cases` against `Parse`.
- The policy hash, which ignores scope order.
- The tar extraction, which ignores other files and refuses a path outside the folder.
- `Apply`'s counts, including reactivation and a rule whose origin changes.
- `Entities` on a registry with no apply.
- Northwind's gate in the `go` job.

Walkthrough (task 3.5): apply Northwind's repo to DAE once a frozen branch carries it, and read the new row and the Authorizer's snapshot log.

## Non-functional requirements

- **Performance:** both commands run off the request path. Apply holds one lock for its few seconds and writes about 50 rows for Northwind. `test-policy` answers 37 cases in well under a second once the database is up.
- **Security:**
  - Apply writes as `auro_registry`, whose credential the person running it must already hold (decision 1). `DATABASE_URL` is never printed or logged.
  - Apply writes no principal, identity or group-member row, so it can't widen who is who. It can change every rule, which is why it builds first and the person is recorded.
  - Errors still deny: a failed apply leaves the last applied ruleset deciding.
- **Privacy:**
  - Output and logs carry case names, rule keys, policy keys, counts and commit ids only.
  - Cedar text appears only in a refusal that quotes the rule at fault, and rules hold no personal information.
  - `test-policy` writes no decision row (ADR-022).
- **Accessibility:** N/A.

## Rollout and rollback

- **The CLI:** `make build-go` builds `bin/auro`. Nothing deploys it.
- **The seed:**
  - `seed.sql` stays the way DAE and UAT are loaded. Each gains Model E at its next reset (decision 8).
  - The first apply over a seeded database changes the three policies' hashes (decision 4) and nothing else.
  - A UAT reset puts the seed back.
- **The Authorizer:** it picks up an apply at its next five-minute rebuild, until AURO-144 listens on `auro_apply`.

Within an hour of the first apply to DAE (task 3.5), whoever ran it checks two things:
- the new `registry.apply` row is `applied` with the expected counts
- the Authorizer's snapshot log names the new apply id

Rollback is applying the previous commit, or a UAT reset.

## Observability

Apply logs one `slog` line when it starts and one when it ends. They carry the apply id, ref, commit, repo name, the counts or the error, and the duration. The Authorizer's existing snapshot log shows the apply id it built. `test-policy` reports on stdout and stderr, with no logging of its own.

## Risks

- **A wrong rule goes live on the next rebuild.** Apply builds the ruleset first, and the PR's `test-policy` gate runs before the merge. But a rule that builds and passes its cases can still be too broad. Rollback is the previous commit.
- **The CLI carries Auro's defaults.** Apply writes the defaults embedded in the binary that runs it, so an old CLI can apply old defaults. Three things guard it:
  - The summary records `auro_version`.
  - Apply warns when the last apply's version isn't its own (Interfaces).
  - A pin that doesn't match the shipped version refuses (AURO-74).

  Thahsan accepted this for the MVP on #531.
- **Self-asserted `--by`.** Anyone with the registry credential can name another person. Thahsan accepted it until F1, because the credential already allows any write (decision 1).
- **A fresh registry can't pin Auro's defaults yet.** `approved-models` routes to `model-y`, and `privacy-act-starter`'s gates name `finance-leads` as approvers. `Build` refuses a route to an unregistered model and approvers that aren't a registered group, and apply writes no entity. So a first client deployment needs its models and groups in the registry before it pins either default. Until a later ticket declares entities, they're seeded.
- **A stuck `running` row.** A killed apply leaves one. Nothing reads it. A query for rows `running` longer than ten minutes finds it, and the row can be set to `failed` by hand.
- **Model E in the demo** (decision 8). It sits in the registry's tables on DAE and UAT, and nothing serves it. Thahsan confirmed it on #531.
- **AURO-74 slips past 11 Dec.** The build waits for it. Group 1's compare and `Cases` don't need the loader, so they can start first.

## Clashes

- **AURO-74:** its loader, `packs.Repo`, `RuleRows()`, `ScopeRows()`, `Source.Scopes` and `RuleRow.Version` are this change's inputs. Its blast radius lists `cmd/auro` too, and task 0.4 checks what it adds there before group 1 starts. Its `-Move` PR edits the comments in `cases.yaml` and `seed.sql`, and its locked harness runs the whole case file, so Sabesan hears about the four cases and Model E before task 0.3.
- **AURO-227 (`auro policy diff`):** another subcommand in `cmd/auro`. Whichever merges second rebases its root command.
- **AURO-144:** the reload on `auro_apply`, which this change notifies and doesn't listen on.
- **AURO-224:** not blocking (decision 2).

## Stop and amend, specific to this plan

- Apply needs to write any table beyond `registry.apply`, `rule`, `policy`, `policy_rule` and `policy_scope`.
- A case task 0.3 adds doesn't answer as decision 8's table says, or a rule is still unmatched.
- AURO-74's `repo.Load` or `Source` differs from its approved design in a way that changes this plan's interfaces.
- Any change to an existing case in `cases.yaml`, or to a seed row other than Model E's.

## I'm not sure about

Kasun, 3 Dec, with Thahsan's answers from #531:

- **Rule coverage.** ADR-029 makes a rule that no case matches fail the run. Six of Northwind's 19 rules are named by no case's `rule`. They may still be matched as permits, and task 0.3 finds out. If they aren't, adding cases to `cases.yaml` moves `cmd/authorizer`'s pinned count and other plans' locked tests. Is a warning for an unmatched rule acceptable until then, or must it fail from the start?
  - *Thahsan:* fail from the start. Adding cases breaks no locked test, and four cases cover the four unmatched rules (decision 8).
- **CI needs a database.** `test-policy` reads principals and resources from a seeded registry (decision 3), so a client's policy CI needs Postgres too, until entities have a repo layout. Is that acceptable for the MVP?
  - *Thahsan:* accepted for the MVP.
- **The defaults are in the CLI.** Apply writes the Auro defaults embedded in the binary that runs it, so an old CLI applies old defaults. The summary's `auro_version` shows which, and a pin that doesn't match refuses. Is that enough, or should apply refuse a CLI older than the registry's last apply?
  - *Thahsan:* accepted for the MVP, with a warning when the last apply's `auro_version` isn't the CLI's. It isn't a refusal (Interfaces).
- **A self-asserted `--by`.** Under decision 1 (a), anyone with the registry's database credential can record any person as the one who applied. Is that acceptable until (b), given the credential already allows any write?
  - *Thahsan:* accepted until F1 (decision 1).
