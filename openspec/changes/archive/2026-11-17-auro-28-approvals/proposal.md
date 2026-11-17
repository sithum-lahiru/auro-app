Tier: T2

# AURO-28: the approvals service

Plane: AURO-28, "T-004 · Approvals service". Author: Thahsan (`mthahzan`). Reviewer: Thahsan, who also writes its locked tests, under an ADR-008 exception for AURO-28 that he decided on 14 Nov. The exception's line is on `develop` through #278, as #259 put AURO-114's. So the `approvals` check fails on the plan PR and the final PR.

## Problem

Demo 1's pending beat: Maya Chen asks the Applicant helper to update a case, `update_case` waits until Jordan Blake approves it in Teams, and then the call goes through. AURO-18 declared `authorizer.Approvals` and answers a gate with `unavailable`, because nothing sits behind it. AURO-67's tables exist, but nothing opens an approval, tells the approvers, records their decision, expires it or issues the token a retry uses. AURO-64's inbox lists approvals, but nobody can approve or deny one.

Who has it: Demo 1, and the four tickets that build on this one. AURO-30 fills `authorizer.Approvals`, AURO-29 builds the Teams bot, AURO-64 adds the Approve and Deny buttons, and AURO-114's pending walkthrough needs all three. Why now: the freeze is Thu 26 Nov, and none of those four can finish without this contract.

Tier T2: it adds API operations and a contract with the bot, changes a role's grants, and handles approval tokens, which ADR-024 calls security-sensitive.

## What changes

- **ADR-032, decided on 14 Nov, amends ADR-024 and `docs/data-model.md`.** The Authorizer opens an approval and its pool in the pending decision's transaction. A retry names its approval, or matches the only one that fits. An approved call has 15 minutes to retry, and the approval covers who, what action and what resource, never the arguments.
- **A migration lets `auro_authorizer` insert into `approvals.approval` and `approvals.approver`.** Nothing else in its grants changes.
- **`internal/approvals` gains `Open`, for AURO-30 to call inside the Authorizer's transaction.** The pool is the active people in the rule's `@approvers` group, less the actor and the person acted for. The expiry comes from `@expires`.
- **Four operations.** The console approves and denies under `/api/v1/approvals/{id}/`, for `admin` and `approver`, and only for someone in the pool. The Teams bot answers a card under `/api/v1/approval-notifications/{id}/`, with its own token, on a listener that isn't published, and only for the approver the card went to.
- **Approving issues one token row, valid for 15 minutes.** Denying issues none. An approval is decided once, and one past its expiry can't be decided.
- **A notifier sends each approver a card through the Teams bot.** It runs in the registry on one replica at a time, every 3 seconds. It sends each approver an `ApprovalCard` over HTTP, records each one in `approvals.notification`, and retries a failed send with backoff until the approval closes. With no bot configured, approvals wait in the console inbox.
- **Pending approvals past their expiry become `expired`** on the same tick, with or without a bot. A notifier that stops ticking is logged once a minute, and `/healthz` doesn't change.

## Non-goals

- **The Authorizer's half.** Calling `Open` in the pending row's transaction, `Check`, `Consume`, the retry rules, the hook path and scene 4 end to end are AURO-30's (Thahsan). Its plan may reshape `Opening`, since only it calls `Open`.
- **Argument fingerprints.** Recording a keyed hash of a tool call's arguments on the pending call and its retry is asked of AURO-25 (Kishon), or of AURO-114 if that's simpler. Enforcing a match is a ticket for after the demo (ADR-032).
- **The Teams bot itself.** Bot Framework authentication, sending cards and `Action.Execute` belong to AURO-29 (Piyal). This change fixes the contract the bot builds to.
- **The console's Approve and Deny buttons.** They can't land with AURO-64, because its final PR comes before this change's operations reach `develop`. They're a follow-up T1 ticket for Kishon, starting when this change's final PR merges and landing by Wed 25 Nov (design.md, decision 7).
- **`internal/jobs`.** Notifications keep their own rows as their retry record, as ADR-027's demo line allows.
- **Refreshing a card** after someone else decides, reminders, cancelling an approval, other channels, delegating to another approver, or letting an approver change the expiry.
- **Showing a tool's arguments** on a card or in the inbox (ADR-022).
- **Holding the connection open** with MCP elicitation (ADR-024's later work).

## Blast radius

| Area | What changes |
|---|---|
| Tables | No new table or column. `auro_authorizer` gains `INSERT` on `approvals.approval` and `approvals.approver`. The seed gains one sent notification for its pending approval |
| Modules (Go) | `internal/approvals` gains `Open`, `Service` (decide, expire, claim), `Notifier` and their queries. A new `internal/teamsbot` holds the bot's client, with a `net/http` exception in `.golangci.yml`. `internal/api` gains `approvals.go`'s two handlers, `notifications.go`, `NewInternalHandler`, the bot's token gate and four role-table entries. `cmd/registry` only wires these together |
| Endpoints | `POST /api/v1/approvals/{id}/approve` and `/deny` on the public listener. `POST /api/v1/approval-notifications/{id}/approve` and `/deny` on the internal listener only |
| Contract | `console.tsp`'s `Approvals` interface gains two operations. A new `approvals.tsp` holds `ApprovalDecision`, `IdentityRef`, `CardResponse`, `ApprovalCard`, `CardDelivery` and the `ApprovalNotifications` interface. Regenerated: OpenAPI, JSON Schema, Go, the console's client and `auro_models` |
| Background work | `approvals.Notifier`, every 3 seconds: expire, then send cards. One replica runs it at a time, holding a session-level advisory lock for as long as it runs. It doesn't go through `internal/jobs` yet (ADR-032) |
| Config | `AURO_INTERNAL_ADDR`, `AURO_TEAMS_BOT_URL`, `AURO_TEAMS_BOT_NOTIFY_TOKEN` and `AURO_TEAMS_BOT_TOKEN_SHA256`. Each one is optional, and with none set the registry behaves as it does today |
| Deploy | `deploy/compose/coolify.yaml` (DAE) gains the four values and the unpublished internal port. UAT's file is AURO-62's, in flight |
| Docs | ADR-032 and its README line. `docs/data-model.md`'s approvals section and scene 4 notes. The scene 4 diagram (`make_flows.py`'s `flow_scene4`, then `flow-scene4-approval.svg`). `cmd/registry/README.md` |
| Specs | A new `approvals` spec. `data-model`'s "Grants per role" is modified |

