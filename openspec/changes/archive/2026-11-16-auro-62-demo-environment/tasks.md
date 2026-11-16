# Tasks: AURO-62 the demo environment

Foundations first. Each group is one sub PR into `AURO-62/kasun/DemoEnvironment`, under 600 changed lines, and lands its own tests and docs. Groups 4 and 5 don't need group 1 merged, so they can go ahead in parallel. Group 6 builds on the walkthrough file that group 1 creates. Merge `develop` into the feature branch daily.

Group 1's steps in Azure, Entra and Coolify, and task 7.2, moved to AURO-123 on 16 Nov (see [Moved to AURO-123](#moved-to-auro-123)). Their files stay here.

Groups 2 and 3, the assertion credential and the VM's identity in the registry, moved to the assertion ticket, which lands on `develop` first (proposal, Other plans). The numbers skip them so the review's references still hold.

## 1. Azure in OpenTofu (`-Azure`)

- [x] 1.1 `.mise.toml`: pin OpenTofu to an exact version. `deploy/tofu/README.md`: who runs tofu and how, and the state storage account's one-time setup, with shared key access off. Check: `mise install` gives `tofu version` at the pin
- [x] 1.2 `deploy/tofu/uat/`: `versions.tf` with the `azurerm` 5 pin and backend, `variables.tf`, `outputs.tf`, `uat.tfvars.example`, and in `main.tf` the resource group, network, security group, public IP, VM and both identities. Check: `tofu validate` passes. The network scenario's check after apply moved to AURO-123
- [x] 1.3 `main.tf`: the OpenAI account in `canadaeast` with local auth off, both Standard deployments, and the gateway identity's role. Check: `tofu validate` passes. Reading the state for the account's keys after apply, and the deployments scenario, moved to AURO-123
- [x] 1.4 `make check-deploy` in a new `make/deploy.mk`, part of `make check`: `tofu fmt -check`, `tofu validate` after `init -backend=false`, and `trivy config deploy/tofu`. Then the `deploy` path filter and job in `.github/workflows/ci.yml`, and the job's row in `CONTRIBUTING.md`'s Checks table. If group 1 nears 600 lines, this task goes first as its own sub PR (`-Checks`). Check: the sub PR's CI shows `deploy` running `make check-deploy`, and a commit with a misformatted `.tf` file fails it
- 1.5 Moved to AURO-123: confirming the subscription is in the demo tenant, and the apply
- [x] 1.6 Create `demo/northwind/WALKTHROUGH.md` with only its Azure section: the gateway-identity, key and console-identity model checks, from a shell on the VM and again from a container on Docker's bridge network. Check: each is a step with a pass mark. Running them moved to AURO-123
- [x] 1.7 Record in `deploy/entra/README.md` the console app's UAT setup: a federated credential for the console identity, Assignment required, a third user with the `auditor` role for Priya Nair, and the client credentials check from the VM with the console identity's `api://AzureADTokenExchange` token as `client_assertion`. Check: each step says what to set and how to check it, with no tenant value. Doing it in the demo tenant moved to AURO-123
- [x] 1.8 `docs/DEPLOYMENT.md` gains UAT's first-time setup: the VM as a Coolify server, its login to `registry.typeb-lab.online`, and `auro-uat-postgres` with the `auro` database, the bootstrap, the logins, and `auro.environment = 'uat'` on its `postgres` database. Check: the runbook has each step, with no tenant value. Doing it on the VM moved to AURO-123

## 4. UAT's compose file and deploy (`-Compose`)

- [x] 4.1 `deploy/compose/coolify.uat.yaml` and `coolify.uat.env.example`, with AURO-64's `evidence-packs` volume if it's on `develop` by then, and without AURO-7's `agentgateway`. Check: every `coolify.uat` scenario in the deploy-flow spec passes, and Trivy's secret scan finds nothing in the env example
- [x] 4.2 `scripts/check-coolify-files.sh`, in `make check-deploy`, reading both files with both env examples, UAT's last. Until AURO-8, `agentgateway` is on its allow-list in `coolify.yaml` alone, and refused in `coolify.uat.yaml`. Check: the five drift scenarios pass, each drift against a temp copy, with the gateway-on-UAT scenario run by hand and its output on the sub PR until a locked test covers it, and CI's `deploy` job fails on a PR that adds any other service to `coolify.yaml` alone
- [x] 4.3 `.github/workflows/deploy.yml`: the `uat` option, and `ISSUER_URL` in the values check and the verify step. Check: the environments-offered and missing-issuer-variable scenarios pass, and `actionlint` is clean
- [x] 4.4 `docs/DEPLOYMENT.md`: UAT's compose resource, its values, the domains Thahsan gives, the `uat` GitHub environment and its protection, releasing to UAT, verifying, rolling back, and re-pointing the resource for each frozen branch. Also a section for setting `ISSUER_URL` on `dae` before the first DAE deploy after this change. Check: the runbook names every value in `coolify.uat.env.example` and in the `uat` environment

## 5. The reset (`-Reset`)

- [x] 5.1 `scripts/uat-reset.sh`: the guard, the prompt, the values file and its mode check, stop, drop and rebuild, the marker, migrate, start, seed and counts, with remote commands through `UAT_SSH`. Check: the not-UAT, stopped-halfway, no-confirmation and no-tenant-value scenarios pass with a stubbed `UAT_SSH`
- [x] 5.2 `docs/DEPLOYMENT.md`: resetting UAT, the values file, and what a reset keeps (the evidence volume, the logins) and drops (sessions, every row). Check: the runbook names the values file and each setting in it, and 5.1's stubbed scenarios still pass. The reset's run on UAT moved to AURO-123

