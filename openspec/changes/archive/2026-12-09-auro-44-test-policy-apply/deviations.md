# Deviations: AURO-44 `auro test-policy` and `auro apply`

Task 0.3's coverage list, 3 Dec: empty. After `make db-reset`, `authorizer -cases demo/northwind/cases.yaml` answered all 37 cases, and every one of the seed's 19 rules is in some answer's `matched`. `TestNorthwind` passed, so each case, the four new ones included, answers as it says. `make check-go` passed on Kasun's laptop except `internal/evidence`'s `TestFile` and `internal/api`'s `TestEvidenceDownloadRowFailureIsNotAFileFailure`. Those two fail on Windows only, over a symlink privilege and a locked temp folder, and both passed in WSL.

- **Low.** AURO-89's locked "every name is the seed's" (`tests/acceptance/auro-89-decision-contract/cases_test.go:126`) fails on task 0.3's four cases. Its fixed `seedKeys` list has no `data_source:payroll`, `data_source:policy-library` or `model:model-e` (design.md, decision 8). The subtest has been red since AURO-107 took the suite out of CI, as AURO-63 logged for its payroll cases. `internal/registry/northwind_test.go` checks the names against the seeded database, which holds them. The test stays as locked.
- **Low.** Task 0.3 moves `cmd/authorizer/parity_test.go`'s count of gateway cases from 24 to 26. Two of the four cases name no entry point: Jordan on payroll, and the intake agent to Model E. The plan didn't name this unit test, which isn't locked. AURO-63 moved the same count from 21 to 22.

