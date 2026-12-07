# Deviations: AURO-74

## -Loader

- **Group 1a is two sub PRs, `-Loader` and `-Pins`, stacked.** It came to about 1,055 changed lines against the plan's 450: 608 in `-Loader` and 447 in `-Pins`, with the fixes from review. `-Loader` reads rules and policies, checks them against `PolicyFile.json`, and returns every policy active. `-Pins` adds `defaults.yaml`, `not_applied`, `RuleRows`, `ScopeRows` and `policy.ScopeRow`, with their tests. Behaviour is as planned once both merge. Sabesan's decision, 3 Dec, for Thahsan to accept at the final PR. Low.
- **`Repo.RuleRows()` and `Repo.ScopeRows()`, not `Rules()` and `Scopes()`.** design.md gives `Repo` a field `Rules` and a method `Rules()`, which Go doesn't allow. Low.
- **`api/jsonschema/jsonschema.go`, a hand-written file in the generated folder.** It embeds the generated `*.json`, because `go:embed` reaches only a package's own folder, and `repo.Load` checks each file against them at run time, as design.md says. `make generate` leaves it in place. Sabesan's decision, 3 Dec, for Thahsan to accept at the final PR. Low.
- **`policy.Scope` lands in `-Loader`, and `policy.ScopeRow` in `-Pins`, not in `-Snapshot`.** The loader returns them. They're types only; `Source.Scopes` and `Build`'s use of them stay in `-Snapshot`. Low.
- **`Policy.BaseVersion` is the Auro library version a policy comes from, so an Auro default carries its own.** design.md says `"" unless a copy of an Auro default`. The seed gives both defaults `0.1.0`, and #515's contract says this, as agreed with Thahsan on #515. Low.
- **Fixtures are one Auro repo and one client repo under `testdata/`, changed in turn per refusal** with `fstest.MapFS`, rather than a fixture repo per refusal. Each refusal is still its own case. Low.
- **A rule file with no `@rule` is refused.** The spec doesn't list it, but `@rule` is the rule's description, and L-001's apply could write rows before `Build`, which already refuses it, runs. Sabesan's decision, 3 Dec, for Thahsan to accept at the final PR. Low.
- **Nothing passes the loader's warnings to `Build`.** design.md's Observability says Build's warnings gain "rule X is in no policy" from the loader, but the Authorizer builds from the registry, not the repo, and no task wires it. `Load` returns the warning; L-001's apply, the first caller in production, reports it. Kasun hears at task 4.3. Low.
- **`-Loader` is 608 changed lines, over the 600 cap.** `check-pr-size.sh` counts 596, because it excludes all of `api/jsonschema/**`, including the hand-written `jsonschema.go` (12 lines). A separate T0 fixes the count. Sabesan's decision, for Thahsan to accept at the final PR. Low.

## -Pins

