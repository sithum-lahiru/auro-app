# Design: AURO-62 the demo environment

UAT is DAE's setup moved to Azure, with three differences: Entra replaces Keycloak, the console signs in with no secret, and models are keyless. Everything else copies DAE: a Coolify Docker Compose resource, Postgres 16 as a native resource, images pulled by tag, and a manual `deploy.yml`. Until AURO-8, UAT also leaves out the gateway (Coolify values for UAT).

## Shape

| Piece | DAE today | UAT |
|---|---|---|
| Compute | Coolify on Type B's Contabo server | `auro-uat-vm` in Canada Central, a second server in the same Coolify |
| Compose | `deploy/compose/coolify.yaml`, from `develop` | `deploy/compose/coolify.uat.yaml`, from the frozen branch being deployed |
| Database | `auro-dae-postgres`: `keycloak` and `auro` | `auro-uat-postgres` on the VM: `auro` only, with no backups (ADR-010) |
| Sign-in | Keycloak, with a client secret | The demo tenant's Auro console app, with a federated credential that trusts the `auro-uat-console` identity |
| Models | None yet | `auro-uat-openai` in Canada East: `gpt-4.1-mini` and `gpt-4o`, Standard, reached by the `auro-uat-gateway` identity |
| Evidence | The `evidence-packs` volume (AURO-64) | The same |
| Secrets | Coolify secret variables, copied to Vaultwarden | The same, holding only the two database URLs |

The two identities are user-assigned, because Entra accepts only a user-assigned identity as an app's federated credential. Both are assigned to the VM. The console identity has no Azure role, and only the gateway identity has Cognitive Services OpenAI User on the account.

Sign-in on UAT:

1. `/auth/login` sends the browser to the demo tenant's authorize endpoint, exactly as today.
2. At `/auth/callback`, the registry asks the VM's metadata service for a token for `api://AzureADTokenExchange`, as the console identity.
3. The registry exchanges the code with that token as `client_assertion`, and sends no secret. Entra checks the token against the app's federated credential and returns the ID token.
4. Verification, claim mapping and the session are AURO-71's, unchanged.

Steps 2 and 3 are the assertion ticket's code. This change gives that code the console identity, the app's federated credential and the values it reads.

## Interfaces

There's no TypeSpec or `.proto` change. This change touches the deploy workflow's inputs and variables, one new CI job, and the Coolify values.

### What UAT takes from the assertion ticket

UAT's registry runs with `AURO_ISSUERS_FILE=/etc/auro/issuers.entra.yaml`, the issuer file that ticket adds to the image. That file reads `ENTRA_TENANT_ID`, `ENTRA_CONSOLE_CLIENT_ID` and `AURO_CONSOLE_IDENTITY_CLIENT_ID` from the env, and maps the console app's `roles` claim to groups, because the app sends no groups claim. If that ticket's plan changes any of these names, this plan follows by plan PR.

### Deploy workflow

```diff
       environment:
         description: Environment to deploy to. Its GitHub environment holds the Coolify values
         type: choice
         options:
           - dae
+          - uat
         default: dae
```

`KEYCLOAK_PUBLIC_URL` becomes `ISSUER_URL` in both the values check and the verify step, which passes it to `deploy-verify.sh` whole. `deploy-meta.sh` already refuses anything but a frozen branch for `uat`. The build is unchanged: nine images with AURO-7's `auro-agentgateway`, and UAT pulls seven, because it runs no Keycloak and, until AURO-8, no gateway.

| GitHub environment | Variables | Secret | Protection |
|---|---|---|---|
| `dae` | `COOLIFY_WEBHOOK_URL`, `AURO_PUBLIC_URL`, and `ISSUER_URL` set to `https://auro-dae-auth.typeb-lab.online/realms/auro`, replacing `KEYCLOAK_PUBLIC_URL` | `COOLIFY_API_TOKEN` | As today |
| `uat` (new) | `COOLIFY_WEBHOOK_URL`, `AURO_PUBLIC_URL`, and `ISSUER_URL` set to `https://login.microsoftonline.com/<tenant>/v2.0` | `COOLIFY_API_TOKEN` | Deployment branches `release-*` and `hotfix-*` only, and the tech lead as required reviewer |

### CI

