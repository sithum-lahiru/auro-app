Tier: T2

# AURO-29: the Teams bot

Plane: AURO-29, "T-005 · Approval notifications (Teams/Slack/email)". Author: Piyal (`piyal`). Reviewer: Thahsan, who also writes its locked tests. Milestone: Demo 1 Dec.

## Problem

Demo 1's pending beat: Maya Chen asks the Applicant helper to update a case, the call waits, a card reaches Jordan Blake in Teams, he approves it, and the retry goes through. AURO-28 builds everything on the registry's side: it opens the approval's notification, posts an `ApprovalCard` to the bot, and takes the bot's answer on its internal listener. Nothing is on the other end. `python/teams-bot` logs one line and exits, and neither DAE nor UAT runs it.

Who has it: Demo 1's script, whose pending beat names AURO-28, AURO-29 and AURO-30, and AURO-114's pending walkthrough. Without the bot, Jordan approves in the console inbox, which is the fallback (ADR-024) and not what the script shows.

Why now: Thahsan's gate, set on 17 Nov, is the card working on UAT by Wed 25 Nov. If it doesn't, Jordan approves in the console. The freeze is Thu 26 Nov. The Teams app needs an admin upload that takes hours to appear (ADR-025), so it goes into the tenant this week, before the code. AURO-28's contract has been fixed since 14 Nov.

Tier T2. The Plane ticket has no tier set. Piyal chose T2 on 17 Nov, and Thahsan confirmed it on #327. The bot sits on the approval path, it is the only thing that says who pressed Approve, it handles two service tokens and a Bot Framework credential, and it builds to AURO-28's contract.

## What changes

- **`python/teams-bot` becomes a service.** It is a FastAPI app on `microsoft-teams-apps` (ADR-005, ADR-025), with two listeners: a public one for Teams and a private one for the registry.
- **`POST /api/notify`, on the private listener.** The registry sends an `ApprovalCard`. The bot finds the approver's Entra identity in `recipient`, opens their one-to-one chat, sends an Adaptive Card 1.5 with Approve and Deny as `Action.Execute`, and answers a `CardDelivery`.
- **`POST /api/messages`, on the public listener.** Teams sends the invoke when someone presses a button. The bot checks the invoke's issuer, audience, signing keys, `serviceUrl` and tenant, then posts a `CardResponse` to the registry's `/api/v1/approval-notifications/{id}/approve` or `/deny`, with the identity it verified.
- **The card is replaced by the outcome** for the person who pressed: approved, denied, already decided, expired, or not theirs to answer.
- **A Teams app package**, built from a manifest in the repo with the bot's id taken from the environment.
- **DAE and UAT run the bot.** The compose files gain the service, its two ports and its values. `docs/DEPLOYMENT.md`, the walkthrough and `deploy/entra/README.md` lose their placeholders for this ticket.

## Non-goals

- **The registry's side.** The notifier, `internal/teamsbot`, the bot's token gate, the internal listener and the four values on `registry` are AURO-28's.
- **The contract.** `ApprovalCard`, `CardDelivery`, `CardResponse` and `ApprovalNotifications` are AURO-28's, and this change edits no TypeSpec.
- **The Authorizer's retry and scene 4 end to end.** AURO-30's.
- **Slack, email or any other channel.** The ticket's title names them, and ADR-025 overrides it: Teams only for now. Each would be another notifier.
- **A note typed on the card.** `CardResponse.note` stays empty from Teams. A note goes in through the console.
- **Refreshing a card for anyone but the person who pressed,** reminders, and cards in a channel or group chat. AURO-28 lists the first as its own non-goal.
- **Installing the app for approvers through Graph.** An admin uploads the package, and an app setup policy or the approver adds it.
- **Scripting the Entra app and the Azure Bot.** ADR-013's script doesn't exist yet. Both are made by hand, and `deploy/entra/README.md` gains the spec.
- **Anything stored.** The bot has no database and reads none (`python/CLAUDE.md`).
- **Content of any kind.** A card shows what `ApprovalCard` carries, which is metadata only (ADR-022). The bot logs ids and outcomes, never an identity, a name, a token or a card.

## Blast radius

