Tier: T2

# AURO-62: the demo environment

Plane: AURO-62, "Demo environment". Author: Kasun (`kasun`).

## Problem

The demo on Tue 1 Dec 2026 runs on UAT, and UAT doesn't exist. ADR-003 defines it as an Azure VM in Canada Central, added as a second server to the Coolify that runs DAE, deployed only from frozen branches, with Entra as its identity provider. ADR-010 gives the demo Postgres 16 on the VM, local storage for evidence, Coolify secret variables and Standard model deployments in Canada East. ADR-020 makes those models keyless, through managed identity, and says managed identity is proven on UAT.

Five gaps stop that from working today:

- **No Azure resources.** There's no VM, no managed identity and no Canada East model resource. `deploy/tofu/`, where ADR-010 puts cloud work, doesn't exist.
- **No way to sign in on UAT.** No deployed console may use a client secret (ADR-013), and the registry refuses `credential: { kind: assertion }` (`internal/identity/config.go:149-151`). The issuer file in the image is Keycloak's. The assertion ticket builds the credential (Other plans), and this change gives it an identity, a federated credential and a deployment.
- **No compose file for UAT.** `deploy/compose/coolify.yaml` runs Keycloak and refuses to start without its values.
- **No way to deploy to UAT.** `deploy.yml` offers only `dae`, and its checks expect a Keycloak issuer (`deploy.yml:72-89`, `deploy.yml:177`).
- **No way to run the demo twice.** The seed fails a second time on its fixed ids (`docs/DEPLOYMENT.md:72`), and there's no reset.

The ticket is done when its code and runbooks are on `develop`, and it closes when #255 merges. Standing UAT up, and the acceptance run, where the full demo script runs end to end on the UAT VM twice in a row with a reset between the runs, are AURO-123's (Other plans; Thahsan, on #291).

The ticket text says "dev IdP realm". ADR-012 overrides it: "the demo uses Entra, not a dev identity realm".

Who has it: the people running the 1 Dec demo, and every ticket whose scene runs on UAT: the hook, the gateway, Connect, the Teams bot and the console. Why now: ADR-003 says identity and latency must be tested on UAT before the code freeze on Thu 26 Nov. `hook.<domain>` moves to UAT by DNS that day (ADR-023), and the first rehearsal is Fri 27 Nov.

Tier T2. It changes the `deploy-flow` and `ci-gates` specs, and its reset deletes UAT's data, which is on the stop-and-amend list (ADR-007). Kasun confirmed T2 on 9 Nov 2026. On 10 Nov, Thahsan moved the sign-in path change to the assertion ticket, which is T2 on its own.

## Non-goals

- **Building any scene.** The Authorizer (D-001, D-002), the hook (HK-001), the gateway's routes and `ext_authz` (B-001, D-001), Connect (AURO-76), approvals and the Teams bot (T-004, T-005) and the demo console (AURO-64) each own their scene. This change runs them on UAT, adds their services to UAT's compose file as they land, except the gateway, which waits for AURO-8, and reports what fails to their owners.
- **The assertion credential.** The assertion ticket builds `credential: { kind: assertion, source: azure_vm }` in `internal/identity`, the `internal/azurevm` adapter, and `config/identity/issuers.entra.yaml` in the registry image. This change sets up what that code uses on UAT.
- **The seed's people, labels and models.** AURO-76 adds an Entra identity for each Northwind person from `auro.seed_microsoft_people`, and the label mappings, without putting a tenant value in the repo. AURO-63 (DM-002) fixes Model Y's region. This change sets their values on UAT and doesn't edit `demo/northwind/seed.sql`.
- **Generating evidence packs.** V-003, in Sprint 3. Scene 5 uses AURO-64's sample pack.
- **Recovery, backups and high availability.** ADR-010 gives the demo no recovery.
- **Azure Policy on SKUs.** ADR-020 has Azure Policy deny Global and Data Zone SKUs on a client's resource. The demo's two deployments are Standard by construction, and the policy waits for the client modules.
- **The Entra app script.** ADR-013's script for the apps doesn't exist yet. This change sets the console app by hand and records each step in `deploy/entra/README.md`, which is that script's spec.
- **Connect's credential.** AURO-76 owns it. ADR-013 says a certificate on a VM, and the user-assigned identity this change makes could also serve. AURO-76 decides.
- **Prod and client clusters.** AKS, Key Vault and the Helm chart come later (ADR-003, ADR-010).
- **Any schema, migration, TypeSpec or `.proto` change.**