CI doesn't run `make check`. Each job runs its own target behind a path filter (`.github/workflows/ci.yml:44-87`, `:181-240`). So `make check-deploy` gets its own job, with the language jobs' pattern:

```diff
     outputs:
       ...
       tooling: ${{ steps.filter.outputs.tooling }}
+      deploy: ${{ steps.filter.outputs.deploy }}
 ...
             tooling:
               - '.github/**'
               ...
+            deploy:
+              - 'deploy/**'
 ...
+  deploy:
+    name: deploy
+    needs: [changes]
+    if: needs.changes.outputs.deploy == 'true' || needs.changes.outputs.tooling == 'true'
+    runs-on: [self-hosted, Linux]
+    steps:
+      - checkout and mise, pinned as in the other jobs
+      - name: Docker is available
+        run: docker info
+      - name: make check-deploy
+        run: make check-deploy
```

The script and `make/deploy.mk` sit under `scripts/**` and `make/**`, which are tooling, so changing them runs every job, this one included. `CONTRIBUTING.md`'s Checks table gains a `deploy` row, and the `ci-gates` spec gains the job.

### Coolify values for UAT

`deploy/compose/coolify.uat.env.example`. Every placeholder is fictional:

```bash
# The moving tag each UAT deploy re-points. Pin a version tag only to roll back.
IMAGE_TAG=uat

AURO_PUBLIC_URL=https://change-me-uat-console.example

# Entra. None is secret, but each is the demo tenant's, so they live in Coolify and
# never in the repo. The last is tofu's console_identity_client_id output.
ENTRA_TENANT_ID=00000000-0000-4000-8000-0000000000e1
ENTRA_CONSOLE_CLIENT_ID=00000000-0000-4000-8000-0000000000e2
AURO_CONSOLE_IDENTITY_CLIENT_ID=00000000-0000-4000-8000-0000000000e3

# SECRET
AURO_MIGRATE_DATABASE_URL=postgres://auro_migrate_login:change-me-migrate@change-me-postgres-host:5432/auro?sslmode=disable
# SECRET
DATABASE_URL=postgres://auro_registry_login:change-me-registry@change-me-postgres-host:5432/auro?sslmode=disable
```

`coolify.uat.yaml` is `coolify.yaml` without `keycloak`, with the registry's sign-in block replaced by `AURO_ISSUERS_FILE: /etc/auro/issuers.entra.yaml` and the three `ENTRA_`/`AURO_CONSOLE_` values, each as `${VAR:?message}`. It also leaves out AURO-7's `agentgateway` until AURO-8. On DAE, placeholder credentials keep the gateway from reaching a provider until AURO-8 adds its caller check. UAT has no such placeholder, because the VM's managed identity is live from the first start, so an unchecked gateway there would call Canada East for anything that reaches it. Thahsan's call on #132, 10 and 11 Nov 2026.

Once AURO-8's caller check is in, AURO-114 (plan #239) makes the gateway's MCP listener public on UAT as `https://auro-northwind-gateway.typeb-lab.online/mcp`, through Coolify's proxy to `agentgateway`'s port 4002, with `/mcp` kept on the request. Only `/mcp` is routed: the name's root, `/healthz` and port 4000 stay unpublished. If Coolify strips the path or can't route it to a second port, AURO-114 uses a fourth name, `auro-northwind-mcp.typeb-lab.online`, instead, which goes to port 4002 whole. The walkthrough checks it on Thu 26 Nov with an MCP `initialize` to `/mcp` and no token, which the gateway itself refuses with 401. Thahsan's S1 on #239, AURO-114's `proposal.md`, 13 Nov 2026.

The deploy-flow requirement drops "only" from its list of `coolify.yaml`'s services, because services join both files as their tickets land. AURO-67's locked test already checks only the services the requirement names, and refuses no others (`tests/acceptance/auro-67-data-model/deploy_flow_test.go:193-195`). AURO-7 archives before this change and modifies the same two requirements, so this delta carries its text: `agentgateway` in that list, the missing-gateway-value scenario, and the rollback sentence and scenario. AURO-7's locked tests cover the missing gateway value, and refuse no other service either (`tests/acceptance/auro-7-llm-routes/deploy_flow_test.go`). AURO-18 also archived first, so the delta carries its Authorizer sentence and two scenarios too, without its "only".

