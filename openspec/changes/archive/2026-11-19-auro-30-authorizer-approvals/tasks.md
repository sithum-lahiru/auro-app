# Tasks: AURO-30 the Authorizer's approvals

Foundations first. Four groups of under 600 changed lines each, excluding generated files, go as stacked sub PRs into `AURO-30/mthahzan/AuthorizerApprovals`. The sizes are estimates and include tests. A group that passes 600 lines is split, which needs no amendment (ADR-007).

These are the waits (design.md, decision 8):

- **Groups 1 to 4** start once the plan merges and its tests are locked. AURO-28, which group 3 builds on, merged into `develop` as #326 on 17 Nov, and the feature branch already holds it.
- **The walkthrough** (5.2) waits for AURO-107 and AURO-114 on `develop`.

The dates work to Thahsan's: this change's final PR by Wed 25 Nov, a day before the freeze.

## 0. Before code

- [x] 0.1 The reviewer is Thahsan, who also locks the tests, under an ADR-008 exception for AURO-30. That line goes to `develop` in its own T0 PR, as #278 did for AURO-28, covering the plan PR and the sub PRs. Done when it has merged and `proposal.md` links it. Merged as #331 on 17 Nov
- [x] 0.2 `/tests-from-plan auro-30-authorizer-approvals`, run by Thahsan once the plan merges. Type-check against throwaway stubs of design.md's interfaces, because the packages don't build yet. Done when `scripts/check-locked-tests.sh auro-30-authorizer-approvals` passes on the feature branch. Locked as e632f8fd on 17 Nov: 16 files
- [x] 0.3 Thahsan rewrites the Plane ticket to this plan's scope, with "Tier: T2." first, because agents can't write to Plane. Rewritten on 18 Nov, and moved to In Progress
- [x] 0.4 Resolve #271's F1 thread, linking the plan PR, once it merges. It was already resolved; a reply on 18 Nov links #335 to #338
- [x] 0.5 Thahsan files two tickets for after the demo, because agents can't write to Plane. Done when their ids are in design.md's Risks and proposal.md's non-goals. Filed on 18 Nov as AURO-142 (F1) and AURO-143 (F2):
  - **F1:** bind an approval to its rule. `Decide` evaluates once with `approved` false to find the gate, and `Consume` matches `a.rule_id` against it
  - **F2:** the console labels a `pending` row with no approval "Sent for approval" (`result-label.ts`, `DecisionFilters.tsx`). Something like "Held for approval" fits both

## 1. The log's ids (`-Resolve`, about 300 lines)

- [x] 1.1 `internal/decisionlog`: split `build` into `resolve` and the row, and add `Resolved`. `Append` passes the ids to `before`. `Queue` passes `nil`
- [x] 1.2 `internal/registry`: `DB` and `FindPrincipal`, by issuer and subject, with `ObservePrincipal`'s two reads calling it. Then `Lookup` and `Bound` in `internal/decisionlog`, using `FindPrincipal` and `lookUp`'s keys
- [x] 1.3 `internal/authorizer`: `Log`'s new signature, and every fake and caller that uses it
- [x] 1.4 Tests on `dbtest`:
  - `before` sees the ids the row records, for a principal already seen and for one observed in the same call.
  - `Lookup` matches `resolve` for a seen principal, including an actor sent as `agent` whose principal is a `vendor_agent`, and for a tool found by connector and name.
  - `Lookup` returns nil for an unseen principal, and adds none.

  Verify `make check` is green

## 2. Deciding (`-Decide`, about 550 lines)

- [x] 2.1 `internal/authorizer`: the new `Approvals`, `Fit`, `Opening` and `ErrNoApprovers`, and the causes `no_gate` and `no_approvers`
- [x] 2.2 `Decide` in design.md's order:
  - the gateway's pending path
  - `Find` on a gate with no token, then the approved evaluation whatever it answers
  - reusing a waiting approval when no single approved one fits, with `authorizer.approval_reused`
  - the hook and Connect recording pending with no approval
  - the lost race in both forms, with the matched loser reopening under `first`'s gate, and the context checked before the second write
