Tier: T2

# AURO-163: tell the requester when an approval is decided, so they ask again

Plane: AURO-163, "Approvals: tell the requester when it's decided, so they ask again". Sub-items AURO-170 (Plan, Thahsan) and AURO-171 (Build, Piyal and Thahsan). Author: Thahsan (`mthahzan`). Reviewer: Thahsan, who also writes its locked tests, under an ADR-008 exception for AURO-163 that he decided on 24 Nov. The exception's line goes to `develop` in its own PR, [#414](https://github.com/Type-B-Digital/auro/pull/414) (tasks.md, 0.1). Piyal's sub PR for the bot is approved by Thahsan, which is independent.

## Problem

In Demo 1's pending beat, Maya asks the Applicant helper to update case A-1042, and the call waits for a Finance lead. Jordan approves it in Teams or the console. Then nothing tells Maya. Auro keeps no arguments and no token to replay the call (ADR-022, ADR-032), so the update only runs when Maya asks the Applicant helper again, within 15 minutes. Today she has to guess when.

Who has it: anyone whose agent's call waits for an approval, and in Demo 1, Maya on stage. The CEO asked on 24 Nov for the loop to be closed. Checked on 23 and 24 Nov: the Applicant helper can't message her itself, because the Microsoft Copilot harness has no proactive messages. Holding the call open runs into the 120 s tool-call timeout and reverses ADR-024. So Auro Approvals, the bot that already sends Jordan his card, tells her.

Why now: the freeze is Thu 26 Nov, Kasun's acceptance reset is Fri 27 Nov, and the demo is Tue 1 Dec.

Tier T2: it adds a table, a contract model, and a sentence to the pending reply on the MCP request path.

## What changes

- **A notice per decided approval that names a person.** Deciding an approval whose person acted for is a `person` also writes one `approvals.requester_notice` row, in the decision's own transaction. Approve and deny both write one, whether the console or a card decided it.
- **The notifier sends it.** Each tick, after the cards, the notifier sends every unsent notice whose approval was decided less than 15 minutes ago (`RetryWindow`), under the same lock, with a backoff of its own. It skips an approved notice whose token is already used, because the person has asked again already. It sends a `RequesterNotice` to the bot's new `POST /api/notify-requester`, with the notify token.
- **The bot messages the person.** In their one-to-one chat with Auro Approvals: "Jordan Blake approved Applicant helper's request: Update a case. Nothing has happened yet. Ask Applicant helper again within 15 minutes." A deny gets "Jordan Blake denied Applicant helper's request: Update a case. Nothing was changed." No arguments, because Auro has none, and no approver's note.
- **The pending reply says so.** For a call that names a person, ExtMcp's reason gains "Auro Approvals will message you when it's decided." before `Approval ID: <id>`. A call with no person, such as the intake agent's, is unchanged.
- **UAT:** Auro Approvals installed for Maya, and the walkthrough's "Pending, then approve" step checks her message.

## Non-goals

- **A case number or any argument in the message.** The ticket's example names case A-1042, but Auro never has it (ADR-022). The message names the tool, as the card does.
- **Approvals with no person acted for.** The intake agent acts for nobody, so nobody is told. An approval whose actor is itself a person isn't covered either, and Demo 1 has none.
- **Expired or cancelled approvals.** Only approved and denied ones.
- **Holding the call open, or replaying it.** Both stay out, as decided on 24 Nov.
- **Refusing a retry whose arguments differ (AURO-130).** If Maya asks for something else, the approval still lets it through, as today.
- **A channel other than Teams,** and any change to Jordan's card.
- **The pending reply on other ways in.** A model route's pending decision for a person also gets a notice, but only ExtMcp's reply says a message is coming (design.md, decision 6).
- **Messages for the seeded week.** Seeded approvals have no notice rows, so a reset sends nothing.

## Blast radius

- **Contract:** `api/typespec/approvals.tsp` gains `RequesterNotice`, then `make generate`: `api/openapi/`, `api/jsonschema/`, `internal/api/generated` and `auro_models` under `python/models`. The console's client regenerates with no change it uses.
- **Schema:** one migration adds `approvals.requester_notice`. It inherits the `approvals` schema's default grants: `SELECT`, `INSERT` and `UPDATE` for `auro_registry`, nothing for `auro_authorizer`. `docs/data-model.md` lists it.
- **Go, registry binary:** `internal/approvals` (`queries.sql` and sqlc output, `decide.go`, a new `notice.go`, `notifier.go`), `internal/teamsbot` (`Tell`), and `cmd/registry/config.go`, which gives the notifier the client as its `Teller` too.
- **Go, Authorizer binary:** `internal/extmcp/extmcp.go`, the pending reason only.
- **Python:** `python/teams-bot` gains `POST /api/notify-requester` on the private listener, a message builder, and their tests.
- **Endpoints:** one new, on the bot's private listener. No new registry or Authorizer endpoint.
- **Jobs:** none new. The notifier's tick does one more pass.
- **Docs:** `demo/northwind/WALKTHROUGH.md` (the pending beat), `docs/DEPLOYMENT.md` (Auro Approvals for Maya, and its removal after the demo), `cmd/registry/README.md` (the notifier's log events), `python/teams-bot/README.md` (the private listener's routes).
- **No** new flag, environment value, dependency or console change.
