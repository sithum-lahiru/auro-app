# Tasks: AURO-107 Preview, scene 4 through MCP, and the reload loop

Foundations first, and in order of importance (design.md, "I'm not sure about"): scene 4 first, then `Preview`; the reload loop is last, and the first to drop if time runs short. Groups of under 600 changed lines each, excluding generated code, as stacked sub PRs into `AURO-107/sabesan/Preview-Mcp-Reload`. Sizes are estimates from 10 Nov. Thu 26 Nov is the freeze.

The gate before group 1: this plan merged, and Thahsan's locked tests from `specs/` committed. Code may be prepared locally on top of AURO-19's feature branch, if Thahsan accepts design.md's proposal, but nothing is pushed until AURO-19's final PR is on `develop` and this feature branch is rebased onto it.

## 1. Scene 4 and the demo's beats through MCP (`-Scene4`, about 300 lines)

- [x] Confirm the connector name `case-system` against AURO-114's MCP service name, once AURO-114's plan is up
- [x] Check the demo's beats can run: #230 on `develop` (the gateway names the person), AURO-19's registered type deciding the actor on the gateway (#241), AURO-117 exposing `send_case_file`, and AURO-25 listing a forbidden tool (#234). Whatever isn't there, the cases still pass through `-cases`, and the intake agent's cases carry the demo through the gateway. Checked on 18 Nov: all four are on `develop`, AURO-117 as #348
- [x] `demo/northwind/seed.sql`: the case system's three tools and their `registry.tool` rows, `case-updates-need-approval` in the starter, `intake-agent-uses-case-tools`, `applicant-helper-uses-case-tools`, `people-call-case-tools-through-an-agent` and `case-files-stay-in-the-agency` in `northwind-access`, and the apply's summary; the packs' files to match
- [x] `demo/northwind/cases.yaml` gains the seven MCP calls (the intake agent's `send_case_file` among them) and the Applicant helper's five, plus Copilot's `search_cases` call for Maya, `no_permit`; for Maya: `search_cases` allowed, `send_case_file` denied, `update_case` pending and then allowed when approved, and acting for no one denied; the `write` cases stay, and the comment above scene 4 is rewritten, since it says D-002 makes the `write` gate a `call` rule and that the keys stay as AURO-89's locked test lists them
- [x] Unit tests: the packs still match the seed, and the `decision-contract` delta's three scenarios, reading the seed's keys from a seeded database
- [x] The locked tests under `tests/acceptance/auro-107-preview-mcp-reload/` pass. They need only AURO-19's `-cases`
- [x] `make check` is green

## 2. Preview (`-Preview`, about 200 lines)

- [x] `policy.Previewer`, `Preview` and `ErrNoSnapshot`, as design.md; a nil `Now` means `time.Now`
- [x] Unit tests: the `Preview` scenarios, with an identity added for `agent:intake-agent` and each answer compared with `Evaluate` on the `Call` built by key
- [ ] A `Preview` benchmark for a 50-tool `tools/list`, which backs design.md's under-1-ms figure. The benchmark is in, but it measures 1 to 2 ms (deviations.md)
- [x] `make check` is green

## 3. `extmcp` and the parity test, if this lands after AURO-18 (`-Wire`, about 100 lines)

- [x] Check `develop` for AURO-18 and AURO-25, and take design.md's row for what's there. Without AURO-18, skip to group 4. Checked on 17 Nov: both are on `develop` (#271, #289), and AURO-25 handed this group the registration (its archived tasks.md)
- [x] The unit test: `Decide` with no token and `Preview` agree on each of Northwind's gateway cases, pending ones included, with AURO-18's `Service` on a fake `Log` and a fake `Approvals`, and the intake agent's identity
- [x] With AURO-25 too: `extmcp` registered with one `Decider` holding `Service.Decide` and `Previewer.Preview`
- [x] `make check` is green

## 4. The reload loop (`-Reload`, about 500 lines)

This group may slip past the freeze. AURO-18's 5-minute timer covers the demo until it lands.

Moved to AURO-144 on 18 Nov, with the "Replicas keep a current snapshot" requirement (deviations.md). This change closes without it, so these stay unticked.

- [ ] `internal/policy/reload.Run`: `LISTEN` on `policy.ApplyChannel` on one held connection, the 5-second retry with no rules, the 30-second poll against the last good snapshot's `ApplyID`, the 5-minute rebuild, the stale age from its `BuiltAt`, the logs and warnings
- [ ] `cmd/authorizer/README.md`: what `reload.Run` does and logs, and that a transaction-mode pooler in front of Postgres leaves a replica on the 30-second poll alone
- [ ] If AURO-18 is on `develop`: check its readiness reads `Holder.Current(now).BuiltAt()`; if it follows the timer, stop for AURO-18 (design.md, "Readiness"). Then `cmd/authorizer` calls `reload.Run` in place of its timer, which goes with its `authorizer.rules_*` logs
- [ ] Unit tests in package `reload` with `dbtest`, an injected clock and ticks, and the rebuild under `-race`
- [ ] `make check` is green

## 5. Close

- [x] Merge `develop`, then `/self-review`. AURO-19's final PR has archived its change by then, so `openspec/specs/cedar-evaluator/` exists for this change's MODIFIED requirement, which archive refuses without it
- [x] The final PR into `develop` says which change takes the wiring if groups 3 and 4 didn't do it, and archives this change. It also says that `run` still builds `Decide` with no `Approvals`, so through the binary a list offers `update_case` as pending, and a call to it answers `unavailable` until AURO-28 or AURO-30 fills `Approvals`. The parity test's pending cases agree only because of its fake `Approvals` (Piyal, #334)
