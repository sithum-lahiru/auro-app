# Tasks: AURO-28 the approvals service

Foundations first. Five groups of under 600 changed lines each, excluding generated files, go as stacked sub PRs into `AURO-28/mthahzan/Approvals`. The sizes are estimates and include tests. A group that passes 600 lines is split, which needs no amendment (ADR-007).

The contract stays on the feature branch, an exception to the contract-first rule (design.md, decision 7). These are the waits:

- **Group 1** waits for AURO-64's contract, reader and role table on `develop`.
- **Group 4** also waits for AURO-76's bearer helper and body checks on `develop`.
- **Groups 2 to 5** follow in order.

The dates work to Thahsan's: this change's final PR by Fri 20 Nov, so AURO-30 has until the freeze on Thu 26 Nov.

## 0. Before code

- [x] 0.1 The reviewer is Thahsan, who also locks the tests, under an ADR-008 exception for AURO-28. That line goes to `develop` in its own PR, as #259 did for AURO-114. Done when it has merged and `proposal.md` links it. Merged as #278 on 14 Nov
- [x] 0.2 `/tests-from-plan`, run by Thahsan once the plan merges. Done when `scripts/check-locked-tests.sh auro-28-approvals` passes on the feature branch. Locked as c291ee3 on 14 Nov: 14 files
- [x] 0.3 With Thahsan's go-ahead, comment each clash in `proposal.md` on its plan's PR or ticket. Done when each comment is linked from the plan PR. Posted on 14 Nov on #242, #260, #253 and #255, and on AURO-29's Plane ticket. The clashes:
  - AURO-64: a date for the final PR, or its groups 1 to 3 first
  - AURO-76: the bearer helper and body checks this waits on
  - AURO-25: the `arguments_hmac` ask
  - AURO-62
  - AURO-29: the contract and `generate-python` from the feature branch
- [x] 0.4 Thahsan rewrites the Plane ticket to this plan's scope, with "Tier: T2." first, because agents can't write to Plane. Done on 17 Nov
- [x] 0.5 File two tickets for after the demo, both from ADR-032. Done when their ids are in `design.md`'s Risks: AURO-130 and AURO-131, filed on 17 Nov
  - an approved retry must carry the fingerprint its approval was opened with
  - the actor's owner is left out of the pool whenever someone else remains
- [x] 0.6 Thahsan files the T1 ticket for the console's Approve and Deny buttons, for Kishon, to start when this change's final PR merges and land by Wed 25 Nov (design.md, decision 7). Done when the ticket's id is in decision 7, and: AURO-132, filed on 17 Nov. Kishon logged the move in AURO-64's `deviations.md` on 16 Nov
  - Kishon has been told on #242, and asked to log the move in AURO-64's `deviations.md`, naming this plan's decision 7. AURO-64's design still lists the buttons as its last task, so without that line the fidelity agent on its final PR reports them missing
  - AURO-29's Plane comment is updated, because `claimsSha256` became the answer's two refs
- [x] 0.7 Once the amendment that adds `Notifier.PublicURL` merges, Thahsan reruns `/tests-from-plan auro-28-approvals "The notifier sends each approver one card" --replace tests/acceptance/auro-28-approvals/notifier_test.go`. The locked "one card" test checks only that `inboxUrl` ends in `/approvals`, because no interface carried the public URL. Done when the relocked file checks the whole URL and `scripts/check-locked-tests.sh auro-28-approvals` passes. Relocked as f34383c on 15 Nov

## 1. The contract and grants (`-Contract`, about 250 lines)

- [x] 1.1 Merge `develop` with AURO-64 into the feature branch. With #300 and #255, on 16 Nov
- [x] 1.2 The migration in design.md's "Data changes", named after everything on `develop`. Verify `make db-reset`, then `make db-migrate` down one and up again. Verified through `internal/db`'s `TestDB` instead (deviations.md)
- [x] 1.3 `console.tsp`'s two operations and `approvals.tsp`, exactly as design.md, imported from `main.tsp`, then `make generate`. Verify that `ApprovalCard` and `CardDelivery` are in `components.schemas` and in `auro_models`, and that `internal/api/contract_test.go` passes
- [x] 1.4 `docs/data-model.md`: the approvals section, "Who writes what" and scene 4's notes, as ADR-032 says. In `docs/images/make_flows.py`, `flow_scene4` loses the gRPC `CreateApproval`: the Authorizer writes the approval in its own transaction, and the registry's notifier sends the card. Regenerate `flow-scene4-approval.svg`
- [x] 1.5 The seed's sent `teams` notification for its pending approval (design.md, decision 8)
- [x] 1.6 `make check` is green. The new operations answer 403 `no-role` until group 4, because the role table has no entry for them. They have closed entries instead (deviations.md)

