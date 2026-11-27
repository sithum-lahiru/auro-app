Tier: T1

# AURO-123: UAT's bring-up

Plane: AURO-123, "Stand UAT up on the Auro UAT subscription, and deploy it for the first time".

## Problem

AURO-62 put UAT's code on `develop` (#255 and #310, with AURO-129's walkthrough checks in #311), but nothing runs it yet. Its only `tofu apply` was a dry run on a free trial, and every "(walkthrough)" scenario in the `demo-environment` spec needs the Auro UAT subscription. That subscription has existed in the demo tenant since 17 Nov. But the tenant is new, so what the runbook found ready in the test tenant has to be made there first (`tasks.md`, group 1). Until UAT stands, the demo on Tue 1 Dec has nowhere to run, AURO-114's path check and AURO-122's UAT day can't start, and nobody can rehearse.

Who has it: Kasun, who stands UAT up, and each scene's owner, whose checks run there. Why now: AURO-62's archived `tasks.md` moved its bring-up, its dated checks and the acceptance run here on 16 Nov, and the acceptance run is Fri 27 Nov.

Tier T1: it runs AURO-62's runbook and walkthrough, and its only repo changes are fixes to that runbook. There's no contract, schema, migration or request-path change. No requirement moves here, because AURO-62 kept them all, so this change has no spec delta (`skip_specs: true`). Its acceptance criteria are the spec's existing "(walkthrough)" scenarios, run from `demo/northwind/WALKTHROUGH.md`.

## What changes

- UAT exists: `deploy/tofu/uat` applied on the Auro UAT subscription, the console app set up in the demo tenant, the VM in Coolify with `auro-uat-postgres`, and `auro-uat` deployed from the first frozen branch, seeded and reset.
- Every walkthrough section runs on UAT in the order `tasks.md` gives, up to the acceptance run on Fri 27 Nov. Each result goes on AURO-123 in Plane, never in the repo. The ticket's description says to record the Azure checks in `WALKTHROUGH.md`, but the walkthrough has said "never here" since #255, so they go on Plane too.
- By Tue 24 Nov, the Teams bot on UAT: AURO-29's two UAT steps (its task 5.2, agreed by Thahsan on #327), on a frozen branch that holds AURO-28 and AURO-29 (tasks 4.1 to 4.3).
- A runbook step that proves wrong on UAT is fixed where it's written. The fix goes on the feature branch, or on `develop` the same day when another ticket follows that step.

## Non-goals

- Building or fixing a scene. A failed beat goes to its own ticket.
- The gateway on UAT (AURO-122), its MCP route (AURO-114), the case system (AURO-117), the Teams bot's code and its DAE setup (AURO-29), the Applicant helper, and Connect on the demo tenant (AURO-124, held until after 1 Dec).
- Any edit to `coolify.uat.yaml`, `scripts/uat-reset.sh`, `deploy/tofu/uat/*.tf`, `demo/northwind/seed.sql`, a migration or a grant (design.md, Stop and amend).
- The beats' commit to the walkthrough once AURO-65's script locks on Thu 19 Nov. It's a T0 under its own ticket.

## Blast radius

| Kind | Touched |
|---|---|
| Azure | The Auro UAT subscription: `auro-uat-tfstate` and its storage account, made by hand, then `auro-uat-rg` from `deploy/tofu/uat`, and the messaging endpoint of the Azure Bot `auro-teams-bot`, in `auro-bot-rg`, which tofu doesn't manage |
| Entra | The demo tenant's Auro console app, which AURO-78 registered with its roles, assignments and UAT's redirect URI: its federated credential and Assignment required |
| Coolify | A second server, `auro-uat-postgres` and the `auro-uat` resource, with `teams-bot`'s domain and the bot's values |
| DNS | `auro-northwind` and `auro-northwind-bot`, both DNS only, made by Thahsan |
| GitHub | The `uat` environment, its protection and its variables |
| UAT's database | Created, marked with `auro.environment = 'uat'`, seeded and reset. DAE's isn't touched |
| Repo | Only if a step proves wrong: `docs/DEPLOYMENT.md`'s UAT sections, `deploy/tofu/README.md`, `deploy/entra/README.md` and `demo/northwind/WALKTHROUGH.md` |
| Modules, tables, endpoints, jobs, flags | None |