## Clashes with active plans

- **AURO-64** (Kishon, demo console). `internal/approvals`' reader, `console.tsp`'s `ApprovalSummary` and `Approvals` interface, and `roles.go` exist only on its feature branch. Its plan says this change builds on them, and that approve answers with `ApprovalSummary`, which this plan does. Group 1 can't start until they're on `develop`. The ask: a date for AURO-64's final PR, and if that's after Tue 17 Nov, its groups 1 to 3 go to `develop` first, as the contract-first rule asks.

Its Approve and Deny buttons, its last task, move out of AURO-64 into a follow-up T1 ticket (design.md, decision 7). AURO-64 logs that move in its `deviations.md`, naming decision 7, so its fidelity check doesn't report the buttons missing. They call `ApprovalsApprove` and `ApprovalsDeny`, and an `admin` outside the pool can get 403 `not-an-approver`.
- **AURO-76** (Piyal, Connect). Group 4 waits for it on `develop`, for two things:
  - **The bot's token.** It follows AURO-76's pattern: `bearer.go`, the token's SHA-256 in an env value, and the principal created at start-up. It reuses `bearerToken` rather than copying it. AURO-64's group 3a adds a token kind to the role table for Connect, and this change adds a second kind for the bot.
  - **Body checks.** AURO-76 makes `validate` check request bodies, which `develop` skips today. Without that, a `note` or an answer's ref that's too long isn't refused with 400.

  AURO-76 also changes `demo/northwind/seed.sql`, as AURO-64 does, and this change adds one row there.
- **AURO-25** (Kishon, ExtMcp). The ask: compute an HMAC-SHA-256 of `tools/call`'s `arguments` with a key from the Authorizer's env, and pass it in `findings` as `arguments_hmac` on every call (ADR-032). This change doesn't need it in order to work.
- **AURO-114** (Thahsan, the MCP route). Its pending beat waits on this change and AURO-30. Nothing in the route changes.
- **AURO-30** (Thahsan, not planned). It builds on `approvals.Open`, the new grants, the token row's hash and ADR-032's retry rules.
- **AURO-29** (Piyal, not planned). It builds the bot to `ApprovalCard`, `CardDelivery`, `CardResponse` and the bot's endpoint in design.md. The contract reaches `develop` only with this change's final PR (design.md, decision 7), so until then Piyal generates `auro_models` from this feature branch.
- **AURO-62** (Kasun, UAT). UAT's compose file gains the registry's four values and the internal port, and whichever change lands second adds them.
- **AURO-4** (Thahsan, the threat model, held for its reviewer). TM-RG-4, TM-RG-5, TM-RG-9, TM-RG-11, TM-TB-2, TM-TB-5 and TM-TB-6, and data flows 8 and 9, change. Whichever lands second updates `docs/threat-model.md`.
- **The demo tenant's people** (AURO-76's seed, and AURO-118, unassigned). The bot reaches Jordan by his Entra identity: issuer `https://login.microsoftonline.com/<tenant>/v2.0`, and subject his object id, as `config/identity/issuers.entra.yaml` maps them. AURO-76's seed puts that identity on his seeded principal when `auro.seed_microsoft_tenant` and `auro.seed_microsoft_people` are set, so UAT needs those two values. AURO-118 may then be unnecessary. Otherwise Jordan signs in to the console once before the approval opens. With neither, his card can't be sent, and he approves in the console instead.