`scripts/check-coolify-files.sh` compares `docker compose config --format json` of the two files using `jq`. Both calls get the same values: `--env-file deploy/compose/coolify.env.example --env-file deploy/compose/coolify.uat.env.example`, UAT's last, so it wins where both set a value. `IMAGE_TAG` is then `uat` on both sides, every shared image resolves to the same tag, and the allow-list needs no tag. A tag pinned in one file still differs, which is drift. Each file's own example is still checked alone by the "every value is documented" scenario. `--no-interpolate` wouldn't help, because each `${VAR:?message}` message differs between the files. The script allows only the differences the deploy-flow spec lists. One rule is temporary: until AURO-8, `agentgateway` may be in `coolify.yaml` alone, and the check refuses it in `coolify.uat.yaml`, whether or not `coolify.yaml` has it. So CI, not a person, keeps the gateway off UAT. AURO-122 puts the gateway in both files and drops the rule, once AURO-8's caller check is in. Its Azure credentials then differ, because DAE uses a client secret and UAT a managed identity (ADR-020), so AURO-122 adds those variables to the allow-list in its own plan.

### OpenTofu

`deploy/tofu/uat/` holds `versions.tf`, `variables.tf`, `main.tf`, `outputs.tf`, `uat.tfvars.example` and `.terraform.lock.hcl`. A person runs it from a laptop after `az login`. CI only formats and validates it.

| Kind | Name or value |
|---|---|
| Backend | `azurerm`, in a storage account made once by hand, with shared key access off and `use_azuread_auth = true` |
| Variables | `ssh_sources` (CIDRs for port 22: the Coolify host and named admins), `ssh_public_keys`, `vm_size` (default `Standard_D4s_v5`), `model_capacity` (thousands of tokens per minute for each deployment), `name_prefix` (default `auro-uat`). The subscription comes from `ARM_SUBSCRIPTION_ID`, never a file |
| Resources | A resource group in `canadacentral`. A virtual network, subnet and network security group: 80 and 443 from anywhere, 22 from `ssh_sources`. A static public IP. An Ubuntu 24.04 LTS VM with SSH keys only and a 128 GB Premium SSD. Two user-assigned identities, both on the VM. An Azure OpenAI account in `canadaeast`, S0, with local auth off and a custom subdomain. Two deployments, `gpt-4.1-mini` 2025-04-14 and `gpt-4o` 2024-11-20, SKU `Standard`. One role assignment |
| Outputs | `public_ip`, `console_identity_client_id`, `console_identity_principal_id`, `gateway_identity_client_id`, `openai_endpoint` |