| Kind | Touched |
|---|---|
| Python | `python/teams-bot`: settings, the two listeners, the notify handler, the card, the invoke handler and a client for the registry's internal listener. New dependencies in its `pyproject.toml`, all named by ADR-005: `microsoft-teams-apps`, `fastapi`, `uvicorn`, `httpx`, and `auro-models` from the workspace. `python/uv.lock` changes with them |
| Endpoints | New, on the bot: `POST /api/notify` (private port 8080), `POST /api/messages` (public port 3978), and `GET /healthz` on both. Called, on the registry: `POST /api/v1/approval-notifications/{id}/approve` and `/deny` |
| Contract | None changed. Built to AURO-28's `approvals.tsp` |
| Go, tables, migrations, jobs, flags | None |
| Auth | The bot holds three secrets: the SHA-256 of the registry's notify token, its own token for the registry, and its Entra app's credential. It verifies Bot Framework tokens on every invoke |
| Config | Bot: `ENTRA_TENANT_ID`, `TEAMS_BOT_CLIENT_ID`, `TEAMS_BOT_CLIENT_SECRET`, `AURO_TEAMS_BOT_NOTIFY_TOKEN_SHA256`, `AURO_INTERNAL_API_URL`, `AURO_TEAMS_BOT_TOKEN`, `PORT`, `INTERNAL_PORT`. With none of the five after `ENTRA_TENANT_ID` set, it serves `/healthz` only |
| Build | `make/` gains a `teams-app` target, which writes the Teams app's zip |
| Image | `python/teams-bot/Dockerfile` sets `HOST=0.0.0.0`, as Connect's does, so the proxy and the registry can reach the two listeners in the container, and its comment changes. The process now keeps running |
| Deploy | `deploy/compose/coolify.yaml` and `coolify.uat.yaml` run `teams-bot`, with 3978 for the proxy and 8080 unpublished. Both `coolify*.env.example` files and `deploy/.env.example` name the values. `scripts/check-coolify-files.sh` needs no change, because both files gain the same service. `compose.yaml` doesn't change |
| Azure | By hand, per tenant: one single-tenant Entra app, one Azure Bot on the free tier with the Teams channel on, and one Teams app in the org's catalogue |
| Docs | `python/teams-bot/README.md`, `docs/DEPLOYMENT.md` ("The Teams bot", a one-off "Adding the approvers' Microsoft identities to the running DAE", the environments table's Teams bot row, and the count of images UAT pulls), `demo/northwind/WALKTHROUGH.md` (check 18 and the pending beat), `deploy/entra/README.md` ("Teams bot"), and `docs/threat-model.md` if AURO-4 has landed |
| Specs | A new `teams-bot` spec. `deploy-flow`'s "Coolify's compose file fails loudly" is modified: both files run `teams-bot` |

## Clashes with active plans

- **AURO-28** (Thahsan, approvals, in flight). This change builds to its contract and to design.md's "The bot's endpoint". Three things follow:
  - **The models.** `ApprovalCard`, `CardDelivery` and `CardResponse` are in `auro_models` only on `AURO-28/mthahzan/Approvals`, and reach `develop` with its final PR, due Fri 20 Nov. Until then this feature branch merges that branch (design.md, decision 1).
  - **The registry's half is built but not on `develop`.** Its groups 3 to 5, deciding, the API and the notifier, are ticked on its sub PR branches as of 17 Nov. The bot's own tests use a stub of the registry either way, and the walkthrough on DAE needs AURO-28 deployed there.
  - **The compose files.** Its task 5.5, done on `AURO-28/mthahzan/Approvals-TeamsBot`, adds the registry's four values to DAE's file. This change adds the `teams-bot` service to the same file. Whichever lands second merges the two, and the registry's values stay AURO-28's.
- **AURO-28's Plane comment is out of date.** The comment on AURO-29 from 14 Nov says a `CardResponse` carries `claimsSha256`. ADR-032 replaced that with `answerRef` and `conversationRef`, which is what the contract and its locked tests hold. AURO-28's task 0.6 updates the comment. This plan follows the contract.
- **AURO-123** (Kasun, UAT's bring-up, in flight). No shared file unless a runbook step proves wrong. UAT deploys from a frozen branch that Thahsan cuts, so this change reaches UAT only once its final PR is on `develop` and a new frozen branch holds it. AURO-123's plan carries the same gate, Wed 25 Nov, and its task 3.3 sets the demo tenant's seed values on UAT, which put Jordan's Entra identity on his principal.
- **AURO-30** (Thahsan, the Authorizer's approvals, not planned). No shared code. Scene 4 end to end needs both.
- **AURO-114** (Thahsan, the MCP route). Its pending walkthrough waits on this change, AURO-28 and AURO-30. Nothing in the route changes. It also edits `coolify.uat.yaml`, for the `/mcp` path on `agentgateway`, and `docs/DEPLOYMENT.md`'s MCP route sections. This change touches a different service and a different section, and whichever lands second merges.
- **AURO-117** (Sabesan, the case system). It adds a `case-system` service to both Coolify files, and changes `docs/DEPLOYMENT.md`'s line that counts the images UAT pulls, which this change raises by one as well. Whichever lands second writes the combined count. Its plan doesn't modify `deploy-flow`'s list of services each file runs, which this change does. If it adds that delta, the two edit one requirement, and the second merges both names.
- **AURO-62's docs, on `develop`.** `docs/DEPLOYMENT.md` and the walkthrough hold this ticket's placeholders: the bot's resource group and name, port 3978 and `/api/messages`. This change fills them in, as AURO-62's `deviations.md` says the owning ticket does.
- **AURO-4** (Thahsan, the threat model, held for its reviewer). TM-TB-1 to TM-TB-4 and TM-TB-7 change status. Whichever lands second updates `docs/threat-model.md`.
- **AURO-78 and AURO-118** (the demo tenant and its people). The bot reaches Jordan by his Entra object id, which the seed puts on his principal when `auro.seed_microsoft_tenant` and `auro.seed_microsoft_people` are set. Piyal has had access to the demo tenant since 17 Nov, with a subscription that can hold the Azure Bot. So the Entra app, the Azure Bot and the Teams app are made there once, and not first on the test tenant, where every check before this ran. DAE was seeded before that, and a second run of the seed fails on its fixed ids, so Jordan's principal there has no identity in the demo tenant. Without one, no card is sent and his press answers `not-an-approver`. `docs/DEPLOYMENT.md` gains a one-off step that inserts it (Thahsan, #327, 17 Nov).