Task 0.4, 4 Dec: design.md's Interfaces compared with AURO-74's `-Loader` (#532, merged into its feature branch), `-Pins` (#533) and `-Move` (#539), both still open. These match design.md:
- `repo.Load(auro fs.FS, clients ...fs.FS) (Repo, []string, error)`
- `Repo.Rules` and `Repo.Policies`, maps by key
- `RuleRows()` and `ScopeRows()`
- `repo.Rule`'s fields, with `repo.Hash`
- `packs.Repo`

`-Pins` adds `policy.Scope` and `policy.ScopeRow`. `Source.Scopes` and `RuleRow.Version` wait for `-Snapshot`, which isn't open yet, so 0.4 stays open until it is. None of the three adds anything to `cmd/auro`. `-Move` merges with task 0.3's commit without a conflict. Task 1.1 starts before AURO-74 is on `develop`, as design.md's Risks allow, because `Cases` and `Check` don't need the loader. Task 1.2 waits for 0.6, because its check builds with the registry's scopes.

Task 0.4, finished 4 Dec: AURO-74's `-Snapshot` (#547, open) compared with design.md's Interfaces. `-Pins` (#533) and `-Move` (#539) have merged into AURO-74's feature branch.
- `Source.Scopes []policy.ScopeRow` and `RuleRow.Version` arrive as design.md expects. `repo.RuleRows()` sets `Version` from the policy.
- `Ruleset` reads the scopes in a new `readScopes`, with a new `RulesetScopes` query. That fits task 1.2's `readSource(rules bool)`: the rules and scopes go together, and `Entities` reads neither.
- `Build`, `Decision` and `Match` keep their exported signatures. `Build` adds the shared-rule merge and the scope checks inside it.
- `cmd/auro` isn't touched.

Nothing here changes this plan's Interfaces. `-Snapshot` edits `ruleset.go` and `queries.sql`, as task 1.2 will, so 1.2 still waits for task 0.6.

AURO-74's last two PRs, read 7 Dec: `-Scope` (#550, merged into its feature branch) and `-ScopeLog` (#551, open).
- **Low.** #550 adds `Source.Policies []policy.PolicyRow` (each active policy's key, version and origin), `repo.Repo.PolicyRows()`, and a `RulesetPolicies` query that `Ruleset` reads. `Build` takes each policy's version and origin from those rows, and ranks a shared rule's policies by origin, the client's own first. So `test-policy` and apply's builds put `PolicyRows()` beside `RuleRows()` and `ScopeRows()`, where design.md's decisions 3 and 5 name only the last two. `readSource`'s `rules` flag covers the policies too: `Ruleset` reads them, and `Entities` doesn't. Without the rows, those builds could rank shared rules differently from the Authorizer's, and 1.2's check and "apply and test-policy agree" would fail. No signature in Interfaces changes, so the plan follows AURO-74's API, as Context says it would.
- #551 adds only the Authorizer's logging: `Snapshot.Policies()`, `SharedRules()` and `CachedSets()`. Nothing here uses them.
- Sabesan's two points for L-001 (7 Dec):
  - With refusals, `repo.Load` returns an empty `Repo`, which must never be applied, because it would retire every policy. Task 2.1 adds a unit test that a refused repo writes and retires nothing.
  - `matched` now lists a shared rule once per policy. Decision 8's coverage already works by rule key, so task 1.3 counts distinct keys.

Group 1, on `-TestPolicy`, from 4 Dec:

- **Low.** Task 1.1: `Check` writes each line as `<field>: want "<x>", got "<y>"`, where design.md's Interfaces has no quotes. The quotes show a missing value as `""`, such as no winning rule. `routed_to` is written as the case file spells it, `model:<key>`, though `Case.RoutedTo` holds the key, as design.md says.
- **Low.** Task 1.2: `Entities` refuses any transaction but a repeatable read, read-only one, as design.md's Interfaces says it runs in, through the check `Ruleset` already had, now shared as `snapshotOnly`. So `Ruleset`'s refusal reads "registry: reading the ruleset needs…" where it read "registry: the ruleset needs…". No test or log query matches that text.
- **Low.** Task 1.1: `Check` has one caller, `test-policy`, which Northwind's gate runs in the `go` job. proposal.md's Impact says `cmd/authorizer`'s cases test uses the shared compare, but task 1.1's check and decision 8 leave it unchanged, still counting lines, and the code follows them. `internal/registry/northwind_test.go` keeps its own compare (final `/self-review`, 9 Dec).
- **Low.** Task 1.3: cobra's own errors, such as an unknown flag or command or a second folder, exit 2, as Interfaces' "2 usage" says, where the scaffold exited 1 on any error. `main` now calls `execute`, which returns the exit code, so a test can run the CLI in-process. A `dir` that isn't a folder also exits 2, as a file error, before `repo.Load` would refuse it with 1.

Task 1.3's locked scenarios, 8 Dec: all nine of `test-policy`'s pass in WSL. WSL has Docker and git but no Go, and the harness runs `go build ./cmd/auro` itself, so the test binary, `auro` and `authorizer` were cross-compiled for Linux on Windows from the same tree, and a stand-in `go` on the run's `PATH` copied the prebuilt binary to the path the harness named. With the known-failure check, the unmatched-rule check, or the de-duplication of shared rules taken out, "the mark outlives the bug", "a rule with no case" and `TestUnmatched` each fail.

Tasks 2.2 and 2.5 start on `-Apply`, 4 Dec, before group 1 is finished, because neither needs AURO-74's code. `-TestPolicy` merges into `-Apply` as it moves.

- **Low.** Task 2.2: the commit reader, `cmd/auro/commit.go`, lists the policy repo's folder with `git ls-tree -r -z <commit>:<folder>` and reads each file it keeps with `git cat-file blob`, where design.md's decision 1 has `git archive <commit> <prefix>`. `git archive` writes each file as a checkout would. CRLF comes out of an LF commit when the repo's `.gitattributes`, a local attributes file or `core.autocrlf`, as Git for Windows often sets it, says so, and `export-ignore` leaves a file out. A rule's hash would then depend on who applies it, and a policy left out would be retired. `cat-file` gives the commit's own bytes. Unit tests set each of those and read the commit's bytes back, and they fail with `git archive` (`/self-review`, 8 Dec). The tree is named from the top level, so the reader adds `rev-parse --show-toplevel` to decision 1's two `rev-parse` calls, and every path comes out relative to the folder.
- **Low.** Task 2.2: the reader refuses a `--ref` that starts with `-`, so it can't reach `git` as an option.
- **Low.** Task 2.2: the reader checks the names of only the files it keeps. Its check has a path outside the folder refused, and `../rules/x.cedar` is now skipped, because no file apply doesn't read is ever written. Before this, a name Windows can't hold, such as `notes: v1.md` anywhere in the folder, refused every apply run on Windows (Piyal, S1 on #569). A kept file still refuses the tree if its name isn't UTF-8, or if the system would write it outside the folder or not at all, as Windows would `rules/..\x.cedar`.
- **Low.** Task 2.2: the reader refuses the tree when a file apply reads is a link or a submodule, or `rules` or `policies` isn't a folder, where it skipped them. `test-policy` reads the working tree, which follows a link, so a linked `defaults.yaml` was applied as no file, turning off every Auro default while the gate passed (Thahsan, B1 on #575). Each of the reader's refusals, these and the names above, now fails the apply's row and exits 1, as a refused repo does, where it exited 2 with no row.
- **Low.** Task 2.2: the reader also refuses a near miss of a name apply reads, which is that name with its case folded or `.yml` for `.yaml`, such as `defaults.yml`, `Defaults.yaml`, `policies/x.YAML` or `Policies/`, and anything under a `defaults.yaml` folder. It skipped them and exited 0, turning off every Auro default or retiring a policy. `repo.Load` refuses most of them but never saw them, and on a disk that ignores case `test-policy` reads `Defaults.yaml` and `Policies/` as apply's names (Thahsan, S2 on #575). Two edges: a repo with both `defaults.yaml` and `defaults.yml` is refused, where `repo.Load` ignores the second, and a file named only by its extension, such as `policies/.yaml`, is now written for `repo.Load` to refuse, where it was skipped.
- **Low.** Task 2.2: every `git` call runs with `--no-replace-objects`, so a `refs/replace/` entry can't have `ls-tree` and `cat-file` read other files than the ones the commit in `commit_sha` holds (Thahsan, #575).

The stack, 8 Dec:

- **Medium.** Decision 9's two sub PRs become five, because each would pass ADR-007's 600-line cap. `-TestPolicy` was 625 lines with task 1.4, against the plan's estimate of 400, and `-Apply` was 713 with only tasks 2.2 and 2.5, against 500. Most of it is tests, and 216 lines are the regenerated `flow-apply.svg`. Kasun's call. It's still a stack, as Thahsan's S4 on #531 asked, in this order:
  1. `-TestPolicy`: tasks 1.1 to 1.3
  2. `-Gate`: 1.4 and 1.5
  3. `-Apply`: 2.2. It reverts 2.5's commit, which `-ApplyCommand` brings back.
  4. `-ApplyWrite`: 2.1
  5. `-ApplyCommand`: 2.3 to 2.5

  tasks.md keeps its two groups, so Build 1 covers the first two branches and Build 2 the last three.

Task 2.1, 8 Dec:

- **Medium.** Task 2.1 came to about 920 changed lines, so it's three sub PRs where the stack above had one, `-ApplyWrite`. Kasun's call. Each is stacked on the one before, after `-Apply` and before `-ApplyCommand`:
  1. `-ApplyWrite`: the apply's row, the rules, the policies, their `policy_rule` rows and the counts
  2. `-ApplyScope`: the `policy_scope` rows, the read-back, and the `failed` row with its refusals
  3. `-ApplyLock`: the lock, who applied and the version that last applied, where task 2.1 is ticked

  The stack is now seven sub PRs, and Build 2 covers the five from `-Apply` to `-ApplyCommand`.
- **Low.** `registry` already had a type `Apply`, AURO-162's record of the apply that last wrote a policy. It's renamed `ApplyRecord`, so the function keeps design.md's name. Only `reader.go` names the type, and `internal/api` reads its fields.
- **Low.** For Sabesan's point, `Apply` refuses a repo that holds no policy, as `repo.Load`'s empty `Repo` does, and its row is `failed`. Without that check the test fails, because the empty repo retires every rule and policy.
- **Low.** Decision 6 sets the `failed` row on the apply's own connection. A query cancelled in flight closes that connection, so the row stayed `running` with no error (Piyal, S1 on #571). `Apply` then sets it `failed` on another of the pool's connections, which needs nothing the first one held. `TestApplyCancelled` cancels an apply with its policy update in flight, and fails without this.
- **Low.** The read-back compares the policies, rules and scopes it reads with the repo's, in any order, as well as building them (decision 5). A build alone wouldn't catch a scope key that resolved to the wrong row. Its refusal names the policy or rule whose rows differ, and for a scope its kind, never the value (Thahsan, #575).
- **Low.** Decision 7 says a scope key that resolves to nothing fails the apply, naming the policy and the key. `writeScope`'s backstop, for a row retired between `buildFirst`'s snapshot and the write, names a person's key as "a person", since it comes from their name (ADR-022). Task 2.2 also exports `internal/policy/repo`'s `maxFile` as `MaxFile`, so the reader writes no more of a file than `repo.Load` reads, and proposal.md's Impact doesn't list that package (Thahsan, #575).
- **Low.** `ApplyInput` gains `Waiting func(running uuid.NullUUID)`, which `Apply` calls before it waits for the lock, so the CLI can print decision 6's waiting line. `Apply` itself prints nothing.
- **Low.** `Apply` checks who applied before taking the lock, and returns an error wrapping a new `ErrAppliedBy` with no row written, so decision 1's rule holds for any caller, not only the CLI.

Task 2.3, 8 Dec, on `-ApplyCommand`. Its check: all 16 of apply's locked scenarios pass in WSL, run as task 1.3's were, and so do test-policy's nine.

- **Low.** `ApplyInput` gains `Refusal`, `repo.Load`'s error. The spec's "a failed apply" requirement gives a refused apply a `failed` row naming the file at fault, and `repo.Load` refuses before `Apply` would build. So the CLI passes the refusal on, and `Apply` fails its row with it.
- **Low.** `registry` gains `RegisteredPerson` and its query, which turn `--by person:<key>` into the principal's id. `ApplyInput.AppliedBy` stays an id, as Interfaces has it, and `Apply` still checks it.
- **Low.** design.md's non-functional requirements say `DATABASE_URL` is never printed. pgx's parse error holds the URL, masking its password only as best pgx can, so both commands print `DATABASE_URL can't be parsed` in its place (Piyal, on #573, fixed in c6d91af). A connect error is still pgx's, naming the host, login and database but never the password, so whoever runs the command can see which server refused it.
- **Low.** `main` cancels the command's context on Ctrl-C or SIGTERM, so an interrupted apply sets its row `failed` and removes the commit's files, where it left the row `running` and the files on disk. The design accepts a row left `running`, so this is insurance (Thahsan, #575).

Task 2.4's check, 8 Dec: against `make up` and `make db-reset` on Kasun's laptop, the README's `test-policy` passed all 37 cases, and its `apply` exited 0, changing the seed's three policies and nothing else, with the warning that the last apply recorded no version.

- **Low.** Task 2.4's note in `docs/data-model.md` also says that each Authorizer replica picks an apply up at its five-minute rebuild until AURO-144 listens on `auro_apply`. Task 2.5's text said every replica reloads on the notification.