- [x] 2.3 The log lines `authorizer.approval_ambiguous` and `authorizer.approval_raced`, and `approved` on `authorizer.decided`
- [x] 2.4 `cmd/authorizer/rules.go`: keep `Approval`'s `ok`. A unit test for a pending answer with no gate
- [x] 2.5 Unit tests against a fake `Approvals` and a fake log, for each step of the order and every "(unit test)" scenario in the specs. Verify `make check` is green

## 3. The approvals side (`-Retries`, about 520 lines)

- [x] 3.1 Merge `develop`, with AURO-28, into the feature branch. Fast-forwarded to #326's `aa347b5a` on 17 Nov
- [x] 3.2 `internal/approvals/queries.sql`: `LiveApproval`, `FittingApprovals`, `WaitingApproval` and `UseToken`. Run `make generate`, and verify a second run leaves no diff
- [x] 3.3 `Retries`, with `NewRetries`, `Check`, `Find`, `Consume` and `Open`, as design.md says
- [x] 3.4 Tests on `dbtest` with the seed, as `auro_authorizer` through `PoolAs`. Approval and token rows are inserted as `auro_registry` would leave them. Each binding mismatch, expiry and status, the refused token forms and an upper-case id, a person nobody has seen making no binding query, a waiting approval found and an expired one not, two `Consume`s at once, `Open` rolled back, and `Open` refusing a nil resource. Verify `make check` is green

## 4. Wiring (`-Wire`, about 150 lines)

- [x] 4.1 `cmd/authorizer`: set `Approvals: approvals.NewRetries(pool)` in `run`
- [x] 4.2 `cmd/authorizer/README.md`: what a retry needs (a header with the approval id, or exactly one fitting approval), the 15-minute window, and the new log lines and causes
- [x] 4.3 `wire_test.go`: the binary decides a pending scene 4 request with a real approval. It's the Service `run` serves, through `serviceConfig`, because the gateway's `Decide` isn't reachable over gRPC. Verify `make check` is green

## 5. Close

- [x] 5.1 The locked tests pass locally with `-tags acceptance`
- [x] 5.2 design.md's walkthrough on a laptop, noted on the final PR with its SQL. If AURO-114 hasn't landed, note that its task 3.3 waits, and run steps 2 to 5 through the model route with a pending rule instead
  - Rehearsed on 18 Nov on a throwaway local merge of this branch with AURO-114's route (with #305), AURO-107 and AURO-117. Every step passed: the held call, the reuse, the named retry, the second retry's `approval_invalid`, the retry with no header, and the chain. Jordan's approval was written in SQL as the registry's approve leaves it, because Compose runs no registry. It doesn't count as 5.2, which needs those branches on `develop`
  - Run on 19 Nov at `cfbb7dfa`, `develop` with AURO-107 and AURO-117 merged in. AURO-114 hasn't landed, so its task 3.3 waits and carries the MCP path end to end. Steps 2 to 5 ran through the model route, with a temporary gate inserted after `make db-reset` and removed by the next reset: `walkthrough-model-x-needs-approval`, a pending forbid on an agent's `invoke` of `model-x` with `@approvers("finance-leads")` and `@expires("1d")`, linked into `privacy-act-starter`. Every step passed:
    - the call was held, 403 `pending` with an approval id, and Jordan alone was in its pool
    - asked again, it reused that approval
    - after approval, the retry naming it reached the model, and the same token again was 403 `approval_invalid`
    - held again, approved, and retried with no header, it reached the model
    - each approval's pending row carries it, and its token was used by the allow that carries it, with `approved` `named` then `matched` in `authorizer.decided`
    - the one-hour query counted 0
- [x] 5.3 If AURO-4 has landed, update `docs/threat-model.md`: TM-RG-4 rests on the binding check, and TM-RG-11 closes. Not applicable: AURO-4 hadn't landed by 19 Nov, so its threat model carries both, as ADR-032 says
- [x] 5.4 `/self-review`. Run against `develop` on 18 Nov at `73192607`, with independent fidelity and adversarial reviews. Rerun on 19 Nov after `develop` was merged in: `make check-go`, and the locked suites of AURO-30, AURO-107, AURO-18, AURO-28 and AURO-25, all green
- [x] 5.5 The final PR into `develop` archives this change, on 19 Nov
