Tier: T2

# AURO-193: update the approver's Teams card when an approval is decided outside it

Plane: AURO-193, "Update the approver's Teams card when an approval is decided outside it". Author: Kasun (`kasun`). Reviewer: Thahsan, who also writes the locked tests (ADR-008).

## Problem

An approver's Teams card changes only when someone presses a button on that card. The bot replaces it in its answer to the press (`python/teams-bot/src/auro_teams_bot/teams.py`, `_answer`). Nothing else tells the bot that an approval closed, so a card keeps its Approve and Deny buttons when:

- Jordan approves or denies in `/approvals` instead.
- Another approver in the pool decides first, on their own card or in the console.
- The approval expires.

Found in AURO-123's acceptance run on 27 Nov on UAT. Run 2 approved from `/approvals`, and the 20:11 and 20:30 cards in Jordan's Teams still showed both buttons afterwards. Pressing an old card is safe, because the registry answers 409 and the card changes to "Already decided". But it looks as if it still needs an answer. Thahsan asked for this follow-up on 1 Dec.

Who has it: every approver who gets a card and decides anywhere else, and the presenter whenever the demo approves from the console. AURO-28 and AURO-29 both listed "refreshing a card after someone else decides" as a non-goal. This change picks it up.

Tier T2: it adds a contract model, a column on `approvals.notification` and a route between the registry and the bot.

## What changes

- **The registry records each card's update.** `approvals.notification` gains `update_sent_at`. It's null until the bot accepts that card's update.
- **The notifier sends it.** On each tick, after the cards and the notices, the notifier finds every delivered card whose approval was approved, denied or expired less than an hour ago (`UpdateWithin`), pressed or not, and skips one whose update is already recorded. Each card left gets a `CardUpdate`, sent to the bot's new `POST /api/update-card` with the notify token. Failures back off and retry as notices do.
- **What Teams answers is tried first.** Before any code, a throwaway spike from a laptop updates a card as sent, one the bot deleted, one whose chat was deleted, and one after the app was removed. Its answers go into `deviations.md`, and the bot maps what it saw.
- **The bot edits the card.** It replaces the Teams message with the card the presser sees today: "Approved" or "Denied" with who decided and when, or "Expired". No buttons. It uses the stored conversation and activity ids, through the SDK's activity update.
- **The walkthrough checks it.** The pending beat's `/approvals` run gains a pass mark: Jordan's card shows Approved with his name within about 10 seconds.

## Non-goals

- **The card's wording or layout.** The update reuses `card.decided` and `card.expired` as they are.
- **The console's side.** Showing a decision made in Teams without a refresh is AURO-192's (Kishon).
- **Maya's message.** AURO-163's, unchanged.
- **Cancelled approvals.** Nothing sets `cancelled` today (AURO-28's non-goal), so an update is never sent for one.
- **Cards older than an hour, and cards from before the deploy.** No backfill. An approval that closed more than `UpdateWithin` ago keeps its card as it is.
- **Reminders, or cards in a channel or group chat.** Still AURO-29's non-goals.
- **A channel other than Teams.**

## Blast radius

- **Contract:** `api/typespec/approvals.tsp` gains `CardUpdate`, and `CardDelivery`'s doc comments name an update. Then `make generate`: `api/openapi/`, `api/jsonschema/`, `internal/api/generated` and `auro_models` under `python/models`. The console's client regenerates with no change it uses.
- **Schema:** one migration adds `update_sent_at timestamptz` to `approvals.notification`, null on every existing row. No index and no backfill. The `approvals` schema's default grants cover it. `docs/data-model.md` lists it.
- **Go, registry binary:** `internal/approvals` (`queries.sql` and sqlc output, a new `update.go`, `notifier.go`), `internal/teamsbot` (`UpdateCard`), and `cmd/registry/config.go`, which gives the notifier the client as its `Updater` too.
- **Python:** `python/teams-bot` gains `POST /api/update-card` on the private listener, `update_card` on `Chat` and on the real `Teams`, and `card.decided` also takes a `CardUpdate`.
- **Endpoints:** one new, on the bot's private listener. No new registry or Authorizer endpoint. The request path is untouched.
- **Jobs:** none new. The notifier's tick does one more pass.
- **Docs:** `cmd/registry/README.md` (the notifier's log events), `python/teams-bot/README.md` (the private listener's routes), `demo/northwind/WALKTHROUGH.md` (the pending beat).
- **No** new flag, environment value, dependency or console change.