`azurerm_cognitive_account` doesn't write the account's keys to state. At the pinned 5.11.0, the provider lists them only when local auth is on (`hashicorp/terraform-provider-azurerm` at [v5.11.0](https://github.com/hashicorp/terraform-provider-azurerm/blob/v5.11.0/internal/services/cognitive/resources/cognitive_account/r_flatten.go#L85-L98), `internal/services/cognitive/resources/cognitive_account/r_flatten.go:85-98`), and `main.tf` turns it off, so the account stays on `azurerm`, not `azapi_resource`. AURO-123 still checks the state for keys after its apply, which also catches a provider upgrade that starts reading them.

### The reset

`scripts/uat-reset.sh <ssh-host> <postgres-container> <compose-project>` runs from a laptop, on a checkout of the frozen branch UAT runs, as a person with SSH to the VM. It sends every SQL over SSH on standard input, so no value is on a command line.

1. Reads `auro.environment` from the server's `postgres` database, and stops unless it's `uat`. AURO-123 sets that marker once, on a database the reset never drops, so a reset that stops halfway can still run again.
2. Asks the person to type `uat`.
3. Reads `AURO_SEED_ISSUER` and AURO-76's `AURO_SEED_MICROSOFT_TENANT`, `AURO_SEED_MICROSOFT_PEOPLE` and `AURO_SEED_MICROSOFT_LABELS` from a file outside the repo (`~/.config/auro/uat-seed.env`, mode 600), and refuses if the file is readable by others.
4. Stops the compose project's containers. Postgres is a separate resource, so it keeps running.
5. Runs `DROP DATABASE auro WITH (FORCE)` when the database exists, and `CREATE DATABASE auro`, then pipes `internal/db/bootstrap.sql`. The logins survive, because roles belong to the server.
6. Starts `migrate` and waits for it to exit 0, then starts the rest and waits until each is healthy.
7. Runs the seed as `docs/DEPLOYMENT.md` step 10 does: the session `SET`s, `SET ROLE auro_migrate`, `BEGIN`, `seed.sql`, `COMMIT`.
8. Prints the row count of each table the seed writes.

Remote commands go through `UAT_SSH`, which defaults to `ssh -T <ssh-host>`, so tests can replace it. Once `auro apply` exists, the walkthrough applies Northwind's pack after the reset. The reset doesn't apply it, because the Authorizer's ticket decides how.

## Data changes

No schema change and no migration. On UAT only:

| Change | Rollback |
|---|---|
| `auro.environment = 'uat'` on the server's `postgres` database, set once by AURO-123. It's the reset's guard, and the reset never drops that database | It goes with the server |
| The seed under `auro.seed_issuer` set to the demo tenant's issuer, so the seed's group mappings name Entra and the role values map to the seed's groups. The seed's Keycloak subjects become identities under Entra that no account has, which is harmless | Reset |
| AURO-76's three `auro.seed_microsoft_*` settings, giving each Northwind person their demo tenant object ID. `AURO_SEED_MICROSOFT_PEOPLE` names `maya.chen`, `jordan.blake` and `priya.nair` | Reset |
| The reset drops UAT's `auro` database. It's planned here, so it isn't a stop-and-amend item | The reset rebuilds it. UAT holds no record worth keeping (ADR-010: no recovery) |

DAE's database isn't touched. DAE's only change is its `ISSUER_URL` GitHub variable.

## Test strategy

**Locked tests** (`/tests-from-plan`, in Go under `tests/acceptance/auro-62-demo-environment/`):

- **Compose files and the drift check**, as AURO-67's `deploy_flow_test.go` runs `docker compose config`, with one temp copy of `coolify.uat.yaml` for each kind of drift. The drift tests give both config calls both env examples, as the script does. The `agentgateway` allow-list entry needs no test of its own: "only the identity provider differs" runs the check on the repository's two files, which fail without the entry once AURO-7 is on `develop`, and "a service on DAE only" still refuses a missing `connect`. The refusal, "the gateway on UAT before AURO-8", is the one drift scenario no locked test covers. Task 4.2 runs it by hand on a temp copy until the reviewer locks a test for it with `/tests-from-plan`, once AURO-112 (#180) lets that add tests to a locked change.
- **The deploy inputs**, by reading `deploy.yml` as YAML.
- **The reset's guard and prompt**, with `UAT_SSH` replaced by a stub that runs `psql` against a test database and records any `docker` call. A server whose `postgres` database lacks the marker, or a wrong answer at the prompt, must leave the database unchanged and record no call. With the marker set and no `auro` database, as after a reset that stopped halfway, the guard must pass.

The assertion ticket's locked tests cover the issuer file, the exchange, the metadata request and the proxy rule.

**The implementer's unit tests:** none. This change adds shell, compose and tofu, which the locked tests and `make check-deploy` cover.

**`make check-deploy`**, part of `make check` and run in CI by the `deploy` job: `check-coolify-files.sh`, `tofu fmt -check -recursive deploy/tofu`, `tofu validate` after `tofu init -backend=false`, and `trivy config deploy/tofu`.

**A human walkthrough**, in `demo/northwind/WALKTHROUGH.md`: everything in the `demo-environment` spec that needs Azure or Entra. That's the from-VM model and federated-credential checks, the Entra sign-in, the refusal and sign-out, Priya's read-only scene 5, the Graph credential check and the full reset. It also holds the dated checks that can only run after the final PR, which `tasks.md`'s Moved to AURO-123 schedules: identity before the freeze, the public addresses on Thu 26 Nov, and the acceptance run on Fri 27 Nov, with the one-person query after both runs. The hook's latency is AURO-77's (`deviations.md`). The spec scenarios that need the Auro UAT subscription are marked "(walkthrough)". The code that makes them true lands here, and AURO-123 runs them from the walkthrough once it stands UAT up. The rest are locked.

## Non-functional requirements

- **Performance.** A UAT sign-in gains one metadata call on the VM's link-local address, which the assertion ticket bounds. Laptops and DAE are unchanged. AURO-77 measures the hook's end-to-end latency on UAT (ADR-023, `deviations.md`).
- **Security.** The console app holds no secret or certificate, and its one federated credential trusts only the console identity. The OpenAI account accepts no key, and only the gateway identity has a role on it. The console app requires assignment. Port 22 is open only to `ssh_sources`, and Coolify's proxy serves TLS. The `uat` GitHub environment takes only frozen branches, with the tech lead's approval. The tofu state is reachable only with Entra. One gap is accepted for the demo: any container on the VM can reach the metadata service and get a token for either identity (see Risks).
- **Accessibility.** N/A. Nothing in the console changes.
- **Privacy.** Northwind's fictional data only. The demo tenant's accounts are test accounts. Its tenant ID and object IDs live in Coolify, the `uat` GitHub environment, Azure and one file on the operator's laptop, never in the repo. The decision log still holds metadata only (ADR-022). Model calls go only to Standard deployments in Canada East (ADR-020), with Northwind prompts.

## Rollout and rollback

Target dates. Thahsan confirmed Wed 18 Nov's frozen branch on 10 Nov 2026.

**Amended 16 Nov 2026.** The demo tenant and the Auro UAT subscription (AURO-78) still aren't there, and AURO-28, AURO-122 and AURO-114 need UAT's files on `develop`. So this change lands with its code now, and the ticket closes when #255 merges. AURO-123 stands UAT up, then runs the dated checks and the acceptance run (`tasks.md`, Moved to AURO-123). The frozen branch moves with the subscription, so the table counts AURO-123's days from the first working day the subscription exists. Until then, the test tenant stands in for rehearsing the tenant steps, on a laptop only, and its values never go in `uat-seed.env` (Thahsan, 15 and 16 Nov 2026).

| By | What |
|---|---|
| Fri 13 Nov | Groups 4, 5 and 6 merged into the feature branch |
| After #291 | The archive, then the final PR into `develop` (#255), without UAT. AURO-62 closes when it merges |
| Thu 19 Nov | The demo tenant and the Auro UAT subscription, to keep this plan. Mon 23 Nov at the latest (Risks) |
| Day 1 with the subscription | AURO-123: confirm the subscription is in the demo tenant, apply, run the Azure checks, set up the console app in Entra, and add the VM to Coolify with `auro-uat-postgres` |
| Day 2 | AURO-123: once AURO-118's seed, or AURO-76's, is on `develop`, Thahsan cuts the frozen branch, then UAT's first deploy, its seed and first reset, and the sign-in checks. The code flow with a federated credential first runs here |
| Day 3 | AURO-122 and AURO-124 on the tenant and UAT |
| Before Thu 26 Nov | ADR-003's identity check on UAT (AURO-123) |
| Thu 26 Nov | Code freeze. The Teams app is uploaded, and the Azure Bot's endpoint moves to UAT (AURO-123) |
| Fri 27 Nov | First rehearsal, which is the acceptance run: the demo twice, with a reset between (AURO-123) |
| Tue 1 Dec | The demo |

Rollback:

- **A UAT deploy.** Pin `IMAGE_TAG` to the previous version tag and redeploy, as on DAE.
- **UAT's data.** Run the reset.
- **Azure.** `tofu destroy`, and delete the console app's federated credential and UAT redirect URI by hand. UAT is disposable until the demo. Whether it stays afterwards is the tech lead's call.
- **DAE.** Set `ISSUER_URL` on the `dae` environment before the first DAE deploy that carries this change, and delete `KEYCLOAK_PUBLIC_URL` afterwards. If the variable is missing, the deploy fails at its values check, before anything is built.
- **The hook's DNS.** Point `hook.<domain>` back at DAE.

## Observability

- `deploy-verify.sh` checks each UAT deploy's version and issuer.
- The registry logs the assertion ticket's `identity.assertion_failed` beside AURO-71's sign-in reasons, and Coolify shows each container's logs.
- In Azure, the OpenAI account's metrics show calls, 401s and 429s. Entra's sign-in logs show the console app's federated credential use, and refusals such as AADSTS70021 (credential mismatch) and AADSTS50105 (no assignment).

**If this is wrong, and how we would know.** Within an hour: AURO-123's checks from the VM fail, a UAT deploy fails its verify step, or a sign-in shows the failure page with `identity.assertion_failed` in the log. Within the week: a rehearsal check fails, and the walkthrough names the scene.

## Risks

- **High: Canada East quota.** Standard capacity for both models may be refused or slow to grant. Thahsan is requesting it from 10 Nov, so it's off AURO-123's critical path. If it's refused, Scene 3 has no Canadian model, and it's raised with the tech lead the same day. There's no fallback to Global or Data Zone (ADR-020).
- **High: the demo tenant and the Auro UAT subscription are late (AURO-78).** AURO-123 needs two working days from the day the subscription exists, and AURO-122 and AURO-124 a third (Rollout). The tenant by Thu 19 Nov keeps this plan. If it isn't there that day, Kasun raises it with Thahsan, and the owners of AURO-122 and AURO-124 hear that their UAT days move. Mon 23 Nov is the last day that still leaves a rehearsal on Fri 27 Nov. If it isn't there then, Thahsan decides that day whether the acceptance run moves, and the team hears the same day (Thahsan, 15 Nov 2026).
- **High: the people's seed is late (AURO-118).** UAT's sign-in finds the seeded people only once AURO-118's seed, or AURO-76's, is on `develop` and in the frozen branch. Without it, a sign-in makes a new observed person, and the walkthrough's sign-in steps 11, 12 and 15 fail on the missing seed rather than on a real fault. So the frozen branch waits for it (Rollout, day 2). AURO-118 holds until Wed 18 Nov, and Mon 23 Nov is the latest date for AURO-123 to chase it. This replaces the risk that the assertion ticket was late, which ended when AURO-119 reached `develop` in #268.
- **High: the acceptance run depends on every scene.** It needs the Authorizer, the hook, the gateway, Connect, the Teams bot, approvals, the console and a frozen branch. When one is late, the run moves and that ticket's owner hears, and AURO-123's scope stays the same. The run has been AURO-123's since 16 Nov. The walkthrough lists each scene's ticket.
- **Medium: the code flow with a federated credential first runs on UAT.** Microsoft documents this credential for client credentials, and for App Service's own sign-in. AURO-123's client credentials check proves the trust from the VM. The code flow is first exercised at UAT's first deploy, on AURO-123's day 2 (Rollout). That's about a week before the freeze if the subscription comes by Thu 19 Nov, and two days before it if it comes on Mon 23 Nov (the AURO-78 risk).
- **Medium: containers reaching the metadata service.** Docker's bridge network normally routes `169.254.169.254` through the host. AURO-123 checks it from a container on the VM before any code depends on it.
- **Medium: any container on the VM can get either identity's token.** Accepted for the demo, and recorded for AURO-4. Prod runs on AKS with workload identity per pod (ADR-010).
- **Low: the identity and the app in different tenants.** Entra only accepts a managed identity as an app's federated credential when both are in the same tenant. AURO-78 makes the demo tenant and the Auro UAT subscription, and AURO-123 checks the subscription is in that tenant on its first day. If it's wrong, the fallbacks are moving the subscription into the demo tenant, or a certificate on the console app, which ADR-013 doesn't allow and would need an ADR change.
- **Medium: the hook's certificate after the DNS move.** Coolify's proxy can only get a certificate for `hook.<domain>` once DNS points at the VM, so the hook may fail TLS for a few minutes, and Copilot Studio falls back to Allow. The move is made early on 26 Nov and checked straight away.
- **Medium: Connect re-reads the tenant after a reset.** A reset clears Connect's cursors, so the first run's Copilot activity may come back as new observations in the second run. AURO-76's cursor decides this, and the walkthrough's checks allow for it.
- **Medium: Coolify reads the compose file from the resource's branch.** Each new frozen branch means re-pointing the `auro-uat` resource. It's a runbook step.
- **Low: post-logout redirects.** Entra may require the console's origin as a registered redirect URI for `post_logout_redirect_uri`. If so, it's added by hand and recorded in `deploy/entra/README.md`.
- **Low: the drift check stops other tickets.** A ticket that adds a service to `coolify.yaml` must also add it to `coolify.uat.yaml`, except `agentgateway` until AURO-8. That's intended, and the tech lead hears about it before the final PR.
- **Low: CI time.** `tofu validate` downloads providers. The runners' plugin cache keeps that to the first run.

## Stop and amend, specific to this plan

- Any client secret or certificate on the console app, even for a day.
- Any API key on the OpenAI account, or any Global or Data Zone deployment.
- Any edit to `demo/northwind/seed.sql`, a migration or a grant.
- Any change to `internal/identity`, `internal/azurevm`, `cmd/registry` or the issuer files, which are the assertion ticket's.
- Any Go, Python or JavaScript dependency, including the Azure SDK.
- A UAT deploy from anything but a frozen branch, or by anything but `deploy.yml`.
- Langfuse or the OTel collector on UAT.
- `agentgateway` in `coolify.uat.yaml`. AURO-122 adds it, once AURO-8's caller check is in.
- Building any part of a scene's own behaviour.

## I'm not sure about

Items 1 to 8 are Kasun's open questions from his brief on 9 Nov 2026, for Thahsan. Kasun answered four that day: the tier is T2, the federated assertion is built (now in the assertion ticket), the Azure side is OpenTofu, and "twice in a row" means a reset between runs. Items 9 to 11 came from the pre-review the same day. Thahsan answered all eleven on 10 Nov, and added that the Azure subscription is in the demo tenant (Risks). The sections above follow the answers. Item 4 is still open.

1. **The demo script.** Where is it, and does AURO-62 cover only the environment or also every scene? **Answered:** the environment only, as the non-goals say. Thahsan sends the script for task 6.1.
2. **The VM.** Does it exist, who has subscription access, and is it in Coolify? **Answered:** there's no VM, so group 1 creates it from OpenTofu. Thahsan gives Kasun access to the subscription.
3. **The release branch.** When is the first frozen branch cut? **Answered:** Wed 18 Nov, as planned. Since 16 Nov, it moves with the Auro UAT subscription, and has no date yet (Rollout).
4. **Domains.** Which domains does UAT use for the console and `hook.<domain>`, and who manages DNS? **Open:** not decided yet. Thahsan says before task 4.4's runbook needs them.
5. **Canada East models.** Who grants the subscription access and the quota? **Answered:** Thahsan requests the quota now, so it's off group 1's critical path.
6. **Seeding Entra people.** When does AURO-76's seed reach `develop`? **Answered:** early, under its own ticket, by about Wed 18 Nov, rather than with AURO-76's final PR. Thahsan raises it with Piyal, and Mon 23 Nov stays the latest date to chase it (proposal, Other plans).
7. **Which services UAT runs.** Do Langfuse and the OTel collector run on UAT? **Answered:** no, unless the demo script shows traces.
8. **Model Y's region.** The seed puts Model Y in `canadacentral` (`seed.sql:81`), but ADR-010 and ADR-020 put models in Canada East. **Answered:** AURO-63 fixes it before the freeze, and AURO-62 stays out of `seed.sql`.
9. **Acceptance after the archive.** The two runs and the public addresses can only be proven on Thu 26 and Fri 27 Nov, after the final PR. **Answered:** the three dated requirements and the "after both runs" scenario left the `demo-environment` spec. They're walkthrough checks (task 6.1) and Workflow follow-up items, and the ticket closes on the acceptance run. Since 16 Nov, the ticket closes when #255 merges, and the acceptance run, with the dated checks before it, is AURO-123's (Thahsan, on #291).
10. **Foundations first.** Should groups 2 and 3 land on `develop` first, because B-002 (AURO-8) builds on the issuer file and `Check`? **Answered:** yes, under their own T2 ticket and plan, with the `console-login` delta and their locked tests. That ticket is on `develop` before the frozen branch on Wed 18 Nov, and AURO-62 depends on it (proposal, Other plans). The premise was wrong: AURO-8 reads neither the issuer file nor `Check`, because the gateway checks tokens itself (Thahsan, 14 Nov 2026). The ticket is AURO-119, on `develop` since #268.
11. **The demo tenant's accounts.** Does the demo need an auditor account for Priya Nair? **Answered:** yes. A third assigned user with the `auditor` role (task 1.7), a `priya.nair` entry in `AURO_SEED_MICROSOFT_PEOPLE` (Data changes), and a walkthrough check that Priya sees scene 5 without Approve and Deny (task 6.1).
