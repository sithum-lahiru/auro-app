# Tasks: AURO-29 the Teams bot

Foundations first. Four groups of under 600 changed lines each, excluding generated files and the lockfile, go as stacked sub PRs into `AURO-29/piyal/TeamsBot`. The sizes are estimates and include tests. A group that passes 600 lines is split, logged as a Low deviation.

The waits:

- **Group 1** waits for the plan PR and the locked tests.
- **Group 2** waits for AURO-28's models on this feature branch (design.md, decision 1).
- **DAE** waits for the final PR, because DAE deploys only from `develop`. So nothing is checked against Teams until then.
- **UAT** waits for the final PR on `develop` and a frozen branch that holds it, which Thahsan cuts.
- **The final PR** waits for AURO-28's final PR on `develop`, due Fri 20 Nov.

The dates: the Azure Bot is registered and a first Teams app uploaded this week, before the code. The four groups are done on the feature branch by Fri 20 Nov. The final PR, DAE's deploy and walkthrough, the frozen branch and UAT's deploy take Mon 23 and Tue 24 Nov, in that order, with the app installed for Jordan by Fri 20 Nov. Thahsan's gate is the card working on UAT by Wed 25 Nov, and Jordan approves in the console if it doesn't. The Applicant helper, gated on Fri 20 Nov, comes before this ticket in Piyal's order.

## 0. Before code

