Tier: T2

# AURO-30: the Authorizer's approvals

Plane: AURO-30, "T-006 · Authorizer: approval-required rules". Author: Thahsan (`mthahzan`). Reviewer: Thahsan, who also writes its locked tests, under an ADR-008 exception for AURO-30 that he decided on 17 Nov. Its line is on `develop` through #331, as #278 put AURO-28's, and covers the plan PR and the sub PRs. So the `approvals` check fails on the plan PR and the final PR.

## Problem

Demo 1's pending beat: Maya Chen asks the Applicant helper to update a case, `update_case` waits until Jordan Blake approves, and the agent's retry goes through. AURO-18 declared `authorizer.Approvals`, but `cmd/authorizer` sets none, so today a gate answers `unavailable` and a retry with a token does too. AURO-28 opens approvals, decides them and issues the retry's token in the registry. Nothing in the Authorizer calls `approvals.Open`, checks a retry against an approval or uses the token up.

Who has it: Demo 1, and AURO-114's pending walkthrough, which waits on this. Why now: the freeze is Thu 26 Nov, and AURO-28's registry half merged into `develop` on 17 Nov (#326), so this is all that stands between the gate and a retry.

AURO-18's final review (#271, F1) left three points for this change, which Thahsan put on the Plane ticket on 14 Nov:

1. `Decide` opens the approval before the pending row is written, outside its transaction. A failed write leaves an approval with no decision behind it.
2. `cmd/authorizer/rules.go` ignores whether the winning rule is a gate, so a pending answer from a rule that isn't one would open an approval with no approvers.
3. Two retries with one token can both pass `Check`, so the token is used once only if `Consume` fails for a token that's already used.

Tier T2: it changes what the Authorizer answers on the request path, and it handles approval tokens, which ADR-024 calls security-sensitive.

## What changes

- **A gateway gate opens its approval in the pending row's transaction.** `Decide` mints the approval's id, and `approvals.Open` writes the approval and its pool in the same transaction as the row (point 1). A gate with nobody left to approve answers `unavailable`, and nothing is written.
- **A pending answer whose rule isn't a gate is `unavailable`** (point 2).
- **A retry that names its approval is allowed once.** `x-auro-approval-token` holds the approval's id (ADR-032). The retry is allowed when the approval is approved, its token is unused and unexpired, and the actor, the person acted for, the action and the resource all match the approval. Anything else is a recorded deny with `approval_invalid`, as today.
- **A retry with no header uses the one approval that fits.** When a gateway gate answers pending and the request has no token, the Authorizer looks for an approved approval with a live token for the same actor, person, action and resource. Exactly one is used as a named one would be. With none, or two or more, the call is pending. It reuses an approval for the same binding that's still waiting for an answer, so Jordan gets one card, and only opens a new approval when there's none.
- **A token is used once, even when two retries race for it.** `Consume` is a conditional update in the allow row's transaction, and it also checks who and what the approval is for (point 3). When a retry loses the race, its allow rolls back. A retry that named the token becomes a recorded deny with `approval_invalid`, and one that matched becomes a new pending.
- **A pending answer on the hook or Connect opens nothing.** It's recorded as `pending` with no approval, and the hook blocks. Neither way in can retry, and ADR-024 keeps approvals to the gateway.
- **The decision log resolves its ids before running the caller's step.** `decisionlog.Append` passes the actor, person, resource and winning rule ids it found to `before`, so `Open` and `Consume` use exactly the ids the row records. `decisionlog.Lookup` finds the same ids read-only, without adding a principal it hasn't seen, for `Check` and `Find`. Both find a principal by issuer and subject only, through a new `registry.FindPrincipal` that `ObservePrincipal` also uses, because the gateway sends every actor as `agent`.
- **The approval id isn't secret (ADR-032).** Rows and log lines may carry it, and the token as the caller sent it still never prints or is stored.
- **`cmd/authorizer` fills `Approvals` with `approvals.Retries`.**

## Non-goals

- **The registry's side:** deciding, expiring, issuing tokens and notifying are AURO-28's. So are `approvals.Open`'s pool and the grants.
- **Binding the arguments.** `arguments_hmac` goes in AURO-114 by amendment, and enforcing a match is for after the demo (ADR-032).
- **The Teams bot** (AURO-29) and **the console's Approve and Deny buttons** (the T1 follow-up from AURO-28's decision 7).
- **Scene 4's rule and tools.** The `update_case` gate and the Applicant helper's grant are AURO-107's, and the case system is AURO-117's.
- **A secret token,** or holding the connection open with MCP elicitation (ADR-024's later work).
- **Retries on the hook or Connect,** which can't retry.
- **Tying an approval to its rule.** An approval lifts every gate on the request it's bound to, which design.md's Risks accept for Demo 1. AURO-142 binds it to its gate after the demo.
- **The console's label for a pending row with no approval.** The console labels every `pending` row "Sent for approval" (`console/src/features/decisions/utils/result-label.ts`), which is wrong for a hook or Connect row once this lands. It isn't on Demo 1's path, since there's no live hook and Connect is narrated over seeded rows. AURO-143 was filed for it, then cancelled in #347's review: real rules never give the hook or Connect `pending`, so there's no such row.

## Blast radius

| Area | What changes |
|---|---|
| Modules (Go) | `internal/authorizer`: the `Approvals` and `Log` interfaces, `Opening`, and `Decide`'s pending and retry paths. `internal/registry`: `DB` and `FindPrincipal`, which `ObservePrincipal` reads through. `internal/decisionlog`: `Resolved`, `Lookup`, and `Append`'s `before` signature, which `Queue` calls with `nil`. `internal/approvals`: `Retries`, with `Check`, `Find`, `Consume` and `Open`, and four queries. `cmd/authorizer`: wiring, and `rules.go` reports a gate it didn't find |
| Tables | None. `auro_authorizer` already selects `approvals.approval` and `approvals.token` and updates the token's `used_at` and `used_by_decision_id` (AURO-67). AURO-28's migration, on `develop` since #326, adds `INSERT` on `approvals.approval` and `approvals.approver` |
| Endpoints | None new. The gateway's model and MCP routes answer differently: a token that names no approval is a 403 `approval_invalid`, not `unavailable`. An approved retry passes |
| Contract | None. `DecideRequest.approval_token` and `Decision.approval_id` are already in `auro.authorizer.v1` |
| Background work | None |
| Config | None |
| Docs | `cmd/authorizer/README.md`: what a retry needs. `docs/data-model.md` already says what ADR-032 says, through AURO-28 |
| Specs | `authorizer-server`: "Approvals wait for the approvals tickets" is removed, six requirements are added, and "Every decision is recorded, and nothing else is" and "The Authorizer's logs carry no content" are modified, because the approval id isn't secret. `gateway-decisions`: "Auro's headers never reach a model" is modified, because its token scenario changes answer |

## Clashes with active plans

- **AURO-28** (Thahsan, approvals service). Not in flight: its final PR, #326, merged into `develop` on 17 Nov and archived the change. This change calls `approvals.Open` and `TokenHash` as they landed, and adds `Retries` and four queries to `internal/approvals`. AURO-28's proposal let this change reshape `Opening`. It doesn't: `Retries.Open` builds `approvals.Opening` from `Resolved`. The Approve and Deny buttons are AURO-132 (Kishon, due Wed 25 Nov), and the Teams bot is AURO-29 (Piyal).
- **AURO-114** (Thahsan, MCP route). Its pending beat and "a retry with a token" wait on this change. Its specs already allow either a pending or an `unavailable` row for `update_case`, so nothing it locked breaks. If this change lands first, its task 3.3 runs as written. If not, this change's walkthrough carries it.
- **AURO-107** (Sabesan, scene 4 through MCP). #303 has merged into its feature branch, adding `case-updates-need-approval`: `call` on the tool `case-system.update-case`, with `@approvers("finance-leads")` and `@expires("1d")`. That's the gate the demo's retry passes, and the specs' scene 4 is that call. The locked tests use fake rules, and insert the tool's rows as AURO-107's seed does when `develop` doesn't have them yet. The pack's comment "one approval never lifts both" still holds, but because an approval binds the action and the resource, not because the gates have their own `@id`s (design.md, Risks).
- **AURO-8** (archived). Its locked scenario "an approval token, before approvals exist" expects `unavailable`, and gets `approval_invalid` once this lands. CI runs only a change's own suite (`.github/workflows/ci.yml`), and ADR-008 accepts that "in the end no old suite runs either way". So nobody runs AURO-8's suite again, the file stays as locked, and the `gateway-decisions` delta changing the scenario is all there is to do.
- **AURO-4** (Thahsan, threat model, held for its reviewer). TM-RG-4 now rests on the binding check this change builds, and TM-RG-11 closes (ADR-032). Whichever lands second updates `docs/threat-model.md`.
- **ADR-008's exceptions.** AURO-30's line goes to `develop` before the plan PR merges (task 0.1).