## Blast radius

| Kind | Touched |
|---|---|
| Azure | New `deploy/tofu/uat/`: a resource group, network and VM in Canada Central, two user-assigned identities, an Azure OpenAI account in Canada East with local auth off and two Standard deployments, and one role assignment. New `deploy/tofu/README.md`. `.mise.toml` gains OpenTofu, which ADR-006 already chose |
| Entra, by hand | The demo tenant's console app gains UAT's redirect URI, Assignment required, a federated credential that trusts the console identity, and a third assigned user, the auditor, for Priya Nair |
| Modules (Go) | None. The assertion ticket owns `internal/identity`, `internal/azurevm` and `cmd/registry` |
| Config | None. The assertion ticket owns the issuer files |
| Deploy | New `deploy/compose/coolify.uat.yaml` and `coolify.uat.env.example`. `.github/workflows/deploy.yml` offers `uat` and reads `ISSUER_URL` instead of `KEYCLOAK_PUBLIC_URL`. New `scripts/check-coolify-files.sh`, and `make check-deploy` in a new `make/deploy.mk`, part of `make check`. New GitHub environment `uat` |
| CI | `.github/workflows/ci.yml` gains a `deploy` path filter (`deploy/**`) and a `deploy` job that runs `make check-deploy`, also on tooling changes. `CONTRIBUTING.md`'s Checks table gains the job |
| Demo | New `scripts/uat-reset.sh`. New `demo/northwind/WALKTHROUGH.md`, the acceptance run's checks per scene |
| Docs | `docs/DEPLOYMENT.md` gains UAT, and `deploy/entra/README.md` records the demo tenant's setup |
| Specs | `deploy-flow` and `ci-gates` change. New `demo-environment` |
| Tables | No schema change. The reset drops and rebuilds UAT's `auro` database |
| Endpoints | None |
| Dependencies | No new Go, Python or JavaScript dependency. OpenTofu, with the `azurerm` 5 provider, and the `azapi` provider only if `azurerm` can't set something |
| Jobs, flags | None |

## Other plans