- [x] 0.1 Piyal fills in design.md's "I'm not sure about", and Thahsan confirms the tier, since the Plane ticket has none. Done on 17 Nov: T2, and prompts 3 to 7 answered on #327
- [x] 0.2 `/tests-from-plan`, run by Thahsan once the plan merges. Done when `scripts/check-locked-tests.sh auro-29-teams-bot` passes on the feature branch. Locked on 18 Nov, after the plan PR #355
- [x] 0.3 A spike on `microsoft-teams-apps`, thrown away afterwards, with its answers written into `deviations.md`. Its outbound half runs from Piyal's laptop with the bot's credential and needs no public endpoint. What the SDK checks on an invoke is read from its source and tried with a test key. Only the real round trip waits for DAE (Thahsan, #327, 17 Nov):
  - which of issuer, audience, signing keys and `serviceUrl` the SDK checks on an invoke, and whether it checks the tenant
  - whether a test can give its validator a key set
  - whether the bot can open a one-to-one chat from an Entra object id, and what Teams answers when the app isn't installed for that person
  - whether the SDK's routes mount on a FastAPI app the bot owns, beside a second listener
- [x] 0.4 On the demo tenant, which Piyal has had access to since 17 Nov, by hand: the bot's single-tenant Entra app with a secret, an Azure Bot on the free tier with the Teams channel on, and the steps written into `deploy/entra/README.md`'s "Teams bot". No id goes in the repo. Done on 17 Nov
- [x] 0.5 Ask Thahsan for DAE's public name for the bot, and its DNS record. Done on 17 Nov: `auro-dae-bot.typeb-lab.online`, with its record in
- [x] 0.6 Upload a first Teams app package to the demo tenant's catalogue, built by hand to the manifest design.md describes, with the bot's id from 0.4, because the upload takes hours to show. Piyal installs it for Jordan by Fri 20 Nov (Thahsan, #327, 17 Nov). Task 4.1 replaces it with the package `make teams-app` writes, under the same app id. Uploaded on 18 Nov. Jordan was to get it through the "Auro approvers" setup policy, assigned on 18 Nov, which hadn't installed it a day later. On 19 Nov Piyal added the app to Jordan's account by hand, and a send to his object ID opened the chat and put a test message in it

## 1. The service (`-Service`, about 350 lines)

- [x] 1.1 `pyproject.toml`: `microsoft-teams-apps`, `fastapi`, `uvicorn`, `httpx` and `auro-models`, pinned exactly, with FastAPI, uvicorn and httpx at Connect's versions. `uv lock`
- [x] 1.2 `settings.py`: `Settings.from_env(mapping)` as design.md's "The package" has it, over the values in "Configuration": `None` when unconfigured, and a `SettingsError` that names a setting and never a value. `Listen.from_env(mapping)` for the host and the two ports
- [x] 1.3 `app.py`: `build`, which `main` and the tests both use, and `chat.py`'s `Chat`, `Sent`, `NotReachable` and `TeamsUnavailable`. Two listeners in one process, `/healthz` on both, 404 for everything else until configured, and `main` serving until stopped. JSON log lines, as Connect's
- [x] 1.4 The notify token's gate: SHA-256, constant time, private listener only
- [x] 1.5 Tests: the settings table, both listeners' routes, and the gate. `tests/test_health.py` keeps passing. Verify `make check-python`
- [x] 1.6 `README.md`: run, test, and the values. The Dockerfile sets `HOST=0.0.0.0`, as Connect's does, and its comment loses "nothing to serve"

## 2. Sending a card (`-Notify`, about 450 lines)

- [x] 2.1 Not needed: AURO-28 reached this branch through `develop` (deviations.md)
- [x] 2.2 `card.py`: `ApprovalCard` to the Adaptive Card in design.md, with absent facts left out and every value as plain text
- [x] 2.3 `teams.py`: the `App`, and the real `Chat.send_card`, opening the one-to-one chat by object id and sending. It maps "not installed" and "no such person" to `NotReachable`, and timeouts, throttling and 5xx to `TeamsUnavailable`. It catches `httpx2`'s errors, and has a test of its own that raises them (deviations.md)
- [x] 2.4 `notify.py`: `POST /api/notify` in design.md's order, with the 8-second budget and the repeat memory kept until `expiresAt`
- [x] 2.5 The `teams_bot.notify*` log lines
- [x] 2.6 Tests with a fake `Chat`: each scenario of "Only the registry's token sends a card", "Each card reaches its approver once" and "A card shows metadata only", plus the repeat memory's expiry. Verify `make check-python`

## 3. Taking an answer (`-Answer`, about 450 lines)

- [x] 3.1 The issuer gate before the SDK, in `teams.py`: 401 for a token whose issuer isn't the Bot Framework's. `checks.py`: the channel, the tenant and `from.aadObjectId`, which the SDK doesn't check
- [x] 3.2 `registry.py`: the client for `/api/v1/approval-notifications/{id}/approve` and `/deny`, with the bot's token and a 5-second timeout. An error names the status and never the body
- [x] 3.3 The `adaptiveCard/action` handler in `teams.py`: the checks, the verb and notification id, the post, and the outcome table's answers. The outcome cards go in `card.py`
- [x] 3.4 The `teams_bot.answer*` and `teams_bot.invoke_refused` log lines
- [x] 3.5 Tests with a registry stub on `127.0.0.1` and signed test invokes: each scenario of the three answer requirements, and the canaries. Verify `make check-python`, and that the locked tests pass

## 4. The Teams app and the deploy (`-Deploy`, about 300 lines)

- [x] 4.1 `teams-app/manifest.json` and its two icons, and `make teams-app`, which fills the ids from the environment and writes the zip outside tracked files. The README gains the upload and install steps
- [x] 4.2 `deploy/compose/coolify.yaml` and `coolify.uat.yaml`: the `teams-bot` service with `restart`, 3978 for the proxy, 8080 unpublished, a health check and its values. Both header comments lose "teams-bot" from "pushed but not run". Both `coolify*.env.example` files and `deploy/.env.example` name each value. Verify `make check-deploy`, which keeps the two files in step
- [x] 4.3 `docs/DEPLOYMENT.md`: "The Teams bot" loses "for AURO-29 to confirm", gains the Azure Bot's name, `auro-teams-bot`, and its resource group, `auro-bot-rg`, with a line that OpenTofu doesn't manage them (Thahsan, 17 Nov), the bot's values and DAE's address, `auro-dae-bot.typeb-lab.online`, in the environments table. It names the registry's fourth bot value beside the bot's own, for DAE and UAT: `AURO_INTERNAL_ADDR=:8081` on the registry, next to `AURO_INTERNAL_API_URL=http://registry:8081` on the bot (Thahsan, 18 Nov). A new one-off section, "Adding the approvers' Microsoft identities to the running DAE", written like "Adding evidence packs to the running DAE": as `auro_migrate`, insert a `registry.principal_identity` row for `jordan.blake` and one for `priya.nair`, each with issuer `https://login.microsoftonline.com/<demo tenant id>/v2.0` and the person's object id as the subject, `ON CONFLICT DO NOTHING`. The ids are placeholders in the repo. The environments table's Teams bot row and the line that counts the images UAT pulls change to match, with AURO-117's count if it has landed. In "The Teams bot", two dates change for AURO-123's tasks 4.1 and 4.2 (Kasun, #354, 18 Nov): the endpoint moves to UAT by Tue 24 Nov, not Thu 26 Nov, and the Teams app was uploaded on 18 Nov, so its upload step becomes a check that it's there. `demo/northwind/WALKTHROUGH.md`: check 18 and the pending beat lose their placeholders
- [x] 4.4 Verify `make check` and `make images`. On 18 Nov `make images` built all seven, and `make check-python` and the Coolify files' check passed. `make check` in full stops at `tofu fmt` on Piyal's machine, which has no OpenTofu, so CI is what runs it. Then tell Kasun that `docs/DEPLOYMENT.md`'s "The Teams bot" has landed, because AURO-123's bot steps follow it

## 5. Close

- [x] 5.1 If AURO-4 has landed, update `docs/threat-model.md`: TM-TB-1 to TM-TB-4 and TM-TB-7. Not needed: on 19 Nov AURO-4 hasn't landed, and `develop` has no `docs/threat-model.md`
- [x] 5.2 Ask Kasun to add UAT's two steps to AURO-123's runbook, which carries the Wed 25 Nov gate: Thahsan cuts a frozen branch that holds this change and AURO-28 and re-points `auro-uat` to it, then by Tue 24 Nov the bot's values are set on UAT, the Azure Bot's messaging endpoint moves from DAE to UAT, and the walkthrough's steps 2 and 3 run there. Asked on 18 Nov. Kasun adds the two steps by a plan PR to AURO-123, with the tenant id check on its task 3.3, and asks Thahsan for a first frozen branch now and a second with this change
- [x] 5.3 `/self-review`. Run on 19 Nov, after the seven sub PRs and a merge of `develop`
- [x] 5.4 The final PR into `develop`, after AURO-28's, archives this change, on 19 Nov

## After the merge

Post-merge checks, kept on AURO-29's Plane ticket and not in this change (Thahsan, #327, 17 Nov):

- On DAE, deployed from `develop`: check `auro-dae` has `AURO_INTERNAL_ADDR=:8081` on the registry before the walkthrough, set the values, assign the name to port 3978, set the Azure Bot's messaging endpoint, and run `docs/DEPLOYMENT.md`'s "Adding the approvers' Microsoft identities to the running DAE", because DAE's seed can't add them now
- Before the walkthrough: Jordan has the Teams app since 19 Nov (task 0.6). Priya isn't in the "Auro approvers" policy and doesn't have it. If Teams sends her press on a forwarded card to the bot only when she has the app, add it for her first, or the forwarding beat shows nothing
- The walkthrough in design.md on DAE with the demo tenant, noted on the ticket with no tenant's ids. A fault is fixed by a further PR to `develop` under this ticket