## 6. The walkthrough and the public addresses (`-Walkthrough`)

- [x] 6.1 Complete `demo/northwind/WALKTHROUGH.md` beside group 1's Azure section: the Entra checks from task 1.7, sign-in, the no-role refusal, sign-out, Priya seeing scene 5 without Approve and Deny, and each scene's checks, built from `docs/data-model.md`'s five scenes and the demo script Thahsan sends. Each scene names its ticket. It also holds the dated checks the Workflow follow-up runs: the hook's latency, the public addresses, the acceptance run and the one-person query after both runs. Check: every scenario in the `demo-environment` spec that a machine doesn't test, and each dated check, is a step with a pass mark
- [x] 6.2 `docs/DEPLOYMENT.md`: moving `hook.<domain>` on Thu 26 Nov and checking its certificate, the Teams bot's UAT address and the Azure Bot's endpoint, and moving them back. Check: the steps name each record and setting, with no tenant value

## 7. Bring-up and close

- [x] 7.1 Merge `develop`, confirm the assertion ticket is on it, and add any service that has landed on DAE to `coolify.uat.yaml`, except `agentgateway`. It stays off UAT until AURO-8 gives it a caller check, because UAT's managed identity is live from the first start, and AURO-122 adds it. Then `/self-review` and the final PR into `develop`. Check: CI is green, the `deploy` job included, so `coolify.uat.yaml` has no `agentgateway`
- 7.2 Moved to AURO-123: UAT's first deploy, its seed and its first reset

## Moved to AURO-123

On 16 Nov 2026, Thahsan moved UAT's bring-up to AURO-123, Kasun's, because the demo tenant and the Auro UAT subscription (AURO-78) aren't there yet, and AURO-28, AURO-122 and AURO-114 need UAT's files on `develop`. Every requirement stays here. The scenarios that need the subscription are marked "(walkthrough)" in the specs, and AURO-123 runs them from the walkthrough, in this order, recording each result on AURO-123. The dated checks and the acceptance run moved with them, so AURO-62 closes when #255 merges, and AURO-123 stays open until the acceptance run passes (Thahsan, on #291). `design.md`'s Rollout counts the days, and its Risks say who hears if the subscription is late:

- **From 1.5.** On the first day, confirm the subscription is in the demo tenant, and raise it with Thahsan the same day if it isn't (`design.md`, Risks). Then apply. Check: the walkthrough's step 1, nothing has drifted.
- **From 1.2 and 1.3.** The walkthrough's steps 2 to 4: the network, the deployments, and no key in state. The provider doesn't read the keys with local auth off (`design.md`, OpenTofu), so a key in state is a failure to raise with Thahsan, not a move to `azapi_resource`. If the Canada East quota is still pending when the rest is done, the checks that need the two deployments stay open as a dated check in the walkthrough, logged in AURO-123's deviations, as agreed on #255.
- **From 1.6.** The walkthrough's steps 5 to 8, from the VM and from a container. Check: 200, then 401 or 403, then 401 or 403, each time.
- **From 1.7.** `deploy/entra/README.md`'s UAT steps 1 to 3 in the demo tenant, then the walkthrough's steps 9 and 10. Check: Entra returns a token, and the console app holds no secret.
- **From 1.8.** Steps 3 to 5 of `docs/DEPLOYMENT.md`'s UAT first-time setup. Check: Coolify validates the server, and `docker pull` of `auro-registry:dae` works on it.
- **From 7.2.** Once AURO-118's seed, or AURO-76's, is on `develop` and Thahsan cuts the frozen branch, point `auro-uat` at it, set the `uat` environment's values, deploy it and seed it, then run `scripts/uat-reset.sh` once, with the people's values in `~/.config/auro/uat-seed.env`. Check: UAT reaches the new version, then the walkthrough's sign-in steps 11 to 15 and its reset, step 16, pass, and no tenant ID or object ID appears in the command lines, output or shell history that run's seed step leaves.
- **Before Thu 26 Nov.** As ADR-003 asks, the walkthrough's Azure, Entra, sign-in and reset sections again on UAT. The hook's latency is AURO-77's (`deviations.md`).
- **Thu 26 Nov.** Upload the Teams app and move the Azure Bot's endpoint, as `docs/DEPLOYMENT.md`'s UAT's public addresses says, then run the walkthrough's public addresses: the console's, the bot's and, once AURO-114 has routed it, the gateway's `/mcp`.
- **Fri 27 Nov.** The acceptance run, the walkthrough's steps 19 to 23: the script twice, with a reset between and nothing fixed, redeployed or restarted by hand, and the one-person query after each run. A failed check fails the run and goes to its beat's ticket, and both runs repeat from a reset once it's fixed. AURO-123 closes when the run passes. Then the recorded rehearsal on Mon 30 Nov, step 24.

## Workflow follow-up

- Archive this change inside the final PR into `develop`, not as a separate PR. The deploy-flow delta carries AURO-7's text in "Coolify's compose file fails loudly" and "A deploy proves itself", and AURO-18's Authorizer in the first. Before archiving, compare both with the main spec again, and carry any text another change has archived into them since.
- Fixes found on UAT after the final PR go to the frozen branch by PR, each with a twin PR to `develop` (ADR-003).
- After the demo, the tech lead decides whether UAT stays or is destroyed with `tofu destroy`.
- AURO-4's threat model records that any container on the UAT VM can get either identity's token from the metadata service (F1 on the plan PR).