- **The loader refuses more than the spec lists, from Piyal's review of #532.** Each is a mistake `Build` or apply would otherwise meet later:
  - a repo root that can't be read, or holds no `rules/`, `policies/` or `defaults.yaml`;
  - a `rules/` or `policies/` folder that can't be listed;
  - an `@outcome` that isn't `pending` or `route`, an `@outcome` on a permit, and `@outcome("route")` without `@route_to` or the other way round;
  - a rule file whose name isn't a `Key`;
  - a policy or `defaults.yaml` file with more than one YAML document;
  - a near-miss file name: a `.yml` file in `policies/`, a rule or policy file whose extension differs only in case, or a client root with `defaults.yml` or `Defaults.yaml` and no `defaults.yaml`. Each would otherwise be skipped, and a skipped pin file drops every Auro default the client meant to apply (Piyal's question on #533). Other files, such as `cases.yaml`, `resources/` and `README.md`, are still ignored with no warning.

  A rule's source also drops CRLF line endings, so its hash is the same on any checkout. Sabesan's decision, 3 Dec, for Thahsan to accept at the final PR. Low.

## -Move

- **Each pack file's header comment moved to its policy's YAML, and two rule comments name the rule they pointed at.** A header described the whole pack, so it sits above `policies/<key>.yaml`. `no-pii-export-by-vendor-agents` said "the read below" and `case-updates-need-approval` "the same gate", which meant nothing once each rule is its own file, so they name `no-pii-reads-by-vendor-agents` and `case-writes-need-approval`. Comments aren't part of a rule's source, so no hash or seed row changes. Low.

## -Snapshot

- **A scope row with the wrong column filled comes back from `RulesetScopes` with an empty value, and `Build` refuses it as naming nothing.** design.md lists it as its own refusal. `ScopeRow` has only `Value`, so the query folds the check in rather than add columns the snapshot never keeps. The refusal still names the policy. Low.
- **Until `-Scope`, a decision on a shared rule names the first of its policies by key.** `Match` holds one policy today; group 3 names each one. Nothing in the seed shares a rule, so no decision changes. Low.
- **`Build` refuses a scope `principal` that isn't a principal type, and a `resource` that isn't a resource type,** such as `principal: group:auditors`. design.md's "a key the snapshot doesn't hold" didn't cover a key the snapshot holds under another kind. Low.
- **The "repeats @id" check is gone.** design.md says it stays. Each key is now checked once, so it can't be reached, and "want its key" still refuses two keys carrying one `@id`, as the locked AURO-19 scenario expects. From Piyal's review of #547. Low.

## -Scope

- **A new `RulesetPolicies` query and `Source.Policies`.** Ordering a shared rule's matches needs each policy's origin, and the snapshot log must list an active policy with no rules (Piyal's notes on #547). Neither comes from `RulesetRules`, so a new query reads the active policies' key, version and origin. No schema or contract changes. Low.
- **Group 3 is two sub PRs.** It came to about 750 lines against the plan's 450, so `-Scope` decides by scope (tasks 3.1, 3.2 and 3.5), and `-ScopeLog` stacks on it with the snapshot log and the benchmarks (3.3 and 3.4). Low.

## -ScopeLog

- **The cache size is the replaced snapshot's.** A new snapshot's cache is always empty when the log line is written, so `authorizer.rules_loaded` reports `previous_cached_sets`: the combinations the snapshot it replaces met in its five minutes. Low.
- **A person in a scope is logged as `principal=person`.** The key comes from a name (ADR-022, S1 on #547). Low.
- **`BenchmarkEvaluateCold` is a new benchmark.** design.md asks for cold numbers, and `BenchmarkEvaluate` is warm only. Low.
- **The CI benchmark came from a one-off run on a scratch branch.** No CI job runs benchmarks, and a manual-trigger workflow only runs once it's on `develop`, so Thahsan asked for a push-triggered workflow on `AURO-74/sabesan/SharedRules-Bench`, deleted after the run ([run 47816754522](https://github.com/Type-B-Digital/auro/actions/runs/47816754522), 7 Dec, `typeb-ci-coolify-2`, 4-core AMD EPYC). Medians of ten: warm 25.0 µs after against 20.3 µs on `develop` in the same job, cold 64.0 µs, so set builds of 39.0 µs. A second attempt gave 24.3 and 60.8 µs, 36.4 µs of set builds. Both are under design.md's 50 µs stop, and the warm rise is far under its 1 ms stop. The laptop gave about 20 µs of set builds (#551), and Piyal's Mac about 5 µs. Low.

## Final PR

- **`repo.Load` refuses a file over 1 MiB.** With yaml.v3's alias limits, it stops a rule, policy or `defaults.yaml` file from expanding without bound. The refusals the "-Pins" section lists didn't include it. It has its own test, "a file over the size limit". Low.
- **`preview.go` and `cmd/auro` didn't change, though proposal.md's blast radius names them.** `Preview` already runs through `evaluate`, so scope reached it without a change, and `TestPreviewScope` checks it (task 3.2). Loading a policy repo in `auro test-policy` is L-001's (AURO-44), so `cmd/auro` has nothing of AURO-74's. Low.