## Other plans

- **AURO-78** (in progress, Piyal) no longer blocks the subscription. Auro UAT has existed in the demo tenant since just after midnight on 17 Nov, with Thahsan as Owner. AURO-78 has also made the console app and the Northwind accounts (task 1.5). The tenant gets no sensitivity labels or Copilot licence, because Connect isn't live in the adopted script (Thahsan, 17 Nov), so the reset uses a placeholder for the labels (task 1.2).
- **AURO-118** closes (task 1.1). Its seed code arrived with AURO-76 (#286), and the four values in `~/.config/auro/uat-seed.env` are task 3.3 here.
- **AURO-114** (plan in flight). Its task 2.1 runs on UAT's Coolify, so it waits for this change's day 1. Its task 2.3 edits `coolify.uat.yaml` and `DEPLOYMENT.md`'s UAT sections, which this change may also fix, so both merge `develop` daily.
- **AURO-28** adds the registry's four Teams bot values and an unpublished internal port to both Coolify files. AURO-62 landed first, so AURO-28 added UAT's itself (its task 5.5). It's on `develop` (#326), so the first frozen branch carries it. Task 3.1 leaves its four values empty, so approvals wait in the console inbox, and task 4.2 sets all four: `AURO_INTERNAL_ADDR`, `AURO_TEAMS_BOT_URL`, `AURO_TEAMS_BOT_NOTIFY_TOKEN` and `AURO_TEAMS_BOT_TOKEN_SHA256`. Its rehearsal check on UAT is Thahsan's gate on Wed 25 Nov, as AURO-29's design gives it, and it needs the people's values from task 3.3, so that the bot reaches Jordan.
- **AURO-117** (plan in flight) adds `case-system`, a tenth image, to `coolify.uat.yaml`. If it's on `develop` when the frozen branch is cut, UAT's first deploy runs it. From then on, a rollback must name a `:<sha12>` built after it. AURO-117 updates the runbook's image counts itself.
- **AURO-122** (no plan yet) takes day 3, once UAT is up, and its owner hears from Kasun if day 1 is late. **AURO-124** is off the demo path, and is held until after 1 Dec (Thahsan, 17 Nov).
- **AURO-29** (Piyal) has already made the Entra app "Auro Teams bot", the Azure Bot `auro-teams-bot` and the Teams app "Auro Approvals", the app early because its upload takes hours to show. The bot sits in its own resource group, `auro-bot-rg`, outside tofu, so a `tofu destroy` of UAT leaves it alone. Its task 5.2 puts its two UAT steps here as tasks 4.1 to 4.3 (Thahsan, on #327). Jordan's Teams app, through a setup policy, stays with AURO-29. Before 4.3, Piyal confirms that Jordan has it and that AURO-29's walkthrough on DAE is done. They follow `docs/DEPLOYMENT.md`'s "The Teams bot" as AURO-29's deploy group leaves it, and Piyal says when that lands. One bot serves DAE and UAT through one messaging endpoint, so DAE's cards stop when it moves to UAT. If Jordan's card doesn't work on UAT by Wed 25 Nov, he approves in the console instead. The Pending beat's walkthrough check then changes to match before the run, which is Thahsan's decision of 17 Nov, not a stop and amend.
- **The Applicant helper** (Piyal, in Copilot Studio) has a gate on Mon 23 Nov, moved from Fri 20 Nov on 17 Nov (Thahsan, on AURO-123). If it can't call the case-system tools through the gateway by then, the demo switches to the intake agent (Thahsan, 17 Nov). The script's beats follow whichever it is, in the beats' T0 (Non-goals).
