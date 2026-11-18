# Deviations: AURO-107 Preview, scene 4 through MCP, and the reload loop

## Group 1: unit tests pinned to the old seed (Low)

Seeding the case system's tools and the five rules broke three unit tests that pinned the seed as it was. tasks.md doesn't name them, so they're listed here. None is locked.

- `internal/registry/ruleset_test.go` (AURO-19): it expected no tools ("the seed's arrive with AURO-107") and 14 rules. It now expects the three tools and 19 rules, and 13 when the starter isn't applied.
- `internal/policy/packs_test.go` (AURO-19): each pack's rule list gains the new keys, and the annotation check pins `case-updates-need-approval` to `finance-leads` and `1d` too.
- `internal/decisionlog/writer_test.go` (AURO-18, Thahsan's): its setup added its own `case-system`/`update_case` tool, which now clashes with the seeded one on `registry.tool`'s `UNIQUE (connector, tool_name)`. It uses the seeded tool instead. Thahsan confirmed on 16 Nov that nothing of his touches the file now, and it isn't in AURO-18's locked suite.

`internal/registry/northwind_test.go`'s existing "Northwind's cases" subtest now reads the file through the same decoder as the new scenarios, so it refuses unknown fields too.

The tools' ids are `5eed0400-...0009` to `000b`, not the next free ones, because AURO-76's #286 seeds `0005` to `0008`. The plan names no ids.

AURO-89's locked "every name is the seed's" now fails on the `tool:` keys, as the `decision-contract` delta says it would. Its suite no longer runs in CI, and `internal/registry/northwind_test.go` covers the delta's three scenarios against the seeded database instead.

## Group 2: Preview

### The benchmark doesn't back "under 1 ms" (Medium)

design.md's performance line expects a 50-tool `tools/list` to cost under 1 ms, from about 14 µs for one Cedar decision (ADR-029). `BenchmarkPreview` measures one 50-tool list on two machines:

| Case | Windows laptop, three runs | Apple M3 (Thahsan, #320) |
|---|---|---|
| The intake agent, one principal | 0.97 to 1.09 ms | 0.29 ms |
| The Applicant helper for Maya, two principals | 1.63 to 2.09 ms | 0.48 ms |
| `BenchmarkEvaluate`, one call | 20 to 24 µs | 8 µs |

So the list is under 1 ms on the M3 and over it on the laptop, and both differ by about the same factor as `Evaluate`. A delegated call runs a pass for each principal, which the figure didn't count. Thahsan confirmed this deviation on #320; whether design.md's line changes is settled separately. A CPU profile puts about 96% of `Preview`'s time in AURO-19's `Evaluate`: Cedar's `Authorize` and building each call's context record. So `Preview` adds almost nothing, and making the list faster means changing `Evaluate`, which is outside this change. The demo's list has three tools, about 0.1 ms. The benchmark stays, with both cases, so the number is there for whoever picks this up.

### The identities come from the seed (Low)

design.md's test strategy has the test add `agent:intake-agent`'s and `vendor_agent:applicant-helper`'s identities if the seed lacks them. AURO-8's seed (#293) holds both, and AURO-76's (#286) holds Copilot's, so the test adds none. It reads every seeded identity from the database and fails if any of the three agents has none, instead of adding one, because `registry.principal_identity` is `UNIQUE (issuer, subject)` and a second row would clash. A case whose principal has no identity, the shadow agent, gets an issuer the seed doesn't hold, so `Preview` and `Evaluate` both answer `unknown_principal`. Thahsan raised the plan's old wording on #190 (11 Nov), and the amendment in #233 already rewrote it.

### Where the tests live (Low)

The spec's "Northwind's gateway cases" is a subtest of `internal/registry`'s `TestNorthwind`, because it needs the seeded database, the seed's tools and its identities, which that test already loads. "Refusals and no snapshot", and the benchmark, are in `internal/policy/preview_test.go`, on the Northwind packs in memory. That file also checks a stale snapshot, a nil `Holder`, a nil `Now`, and a gated call that stays pending, so evaluating as approved fails without Docker too.

`Preview` treats a nil `Holder` as one holding no snapshot, so it answers `unavailable` rather than panicking. design.md's doc comment doesn't say, and the code's comment does.

## Group 3: `-Wire`

- **Low: `serve` takes the `Previewer`.** design.md says groups 3 and 4 edit only the wiring lines of `cmd/authorizer`. `serve` registers the gRPC services but had no way to reach the `Holder`, so it gains one argument, `preview`, which `run` builds on the same `Holder` as `Decide`'s rules. AURO-18's three `serve` calls in `main_test.go` pass `&policy.Previewer{}`, which answers `unavailable` as their nil rules do. No interface of AURO-18's changes.
- **Low: the parity test reads the seed's identities.** design.md says it adds the intake agent's identity, as the `Preview` tests do. As in group 2, AURO-8's and AURO-76's seeds hold all three agents' identities, so it adds none, and the shadow agent gets an issuer the seed doesn't hold. It also fails unless it compares all 21 gateway cases, pending ones among them.
- **Low: the parity test lives in `cmd/authorizer`.** design.md puts it "beside AURO-18's `Service.Decide`", in `internal/authorizer`. `TestDecideAndPreviewAgree` is in `cmd/authorizer/parity_test.go`, because it builds `Decide`'s rules with that package's `build` and `held`, the ones `run` uses, so it compares what the binary serves rather than a copy. `internal/authorizer` gains no test (found by the final PR's fidelity check, 18 Nov).
- **Low: two tests beyond the parity test.** The plan's group 3 has the parity test only. `TestExtMcpIsServed` calls ExtMcp on a running server, because without it, deleting the `Register` line would pass every test while the gateway got `Unimplemented`. `TestRunListsToolsWithItsOwnRules` starts `run` on the seeded database and lists the case system's tools as the intake agent, which keeps all three. Without it, `run` could give ExtMcp a `Previewer` on another `Holder`, and every list would come back empty with every other test passing (Piyal, #334, S1). It also lists them as the Applicant helper for Maya, the demo's caller, which keeps all three too. ExtMcp claims that `vendor_agent` as an `agent`, so its list holds only through `Resolve`'s gateway exception, which no other test reached through ExtMcp (Thahsan, #368).
- **Low: `cmd/authorizer/README.md` names ExtMcp.** The blast radius names the README for `reload.Run` only. Serving ExtMcp makes its first line, its log table and its test summary incomplete, so they gain ExtMcp, `extmcp.refused`, and the parity test.
- **Low: AURO-114's walkthrough runs the "agent sees only permitted tools" walk.** AURO-25's archived tasks hand it to whoever registers `extmcp`, which is this group. It needs AURO-114's MCP route (#305), which isn't merged, so this change closes without it, and AURO-114's walkthrough runs it once #305 merges (Sabesan's call on 18 Nov, and Thahsan is told). Until then, `TestDecideAndPreviewAgree` and `TestRunListsToolsWithItsOwnRules` show the list and the calls agree inside the Authorizer, but nothing has shown it through the gateway.

## Group 4: the reload loop moves to AURO-144 (Medium)

This change closes without group 4. `internal/policy/reload`, its README lines, swapping AURO-18's timer and its unit tests move to AURO-144, "AURO-107 follow-up: the policy reload loop" (Sprint 2, Harden). design.md's "If time runs short" ranks the reload loop first to drop, because AURO-18's timer covers the demo.

So the "Replicas keep a current snapshot" requirement is out of the `cedar-evaluator` delta, and no spec promises a reload loop that doesn't exist. Its scenarios were all unit tests, so no locked test changes. AURO-144 adds the requirement back with the code. These lines of design.md go with it:

- Test strategy: the `reload` tests, the stale log's test, and the rebuild under concurrent `Evaluate` and `Preview` with `-race`.
- Observability: `policy.reloaded`, `policy.reload_warning`, `policy.reload_failed` and `policy.snapshot_stale`. AURO-18's `authorizer.rules_loaded`, `authorizer.rules_warning` and `authorizer.rules_failed` stay, so a rebuild that keeps failing shows as `authorizer.rules_failed` every 5 minutes, not as a stale log at 15.
- Rollout: the Authorizer still rebuilds on AURO-18's timer, not on `NOTIFY` and the poll. Rolling back this change leaves the timer as it is.

Until AURO-144 lands, AURO-18's timer keeps the rules current. The Authorizer builds them at startup and every 5 minutes, and retries sooner while it holds none. A failed build keeps the last good rules, up to the 24-hour limit, after which it answers `unavailable`. An apply the registry no longer holds drops them at once. So a new apply takes up to 5 minutes to reach a replica, not seconds, and nothing logs a stale snapshot before 24 hours. The demo changes no rules, so a rule change for it goes in at least 5 minutes before, or with a restart before the demo starts. `Preview` and `Decide` read the same `Holder`, so a rebuild changes both at once.