## 2. Opening (`-Open`, about 300 lines)

- [x] 2.1 `internal/approvals/queries.sql`: the approval insert and the pool insert. Run `make generate`, and verify a second run leaves no diff
- [x] 2.2 `Open`, `Opening`, `ErrNoApprovers`, `RetryWindow` and `TokenHash`, as design.md
- [x] 2.3 Tests on `dbtest` with the seed, as `auro_authorizer` through `PoolAs`: the spec's `Open` scenarios and the `data-model` delta. Verify `make check` is green

## 3. Deciding (`-Decide`, about 450 lines)

- [x] 3.1 Queries: the locked read, the decide update, the token insert, the notification response, `ApproverFor`'s lookups and `Expire`
- [x] 3.2 `Service` with its clock, `Decide` in design.md's order, `ApproverFor` and `Expire`
- [x] 3.3 Tests as `auro_registry` with a fake clock: every step of `Decide`'s order, the decide-once, token and expiry scenarios at this level, and ten decisions at once. Verify `make check` is green

## 4. The API (`-Api`, about 500 lines)

- [x] 4.1 Merge `develop` with AURO-76 into the feature branch
- [x] 4.2 `internal/api/approvals.go`: `ApprovalsApprove` and `ApprovalsDeny` over the session's principal. `notifications.go`: `ApprovalNotificationsApprove` and `Deny` over `ApproverFor`, then `Decide`. Each error maps to design.md's status table
- [x] 4.3 The role table: `admin` and `approver` for the two console operations. A bot token entry for the other two, as AURO-64's group 3a does for Connect's
- [x] 4.4 `Config.TeamsBot` and `BotToken`, the gate reusing AURO-76's `bearerToken`, and `cmd/registry`'s `AURO_TEAMS_BOT_TOKEN_SHA256` with the `teams-bot` principal at start-up
- [x] 4.5 `NewInternalHandler`, and the public handler's 404 for the bot's prefix. In `cmd/registry`: `AURO_INTERNAL_ADDR`, and a second `http.Server` that stops on the same signal
- [x] 4.6 The `approvals.decided` log line
- [x] 4.7 Tests through `NewHandler` and `NewInternalHandler`: every row of the status table, in order, on both handlers. Verify `make check` is green

## 5. Notifying (`-Notify`, about 550 lines)

- [x] 5.1 Queries for `Claim` and `Sent`. Add `Card`, `Sender`, `Notifier`, `Run`, `Once`, `LastTick` and `Watch` to `internal/approvals`, as design.md's "The notifier" says
- [x] 5.2 `internal/teamsbot.Client`, and its `net/http` exception in `.golangci.yml`
- [x] 5.3 `cmd/registry`: `AURO_TEAMS_BOT_URL` and `AURO_TEAMS_BOT_NOTIFY_TOKEN`, checked as the spec's unit scenario says. Start `Notifier.Run` and `Notifier.Watch` always, with `PublicURL` from `AURO_PUBLIC_URL`, and a `Sender` only when the bot URL is set. `/healthz` is unchanged
- [x] 5.4 The `approvals.*` log lines from design.md's Observability table
- [x] 5.5 `deploy/compose/coolify.yaml`: the four values on `registry`, the internal port unpublished, and `coolify.env.example` naming each. UAT's file goes with AURO-62's, by whichever change lands second
- [x] 5.6 Tests through `Once` with a fake clock and an `httptest` stub: one card, retry, unreachable, closed before sent, two notifiers, no sender, expiry and the canaries. Unit tests for `Run`'s lock and for `Watch`. Verify `make check` is green

## 6. Close

- [x] 6.1 The locked tests pass locally with `-tags acceptance`. 54 of 54 at -TeamsBot on 17 Nov
- [x] 6.2 The walkthrough in design.md on a laptop, noted on the final PR, with the SQL it uses to open an approval. Run on 17 Nov from cmd/registry/README.md's "Try it on a laptop": the card, approve and 409, the token row, the bot's answer on each listener, retries at 3, 6 and 12 s, and a stall logged while /healthz stayed 200
- [x] 6.3 `cmd/registry/README.md`: the four values, the internal listener, the `approvals.notifier_stalled` line and what happens with none set, with the laptop walkthrough for 6.2
- [x] 6.4 If AURO-4 has landed, update `docs/threat-model.md`: TM-RG-4, TM-RG-5, TM-RG-9 (for the person acted for), TM-RG-11, TM-TB-2, TM-TB-5 and TM-TB-6, and data flows 8 and 9. AURO-4 hasn't landed: its threat model is held for its reviewer, so AURO-4 lands second and carries these
- [x] 6.5 `/self-review`. On 17 Nov, against `develop`
- [x] 6.6 The final PR into `develop` archives this change