- **The assertion ticket** (AURO-119, T2, with its own plan, on `develop` since #268 on 14 Nov). Groups 2 and 3 of this plan's first draft: the `console-login` delta, `${NAME}` in `client_id`, the assertion credential, `AssertionSource` and the new `Check` in `internal/identity`, the new `internal/azurevm` adapter, the registry's wiring, `config/identity/issuers.entra.yaml` in the image, and their locked tests. AURO-8 doesn't depend on it, because the gateway checks tokens itself with agentgateway's `jwtAuth`, and reads neither the issuer file nor `Check` (Thahsan, 14 Nov 2026). It has to be on `develop` before the frozen branch is cut. AURO-62 depends on it: UAT's compose file names its issuer file and env variables, and UAT can't sign in without it. It also takes the clash with AURO-64 on `cmd/registry/config.go`.
- **AURO-76** (Piyal, Copilot activity, plan open). Its seed reads `auro.seed_microsoft_tenant`, `auro.seed_microsoft_people` and `auro.seed_microsoft_labels`, and gives each Northwind person an Entra identity. That covers ADR-012's one-person-across-scenes for UAT, so this change only sets those values and doesn't edit `seed.sql`. It also updates ADR-012's consequence about the seed and Entra ids, and edits `docs/DEPLOYMENT.md` step 10. This change adds a UAT section beside it, and whichever merges later resolves the conflict. The seed doesn't depend on Connect's code, so it reaches `develop` early under its own ticket, AURO-118, by about Wed 18 Nov, rather than with AURO-76's final PR. If AURO-76 is on `develop` by then, AURO-118 has nothing left to build (Thahsan, 15 Nov 2026). Until it lands, a UAT sign-in creates a new observed person instead of the seeded one. Thahsan raises it with Piyal. This change closes when #255 merges, so Mon 23 Nov is the latest date for AURO-123 to chase it, and the frozen branch waits for it (`design.md`, Risks).
- **AURO-64** (Kishon, demo console, implementing). It adds the `evidence-packs` volume and `AURO_EVIDENCE_DIR` to `coolify.yaml`, a sample pack row to the seed, and a step to `docs/DEPLOYMENT.md`. UAT's file needs the same volume. `check-coolify-files.sh` fails until both files have it, so whichever lands second carries it. Both edit `docs/DEPLOYMENT.md` by adding sections.
- **AURO-73** (Kishon, approved models, implementing). Its list names `gpt-4.1-mini` 2025-04-14 and `gpt-4o` 2024-11-20, Standard, in Canada East. This change's deployment names are the model names, which the gateway spike also defaults to, so the list and the resource agree. AURO-73 leaves Model Y's region to AURO-63.
- **AURO-7** (Thahsan, model routes, final PR #178). It adds `agentgateway` to `coolify.yaml`, with placeholder credentials and no caller check, and lands on `develop` before this amendment. UAT's file leaves it out until AURO-8, and the drift check allows its absence there and refuses it there (Thahsan, on #132, 10 and 11 Nov 2026). It also modifies deploy-flow's "Coolify's compose file fails loudly" and "A deploy proves itself", and archives first, so this change's delta carries its text.
- **AURO-8** (Thahsan, the gateway's caller check, plan PR #176). Its caller check is what lets the gateway onto UAT. It lands without its UAT group, which moved to AURO-122.
- **AURO-122** (the gateway on the demo tenant and UAT) and **AURO-114** (the MCP route). Both edit `coolify.uat.yaml`, so they need this change on `develop`. AURO-122 adds `agentgateway` to it with the demo tenant's values and the gateway identity, drops the drift check's rule for it, allow-lists the gateway's UAT differences instead, and has the reset read the agents' two client IDs (Thahsan, 15 Nov 2026).
- **AURO-123** (Kasun, T1). It stands UAT up on the Auro UAT subscription and deploys it for the first time: group 1's steps in Azure, Entra and Coolify, and task 7.2. Then it runs the dated checks and the acceptance run, and stays open until that passes (`tasks.md`, Moved to AURO-123). It runs this change's "(walkthrough)" scenarios, whose requirements and code stay here, so it adds none of its own. It waits for AURO-78's demo tenant and subscription, and for Thahsan to cut the frozen branch (Thahsan, 16 Nov 2026).
- **AURO-28** (approvals, plan PR #279). It adds four optional values to the registry, `AURO_INTERNAL_ADDR`, `AURO_TEAMS_BOT_URL`, `AURO_TEAMS_BOT_NOTIFY_TOKEN` and `AURO_TEAMS_BOT_TOKEN_SHA256`, and an internal port, 8081, that's never published. Whichever of the two lands second adds them to `coolify.uat.yaml` and `coolify.uat.env.example`, and the drift check fails until it does. The proxy routes only 8080, the port in the registry's domain. `/healthz` stays as it is: a stalled notifier is a log line, `approvals.notifier_stalled`, not a 503, which would drop the registry from Coolify's proxy. With `AURO_TEAMS_BOT_URL` unset, the registry sends no cards, and approvals still expire and wait in the console, so UAT leaves it unset until `teams-bot` runs there (Thahsan, 16 Nov 2026). Jordan's card reaches Teams through AURO-76's seed and the `jordan.blake` entry in `AURO_SEED_MICROSOFT_PEOPLE` (Thahsan, 14 Nov 2026).
- **AURO-89, AURO-25, AURO-86 and AURO-102.** None of their files overlap. The Authorizer they lead to joins UAT's compose file when its ticket puts it on DAE. The gateway waits for AURO-8.
- **AURO-4** (Thahsan, threat model, open). It should record that any container on the UAT VM can get either identity's token from the metadata service (see Risks in `design.md`).
- **Every ticket that adds a service to `coolify.yaml`.** Once this change is on `develop`, CI's `deploy` job fails until the service is in `coolify.uat.yaml` too, except `agentgateway` until AURO-8. That's intended, and the tech lead hears about it before the final PR.
