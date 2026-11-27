# Design: AURO-123 UAT's bring-up

This change runs what AURO-62 built. The how is in `docs/DEPLOYMENT.md`'s UAT sections, `deploy/tofu/README.md`, `deploy/entra/README.md`'s UAT steps and `demo/northwind/WALKTHROUGH.md`. The why behind them is in AURO-62's archived `design.md`. This file covers only what's new: the order, where results go, and what happens when a step fails.

## Interfaces

None. No TypeSpec, `.proto`, workflow input, variable or command line changes.

## Data changes

On UAT only, as AURO-62's design gives them. No migration and no backfill.

| Change | Rollback |
|---|---|
| `auro.environment = 'uat'` on `auro-uat-postgres`'s `postgres` database, set once in UAT setup step 5 | It goes with the server |
| The seed, with the demo tenant's four values from `~/.config/auro/uat-seed.env` | Reset |
| Each reset drops and rebuilds UAT's `auro` database | The reset rebuilds it. UAT holds nothing worth keeping (ADR-010) |

## How the work runs

- **Results.** One comment on AURO-123 per section run, giving the date, the frozen branch's version, and each step's number with pass or fail. No tenant ID, object ID or client ID goes in a comment. The first reset's row counts go on the ticket too, because step 16 compares later resets against them.
- **A step that proves wrong.** If the runbook is wrong and UAT is right, the step is fixed and runs again. If UAT is wrong, see Stop and amend. A fix to something another ticket runs from goes to `develop` the same day, as its own small PR. That mainly means `docs/DEPLOYMENT.md`'s UAT sections, which AURO-114's tasks 2.1 and 2.3, AURO-122 and AURO-29 follow. Its branch is cut from `develop`, not from the feature branch, so it carries no plan, and CI reads it as T0. The daily merge then brings it back. Any other fix is a commit on `AURO-123/kasun/UatBringUp` (Thahsan, on #316).
- **The labels.** The demo tenant gets no sensitivity labels and no Copilot licence. The adopted script is one flow through the gateway, Connect isn't live in it, and the close narrates Connect over the seeded rows (Thahsan, 17 Nov). So `AURO_SEED_MICROSOFT_LABELS` holds a placeholder pair, `no-labels-in-demo-tenant=pii`, only to get the reset past its check, and it's noted on AURO-123. The seed doesn't check a label ID against anything, so this adds one mapping that never matches (`demo/northwind/seed.sql`, the labels block).
- **The quota.** If Canada East's Standard quota is still pending when the rest of day 1 is done, the checks that need the two deployments, steps 3 and 5 and step 8's repeat of 5, stay open as a dated check in the walkthrough, logged in `deviations.md`, as agreed on #255.
- **The VM's size.** If the subscription has no quota for `Standard_D4as_v7` in Canada Central, `vm_size` in `uat.tfvars` picks another 4-vCPU, 16 GB size with Premium SSD. `main.tf` doesn't change, and the size goes in `deviations.md`.
- **The values file** lives in WSL, because Git Bash fails the reset's mode check. It's filled in an editor, never with `echo`. The test tenant's values never go in it (Thahsan, on AURO-118).

## Test strategy

T1, so no locked tests. AURO-62's locked tests and `make check-deploy` already cover the files this change runs. The walkthrough is the test: each "(walkthrough)" scenario in `openspec/specs/demo-environment/spec.md` is a step with a pass mark, and its results go on Plane. A runbook fix passes `make check`, and its step runs again on UAT.

## Non-functional requirements

- **Performance.** N/A. AURO-77 measures the hook's latency.
- **Security.** The console app holds no secret or certificate. Tenant values live only in Coolify, the `uat` GitHub environment, Azure, `uat-seed.env` and Vaultwarden. `uat.tfplan` is deleted after apply, and `ssh_sources` holds the Coolify host's real outbound IP. The bot's client secret goes into Coolify from Piyal directly, and UAT's two service tokens are its own, never DAE's, with copies in Vaultwarden.
- **Accessibility.** N/A. Nothing in the console changes, and step 15's keyboard-only pass checks it.
- **Privacy.** Northwind's fictional data and the demo tenant's test accounts only. The one-person query prints IDs only, and no ID reaches Plane.

## Rollout and rollback

AURO-62's dates. The subscription has existed since 17 Nov, so day 1 is the first working day after tasks 1.3 to 1.5 are done:

| When | What |
|---|---|
| Thu 19 Nov | Tasks 1.3 to 1.5 done, to keep these dates |
| Day 1 | Tasks group 2 |
| Day 2 | Group 3, once Thahsan cuts the frozen branch |
| Mon 23 Nov | The last day that day 1 can start and still leave a run on Fri 27 Nov. If it can't, Thahsan decides that day whether the run moves |
| Tue 24 Nov, Poya | Tasks 4.1 to 4.3, the Teams bot on UAT, straight after AURO-29's final PR and DAE's walkthrough on Mon 23 Nov |
| Wed 25 Nov | Thahsan's gate: Jordan's card on UAT |
| Before Thu 26 Nov | Task 4.4 |
| Thu 26 Nov | Group 5 |
| Fri 27 Nov | Group 6. AURO-123 closes when the run passes |

Rollback is AURO-62's: pin `IMAGE_TAG` on `auro-uat` to an earlier `:<sha12>`, then check the revision label; reset for data; `tofu destroy` for Azure, with the console app's federated credential and redirect URI removed by hand; and Thahsan for DNS. For the bot, unsetting `AURO_TEAMS_BOT_URL` on `auro-uat` stops cards once `auro-uat` is redeployed, because the registry reads its values only at start. Approvals then wait in the console inbox (AURO-29's design), and the Azure Bot's messaging endpoint goes back to DAE's, as "The Teams bot" says under Moving back. A runbook fix is reverted.

## Observability

`deploy-verify.sh` on each deploy, each container's log in Coolify, Entra's sign-in logs (AADSTS70021, AADSTS50105) and the OpenAI account's metrics. **If this is wrong, and how we would know:** within an hour, a walkthrough step fails, and its number names what's wrong.

## Risks

- **High: tasks 1.3 to 1.5 are late.** The subscription, the console app and the accounts exist, but day 1 also needs 1.3's access, 1.4's keys and 1.5's values in Vaultwarden, which are other people's to give. If day 1 can't start by Thu 19 Nov, Kasun tells Thahsan, and AURO-122's owner hears that its UAT day moves. Mon 23 Nov is the last day, as above.
- **High: the acceptance run needs every scene.** A failed beat goes to its ticket, and both runs repeat from a reset once it's fixed. This change's scope stays the same.
- **High: Canada East quota.** A dated check, not a fallback: there's no Global or Data Zone deployment (ADR-020).
- **Medium: the code flow with a federated credential first runs on day 2.** Step 9's client credentials check proves the trust on day 1.
- **Medium: Coolify may hold an environment change until the next deploy.** The revision check under Rolling back has only run on plain Compose. It runs once on the VM on day 2. If Coolify holds the change, Kasun proposes the shorter order: set `IMAGE_TAG` back to `uat` just before the fix's release (Thahsan, on #200).
- **Medium: step 11's approval expires a day after a reset.** Run it within a day of one.
- **Medium: AURO-29's final PR lands late.** Tasks 4.1 to 4.3 need it on a frozen branch by Tue 24 Nov. If it isn't, Jordan approves in the console (proposal.md, AURO-29).
- **Medium: Tue 24 Nov is Poya.** Tasks 4.1 to 4.3 need Kasun, Piyal and Thahsan that day. If one of them isn't working, all that's left before Wed 25 Nov's gate is that morning.
- **Low: one bot, one endpoint.** DAE's cards stop when the endpoint moves to UAT, so it moves only once Piyal says AURO-29's walkthrough on DAE is done (task 4.3).
- **Low: a rollback after AURO-117.** Once `case-system` is on UAT, an older `:<sha12>` has no image for it.

## Stop and amend

- AURO-62's list still holds: a secret or certificate on the console app, an API key on the OpenAI account or a Global or Data Zone deployment, a UAT deploy from anything but a frozen branch or by anything but `deploy.yml`, `agentgateway` in `coolify.uat.yaml`, and Langfuse or the OTel collector on UAT.
- An edit to what UAT runs: `coolify.uat.yaml`, `scripts/uat-reset.sh`, `demo/northwind/seed.sql`, `deploy/tofu/uat/*.tf`, a migration or a grant. After an amendment here, such a fix goes to the frozen branch by PR, with a twin PR to `develop` (ADR-003).
- A walkthrough pass mark changed so that a step passes.
- Fixing a scene.

## I'm not sure about

- **The label IDs by day 2.** `scripts/uat-reset.sh` refuses to run until `AURO_SEED_MICROSOFT_LABELS` is set, which seemed to need the IDs of the demo tenant's published sensitivity labels. Will they be published by the first reset on day 2, and by whom? *Answered: AURO-78 owned them, but the tenant has only Business Basic, which doesn't cover labels (Piyal, 17 Nov). Thahsan then decided on 17 Nov that the demo tenant gets no labels, so the reset always uses a placeholder (How the work runs, The labels).*
- **The console app and the accounts.** Does AURO-78 register the Auro console app in the demo tenant and make the Northwind accounts, or are they this change's? AURO-78's description names Piyal for "tenant, Copilot Studio and Entra app setup", but lists neither. *Piyal, 17 Nov: AURO-78 has done both. The app has its three app roles, UAT's redirect URI and no credential, with Maya, Jordan and Priya assigned, and their accounts exist. Step 13 uses one of the team's own accounts. Left here: the federated credential and Assignment required (task 2.4).*
