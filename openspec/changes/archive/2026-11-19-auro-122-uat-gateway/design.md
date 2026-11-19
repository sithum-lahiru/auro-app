# Design: AURO-122 the gateway on the demo tenant and UAT

## Context

proposal.md says why. What this builds on:

- **AURO-8** (`openspec/changes/archive/2026-11-16-auro-8-gateway-jwt/`). Decision 4 gives the claim maps: Keycloak's `azp`, `sub`, `sid`, and Entra's `azp`, `oid`, `scp`. Decision 14 gives the Entra apps, which `deploy/entra/README.md` records with the order to make them in. Tasks 4.1 to 4.3 and 6.1 to 6.3, quoted in its `tasks.md`, are this change's groups 1, 3 and 5. Its two moved requirements stand at `78bdf7c`. `specs/` copies them unchanged, and adds one scenario to the second, "UAT's gateway holds no secret".
- **AURO-107** (merged, #368). It registers ExtMcp on the Authorizer. Before it, `develop`'s Authorizer served only its own service and `extAuthz`, so every MCP call failed closed.
- **AURO-114** (merged 19 Nov, #373). Its decision 6 puts the MCP route on UAT at `/mcp` on the gateway's name, through Coolify's proxy, with the path kept. Its group 2 is this change's groups 2, 3 and 5 (task 0.2).
- **AURO-62** (`openspec/changes/archive/2026-11-16-auro-62-demo-environment/`). `coolify.uat.yaml` is `coolify.yaml` without Keycloak, and `scripts/check-coolify-files.sh` holds the two files to that. `deploy/tofu/uat` already made `auro-uat-gateway`, a user-assigned identity on the VM with only Cognitive Services OpenAI User on the Canada East account. Its client ID is `tofu output -raw gateway_identity_client_id`.
- **The shipped gateway config.** `config/agentgateway/config.yaml`'s Azure provider has no `auth` block, so the default Azure credential chain reads `AZURE_TENANT_ID`, `AZURE_CLIENT_ID` and `AZURE_CLIENT_SECRET`. The same image runs on DAE and UAT, so UAT differs only in its environment.

## Interfaces

No TypeSpec, `.proto`, Go or Python change. The interfaces are a compose block, two env examples, a drift-check allow-list and two reset values.

### UAT's gateway

`deploy/compose/coolify.uat.yaml` gains `coolify.yaml`'s `agentgateway` service with the identity provider swapped. Every name stays DAE's, so the drift check sees only what decision 2 allows.

```diff
+  # The gateway (AURO-7, AURO-8, AURO-114). It checks the demo tenant's tokens,
+  # and reaches Azure OpenAI as the VM's auro-uat-gateway identity, with no secret.
+  # Port 4002, the MCP listener, is reached through Coolify's proxy at /mcp on
+  # the gateway's name. Port 4000 has no domain.
+  agentgateway:
+    image: registry.typeb-lab.online/auro-agentgateway:${IMAGE_TAG:?set to uat, or an immutable tag to roll back}
+    pull_policy: always
+    restart: unless-stopped
+    expose:
+      - "4000"
+      - "4002"
+    environment:
+      AGENTGATEWAY_JWT_ISSUER: https://login.microsoftonline.com/${ENTRA_TENANT_ID:?set to the demo tenant ID}/v2.0
+      AGENTGATEWAY_JWT_AUDIENCE: ${ENTRA_GATEWAY_CLIENT_ID:?set to the Auro gateway app's client ID}
+      AGENTGATEWAY_JWKS_URL: https://login.microsoftonline.com/${ENTRA_TENANT_ID:?set to the demo tenant ID}/discovery/v2.0/keys
+      # Entra's claim map (AURO-8, decision 4).
+      AGENTGATEWAY_AGENT_CLAIM: azp
+      AGENTGATEWAY_PERSON_CLAIM: oid
+      AGENTGATEWAY_DELEGATION_CLAIM: scp
+      # UAT's models are Azure's only (ADR-020). The config reads both keys.
+      OPENAI_API_KEY: ${OPENAI_API_KEY:?set to the placeholder, because UAT calls no OpenAI model}
+      ANTHROPIC_API_KEY: ${ANTHROPIC_API_KEY:?set to the placeholder, because UAT calls no Anthropic model}
+      AZURE_OPENAI_RESOURCE: ${AZURE_OPENAI_RESOURCE:?set to the OpenAI account's name}
+      AZURE_TENANT_ID: ${AZURE_TENANT_ID:?set to the demo tenant ID}
+      # No AZURE_CLIENT_SECRET, so the chain takes the managed identity this names.
+      AZURE_CLIENT_ID: ${AZURE_CLIENT_ID:?set to tofu's gateway_identity_client_id output}
+      SESSION_KEY: ${AGENTGATEWAY_SESSION_KEY:?generate with openssl rand -hex 32}
```

`deploy/compose/coolify.yaml`'s `agentgateway` gains `- "4002"` under `expose`, so the two files agree on ports. `expose` publishes nothing, and on DAE the route is reached on the stack's network, as AURO-114's task 1.4 says.

Task 0.3 decided whether `AZURE_TENANT_ID` stays. It does: the chain takes the managed identity with or without it ("Checked on").

### UAT's env example

`deploy/compose/coolify.uat.env.example` gains, with fictional GUIDs:

```diff
+# The gateway (AURO-122). The audience is the Auro gateway app's client ID in
+# the demo tenant. None is secret, but each is the tenant's, so they live in Coolify.
+ENTRA_GATEWAY_CLIENT_ID=00000000-0000-4000-8000-0000000000e4
+# The OpenAI account's name, <name_prefix>-openai in deploy/tofu/uat.
+AZURE_OPENAI_RESOURCE=change-me-uat-openai
+# The demo tenant again, and tofu's gateway_identity_client_id output.
+AZURE_TENANT_ID=00000000-0000-4000-8000-0000000000e1
+AZURE_CLIENT_ID=00000000-0000-4000-8000-0000000000e5
+# Placeholders. UAT calls no OpenAI or Anthropic model.
+OPENAI_API_KEY=change-me
+ANTHROPIC_API_KEY=change-me
+# SECRET
+AGENTGATEWAY_SESSION_KEY=change-me-generate-with-openssl-rand-hex-32
```

### The drift check's allow-list

```diff
-# Until AURO-122 gives the gateway the demo tenant's values, DAE runs it and UAT
-# must not, because UAT's managed identity is live from the first start.
-# AURO-122 drops it.
-dae_only_services='["agentgateway"]'
+# On agentgateway, the token check's values: DAE trusts Keycloak and waits for
+# it, UAT trusts Entra (AURO-122).
+gateway_idp_vars='^AGENTGATEWAY_(JWT_[A-Z_]+|JWKS_URL|[A-Z]+_CLAIM)$'
+# DAE's gateway reaches Azure with a service principal's secret. UAT's uses its
+# managed identity, so a secret there is refused, not allowed.
+dae_only_gateway_vars='["AZURE_CLIENT_SECRET"]'
```

`shared()` drops those variables from `agentgateway`, and its `depends_on` when Keycloak is the only entry, as it drops the identity provider's variables from `registry`. Dropping only `depends_on.keycloak` would leave `depends_on: {}` on DAE's side against none on UAT's, which is a difference. A new line refuses any `dae_only_gateway_vars` name on UAT's `agentgateway`.

### The reset's values file

`~/.config/auro/uat-seed.env` takes two more lines, both or neither:

```diff
 AURO_SEED_ISSUER=https://login.microsoftonline.com/<tenant>/v2.0
 AURO_SEED_MICROSOFT_TENANT=<tenant>
 AURO_SEED_MICROSOFT_PEOPLE=<as AURO-76's seed reads it>
 AURO_SEED_MICROSOFT_LABELS=<as AURO-76's seed reads it>
+AURO_SEED_INTAKE_AGENT_CLIENT_ID=<the Northwind intake agent app's client ID>
+AURO_SEED_APPLICANT_HELPER_CLIENT_ID=<the Applicant helper's connector app's client ID>
```

The reset sends `SET auro.seed_intake_agent_client_id` and `SET auro.seed_applicant_helper_client_id` over standard input with the other four, before the seed. The seed has read both since AURO-8's task 4.4.

## Decisions

### 1. UAT's gateway block is DAE's with the identity provider swapped

The issuer and key set are built from `ENTRA_TENANT_ID`, the value the registry already holds, so UAT has one tenant value for sign-in and the gateway. The audience is a new value, `ENTRA_GATEWAY_CLIENT_ID`, named like `ENTRA_CONSOLE_CLIENT_ID`. Entra's v2.0 tokens carry the app's client ID as `aud`, not its `api://` URI (`deploy/entra/README.md`).

The Azure values keep DAE's names. `AZURE_TENANT_ID` is the demo tenant's ID a second time, rather than `${ENTRA_TENANT_ID}`, because the drift check reads both files with both env examples, and a different source would be a difference to allow. There's no `depends_on`: DAE's gateway waits for Keycloak because it fetches the key set at start, and Entra's is always up.

OpenAI and Anthropic get placeholders, because the shipped config reads both keys and won't start without them. No UAT beat calls a model through Auro.

### 2. The drift check allows the gateway's identity values, and refuses a secret on UAT

The allow-list grows by what decision 1 makes differ, and no more. `AZURE_CLIENT_SECRET` is directional: DAE has it, and UAT having it fails the check. A secret on UAT would make the chain sign in as a service principal instead of the identity, and nothing else would notice. That keeps the point of AURO-62's rule, "UAT's managed identity is live from the first start", once the gateway is there.

OpenSpec 1.16.0 refuses a `MODIFIED` block that drops or replaces a scenario (checked on 18 Nov in a scratch project: "archive refuses to drop them"). So "the gateway on UAT before AURO-122" keeps its name, and checks the secret rule instead, as AURO-8's deviation did for "The models are listed". It had no locked test (AURO-62's #255 review), so no lock changes.

### 3. The reset's two values are optional, as a pair

Without them, the reset seeds with the seed's subjects, `intake-agent` and `applicant-helper`. It says so when it reads the values file, at step 3, before anything changes: one line naming both settings and `unknown_principal`, because their Entra tokens will be refused as that. A refusal would be safer, but AURO-62's locked "a reset that stopped halfway" and "no tenant value in sight" write a values file with only four settings and run past step 3 (`tests/acceptance/auro-62-demo-environment/reset_test.go:56`, `:105`), so they'd fail.

With only one of the two, it refuses and changes nothing, because one agent seeded right and one wrong is harder to see than neither. It also refuses a value that isn't a lower-case GUID, which catches a quoted one, as the issuer's `https://` check does (`scripts/uat-reset.sh:103`). Entra's `azp` is lower case and the seed's subject has to match it exactly, so an upper-case GUID is refused rather than lowercased, which would hide a value copied from the wrong place. The two client IDs are GUIDs, so the reset's existing mask covers any error that quotes one.

### 4. `/mcp` is a domain entry with the path kept

AURO-114's decision 6, unchanged: `https://auro-northwind-gateway.typeb-lab.online:4002/mcp` on `agentgateway`, with `auro-uat`'s "Path prefixes" set to "Keep paths as-is". That setting is the resource's, but the console's and the bot's entries have no path, so they're unaffected. Task 2.1 checks it on a throwaway first, and task 5.3 checks the console still signs in after. Port 4000 gets no domain.

### 5. The walkthrough credentials are short, and the fallback's is tried once

The intake agent's day-long secret and the connector app's day-long secret and `http://localhost` redirect exist only for a walkthrough (AURO-8's decision 14). Group 1 makes them on a laptop, then deletes them. Group 5 makes the connector app's again for UAT, then deletes them.

Two credentials last. The connector app's secret lives in Copilot Studio's connection and in Vaultwarden (task 5.6), expiring within a month after the demo. And if the gate on Mon 23 Nov switches the demo to the intake agent (Thahsan, 17 Nov), that agent calls through UAT on demo day, so it needs a credential that lasts to Tue 1 Dec. Task 1.6 makes it on Thu 19 Nov, after group 1's walk and before `-Tenant` records it: a certificate rather than a secret, as Connect's is (`deploy/entra/README.md`), expiring within a week after the demo, and deleted after. Task 5.2 gets the intake agent's UAT token with it, so the credential the fallback would use has worked on UAT before the gate, and group 5 makes no secret for the intake agent. Running the beats as the intake agent is the fallback's own work, not this change's.

### 6. The final PR comes before the UAT walkthroughs

UAT deploys only frozen branches (ADR-003). `release-0.1.0` was cut from `develop` on 18 Nov, at AURO-117's merge, and has no gateway. Each later release branch is cut from the one before, with the commits it needs cherry-picked from `develop`. So group 5 can't run before the final PR merges, because what `release-0.2.0` cherry-picks is the final PR's squash commit. It also cherry-picks AURO-107's and AURO-114's, because the route needs both (Context), AURO-30's, so the pending beat waits rather than being refused, AURO-132's, so Jordan can approve in the console inbox, AURO-29's, so he can approve on the Teams card, with AURO-123's runbook fixes (#372) before it, which AURO-29's commit needs, and AURO-145's (#369), so the deploy check's output never shows the issuer's tenant. The deploy steps' `env:` headers still show `ISSUER_URL` in the raw log (Workflow follow-up). Task 5.1 lists them in `develop`'s order (amended 19 Nov, from #376). If one reaches `develop` after the cut, it goes to `release-0.2.0` by PR, with a twin PR to `develop`. The final PR archives this change with group 5's scenarios still "(walkthrough)", as AURO-62 did, and lists what runs after. AURO-122 stays open in Plane until 5.7's results are on it, or, if the gate falls back to the intake agent, 5.4's, with the fallback's beats on a ticket of their own.

### 7. AURO-114's walkthrough requirements stay in its spec

"UAT reaches the route at `/mcp` on the gateway's name" and "The Applicant helper calls the case system for the signed-in person" describe the route, and the second holds "a retry with a token", which AURO-30 carries. Moving them would split that requirement. So task 0.2 moves only AURO-114's tasks, and this change walks its two scenarios, "the path" and "the demo's three beats".

### 8. The managed identity is probed before the compose file

Task 0.3 runs the pinned image on the UAT VM with a minimal config: one Azure route to `gpt-4o`, no `jwtAuth` and no `extAuthz`, listening on `127.0.0.1` only, and removed within the hour. The client IDs reach it from a mode-600 env file, never the command line (decision 9). It runs once with `AZURE_TENANT_ID` and `AZURE_CLIENT_ID`, and once with only `AZURE_CLIENT_ID`. The VM holds two user-assigned identities, so whatever the chain picks must be the one `AZURE_CLIENT_ID` names. The console identity has no role on the account, so a wrong pick gives 401 or 403, not a quiet success.

### 9. IDs stay out of what's kept

The ticket said no tenant, app or secret value goes in the repo, a command line, output or Plane. Taken whole, no step could meet it: the gateway's log names the agent by its client ID, which is AURO-8's design, and Coolify shows that log. So the rule is about what's kept or shared. No tenant, client or object ID goes in the repo, Plane, shell history or a typed command line, or in a file outside Vaultwarden and `~/.config/auro/`. The places they're meant to live are Vaultwarden, Coolify's variables on `auro-uat`, the `uat` GitHub environment and Copilot Studio's connection. Commands read IDs with `read -rs` or from a mode-600 file, and checks print whether a value matches, never the value. That holds for the gateway's log on a laptop too: a check filters `docker logs` to what it needs. Coolify's log is read where it is, and not copied anywhere. Secrets follow the same rule. Task 1.2 changes the compose README's demo-tenant commands to fit, because today they type the IDs into `export`, print `iss`, `aud` and `azp` and whole log lines, and echo Maya's sign-in URL. Task 0.7 changes the ticket to match.

### 10. The connector app is consented for `offline_access`

AURO-114's connection asks for `Gateway.CallForUser offline_access`, so Copilot Studio can refresh Maya's token. If only `Gateway.CallForUser` has admin consent, the tenant's consent policy decides whether Maya's first sign-in in Copilot Studio stops at "Need admin approval". Task 1.1 gives Microsoft Graph's delegated `offline_access` admin consent too, and task 1.3's sign-in asks for both, so group 1 sees the same consent the demo will.

### 11. One call says the gateway is reachable and checking tokens

The deploy's check reads the registry's `/healthz` and the issuer's discovery document, nothing of the gateway's (`scripts/ci/deploy-verify.sh:21-24`). `agentgateway` has no healthcheck, because its image has no shell (`deploy/compose/coolify.yaml:212-213`), so the reset counts it ready once it's running (`scripts/uat-reset.sh:216-226`). A gateway that can't load Entra's keys exits and restarts, which the reset sees and the deploy doesn't. A lost domain entry passes both. So after each UAT release and each reset, once the gateway's domain is set, an MCP `initialize` to the public `/mcp` with no token must answer 401. That one call proves the proxy's route, the listener and the token check. It proves nothing behind the token check. A 401 comes from `jwtAuth`, before `extAuthz` or ExtMcp, so a gateway still holding the Authorizer's old address passes it while every tool list fails closed, which is why "Releasing to UAT" keeps the restart step. And it doesn't prove the managed identity, which only a model call shows, and no beat makes one.

## Checked on

Task 0.3 records its result here, because it can change "a missing UAT gateway value". Tasks 2.1 and 2.2 record theirs before group 3, or stop and amend.

**Task 0.3, the managed identity, 19 Nov 2026.** Run from Thahsan's laptop over ssh on `auro-uat-vm`, with `cr.agentgateway.dev/agentgateway:v1.7.0` at the pinned digest, the image `auro-agentgateway` is built `FROM`. `auro` on the VM has no registry login, and the probe's config replaces the shipped one in either image. The config held one Azure provider as `config/agentgateway/config.yaml` has it, one model on `gpt-4o`, and no `jwtAuth` or `extAuthz`, published on `127.0.0.1` only. The IDs went from `az` over ssh's standard input into a mode-600 file under `~/.config/auro/`, and every line printed had GUIDs masked.

| Identity | `AZURE_TENANT_ID` | Answer |
|---|---|---|
| `auro-uat-gateway` | set | 200, `model` `gpt-4o-2024-11-20` |
| `auro-uat-gateway` | absent | 200, `model` `gpt-4o-2024-11-20` |
| `auro-uat-console` | set | 401 `PermissionDenied` |
| `auro-uat-console` | absent | 401 `PermissionDenied` |

So the chain signs in as the identity `AZURE_CLIENT_ID` names, and `AZURE_TENANT_ID` makes no difference to it. The compose block keeps it, and "a missing UAT gateway value" stands as written. The chain is the Rust SDK's `DefaultAzureCredential`: Azure CLI and azd, which fail in an image with no shell, then workload identity, skipped without a token file, then the managed identity. With `AZURE_CLIENT_SECRET` set, a client-secret credential goes first (checked on a laptop with made-up values), which is decision 2's reason to refuse a secret on UAT. The container, the files and the pulled image were removed the same hour.

**Task 2.1, the path, 19 Nov 2026.** `auro-northwind-gateway.typeb-lab.online` was already a DNS-only record: `dig +short` printed the VM's IP, and a made-up name got Cloudflare's addresses. The throwaway was an Application on `northwind-uat`, built as `auro-uat` is: through the `typeb-lab-coolify` GitHub App with the Docker Compose build pack, from an orphan branch, `AURO-122/mthahzan/PathProbe`, that held only a compose file. That file ran `traefik/whoami:v1.11.0` at its digest on 4002, and the domain entry was `https://auro-northwind-gateway.typeb-lab.online:4002/mcp`. Coolify v4.7.5 keeps the setting under Advanced, Proxy, "Path prefixes", and a new Application starts on "Strip prefixes", as `auro-uat` is today.

| Path prefixes | `/mcp` reaches the service as | `/` |
|---|---|---|
| Strip prefixes | `GET /` | 503 |
| Keep paths as-is | `GET /mcp`, and a `POST /mcp` as `POST /mcp` | 503 |

So `/mcp` routes to a second port with the path kept, and the fallback name isn't needed. Two things differ from what the plan expected. The root gets 503, Coolify's proxy's "Site not available" page, not 404. And adding the domain also added `www.auro-northwind-gateway.typeb-lab.online`, as `auro-uat`'s console entry has `www.auro-northwind`. The real entry in task 5.3 should drop it, because no DNS-only record exists for it. Let's Encrypt issued the name's certificate within a minute, and plain HTTP redirects to HTTPS. The resource, its image on the VM and the branch were deleted the same hour, without Coolify's server-wide Docker cleanup.

**Task 2.2, Copilot Studio's client, 19 Nov 2026.** The throwaway was an Application on `northwind-uat`, made as 2.1's was, from an orphan branch, `AURO-122/piyal/McpProbe`, that held only a compose file. That file ran `cr.agentgateway.dev/agentgateway:v1.7.0` at the pinned digest, with a config of one `mcp` gateway on 4002, `statefulMode: stateless`, one target named `case-system`, and no `jwtAuth`, authorization rule or processor, in front of `registry.typeb-lab.online/auro-case-system:uat`. The domain entry was `https://auro-northwind-gateway.typeb-lab.online` with port 4002 and path `/mcp`, without the `www.` twin, on "Keep paths as-is".

In the demo tenant's Copilot Studio, in the Auro Demo environment, a test agent on the Microsoft Copilot harness took the server through Tools, Add tool, Add, Model Context Protocol (MCP), with Authentication "None". The wizard then asked for a connection, and "Create new connection" made one.

| Where | What it showed |
|---|---|
| The tool's page | Search cases, Update case and Send case file, each with the server's description |
| The Preview tab | It listed `search_cases`, `update_case` and `send_case_file`, called `search_cases`, and summarised A-1042 as an open rent supplement application |
| The gateway's log | `initialize`, `notifications/initialized`, then `tools/list` or `tools/call`, each exchange opened afresh, every answer 200 or 202 |

So Copilot Studio's client works with the stateless listener over Streamable HTTP, and stateful mode isn't needed. Two things to know for task 5.6. The tool's page showed "We couldn't load this tool's contract. Try again." above a tool list that had loaded and worked. And the connection's setting reads "End user account" on that page, where AURO-114's design says "End user credentials". The Application, the test agent, the custom connector the wizard made in Power Apps, its connection and the branch were deleted the same hour, without Coolify's Docker cleanup, and the endpoint was public for about ten minutes.

**`release-0.2.0`'s cherry-picks, 19 Nov 2026.** On a throwaway worktree of `origin/release-0.1.0` (`f9a697b0`), never pushed, the seven commits task 5.1 lists applied with `git cherry-pick -x` in `develop`'s order, each cleanly: `b3d67f58`, `a3f854c3`, `7bc99c95`, `2536edc1`, `4dd113e8`, `d9234388`, `aa30c75e`. The result passed `go build ./...`, and this change's own diff, the feature branch against its merge base with `develop`, applied on top with `git apply --3way --check`. Without `d9234388` first, AURO-29's commit conflicts in both Coolify files and `docs/DEPLOYMENT.md`. AURO-132's commit holds no migration, API, `.proto` or generated file. In an earlier run with only AURO-132's, AURO-107's, AURO-30's and AURO-114's, every file that still differed from `develop` belonged to a commit outside those four, so none of them leans on a commit the list leaves out. AURO-135 (#345) and ADR-008's two lines (#361, #371) stay out, because UAT's beats don't need them.

## Data changes

None. No migration, table or seed change. The reset passes two settings the seed already reads. Rollback: remove the two lines from the values file and reset.

## Test strategy

**Locked,** written by Thahsan with `/tests-from-plan` under ADR-008's exception, in `tests/acceptance/auro-122-uat-gateway/`. CI's locked-tests job runs only the current change's suite (`.github/workflows/ci.yml:481-491`), so each requirement this change adds or modifies is locked whole, unchanged scenarios included, as AURO-62 did for the requirements it modified (`tests/acceptance/auro-62-demo-environment/compose_test.go:16-18`):

| Spec | Scenarios |
|---|---|
| `gateway-auth`, "UAT trusts the demo tenant" | on UAT, a missing gateway app |
| `gateway-auth`, "Each deployment names its issuer's claims" | all three: Keycloak's names, a missing name, Entra's names |
| `gateway-decisions`, "UAT runs the gateway with Entra and its managed identity" | UAT's gateway holds no secret. The other two are walkthroughs |
| `deploy-flow`, "Coolify's compose file fails loudly" | all ten, and the requirement's list of the services each file runs, with `agentgateway` on UAT, refusing no others, as AURO-62's does (`tests/acceptance/auro-62-demo-environment/compose_test.go:162-165`), so a service another ticket adds first, such as AURO-29's `teams-bot`, doesn't fail it. Since AURO-29 archived, the requirement holds its two scenarios too, "the bot's service" and "the bot's values are optional", which task 0.8 locks in new files, leaving the first ten's files as they are |
| `deploy-flow`, "The two Coolify files stay in step" | all six |
| `demo-environment`, "The reset gives the demo its starting state" | all but "a reset", which is a walkthrough |

The reset's harness can't be AURO-62's as it stands. Its stub can't get past `migrate` (`tests/acceptance/auro-62-demo-environment/reset_harness_test.go:33-36`): its fake `docker` lists no containers, so the script stops at `scripts/uat-reset.sh:145-147`, and the seed's SQL goes out later, at `:171`. This change's harness answers `migrate`'s `docker ps`, `docker start` and `docker wait` with one container, and `docker wait` prints `0`, because the script compares its output, not its exit code (`scripts/uat-reset.sh:150-151`). It records the standard input of the seed's `psql`, so "the agents' client IDs" and "without the agents' client IDs" read what the reset sent. With `migrate` faked, the seed then fails on the bootstrap-only database, which the two scenarios don't mind, because they assert only what was sent. The missing-values line prints at step 3, so a stub run sees it before anything changes.

AURO-62's and AURO-8's locked tests must still pass unedited, run by hand in task 4.1. Checked on 18 Nov: none refuses `agentgateway` in `coolify.uat.yaml`, and none asserts the reset's "four settings" wording.

**Walkthroughs,** with results on AURO-122 in Plane, never in the repo:

| Where | Scenarios |
|---|---|
| A laptop, the demo tenant | `gateway-auth`'s five |
| UAT | `gateway-decisions`' two, then AURO-114's "the path" and "the demo's three beats" |

`make check` covers the drift check and shellcheck. `openspec validate auro-122-uat-gateway --strict` passes.

## Non-functional requirements

- **Performance.** N/A. The path is AURO-8's, whose p95 was 1.99 ms on a laptop. On UAT the gateway fetches Entra's key set at start.
- **Security.** `/mcp` is the first public gateway listener. It runs AURO-8's strict `jwtAuth` for the demo tenant, behind Entra's Assignment required, and AURO-25's ExtMcp, which fails closed. Port 4000, admin, stats and readiness stay unpublished. UAT's gateway holds no client secret, and its identity can only call one account's models. The two probes run with no auth, so one listens on `127.0.0.1` only, and the other fronts a stub with fictional tools, and both are deleted the same day.
- **Privacy.** Maya is fictional, and her object ID stays out of the gateway's log, as AURO-8 removes `jwt.oid`. IDs and secrets follow decision 9: never in the repo, Plane, shell history, a typed command line or a file outside Vaultwarden and `~/.config/auro/`, and checks print matches, not values. A call for `model-x` on UAT would send its fictional prompt to OpenAI, which refuses the placeholder key. No beat makes one.
- **Accessibility.** N/A.

## Rollout and rollback

1. **Wed 18 Nov.** Task 0.1's ADR-008 line (done, #361), task 0.6's extension and task 0.2's AURO-114 amendment. Task 0.3's probe and task 2.1's path check, both on UAT's server, which AURO-123's day 1 left running.
2. **Thu 19 Nov.** Group 1 in the demo tenant, with task 1.6's certificate before `-Tenant` opens. Group 3's sub PRs.
3. **By Fri 20 Nov.** Piyal's probe, task 2.2, then his `-CopilotStudio`, then this change's final PR. AURO-107's and AURO-114's final PRs merged on 18 and 19 Nov.
4. **Fri 20 or Sat 21 Nov.** Thahsan cuts `release-0.2.0` from `release-0.1.0`, which AURO-123's day 2 runs on, and cherry-picks the commits task 5.1 lists onto it, in `develop`'s order (ADR-003). It's also AURO-123's task 4.1 branch, so Kasun re-points `auro-uat` at it and sets the gateway's values, and Thahsan runs its deploy.
5. **Sat 21 to Sun 22 Nov.** Group 5, for the gate on Mon 23 Nov.

**Rollback**, in this order:
1. **Just the gateway.** Remove `agentgateway`'s domain entry on `auro-uat` and redeploy, then remove its container on the VM, as `docs/DEPLOYMENT.md`'s "Rolling back" says. Stopping it isn't enough, because a reset starts stopped containers (deviations.md). That leaves the rest of UAT running, because no service depends on it.
2. **The whole release.** Pin `IMAGE_TAG` on `auro-uat` to `release-0.1.0`'s last UAT build, its `:<sha12>`, because `uat` would still pull `release-0.2.0`'s images ("Rolling back"). Re-point the resource's branch at `release-0.1.0`, and redeploy. Coolify's redeploy removes the project's old containers before it starts the file's services, so `agentgateway` and `teams-bot` go with it. Still check both are gone, as the runbook does for a removed service. If AURO-123's task 4.3 has moved the Azure Bot's endpoint to UAT, move it back to DAE, as the runbook's "Moving back" says, or Teams cards stop.
3. **Before the next reset,** remove the two agents' lines from `uat-seed.env`, because `release-0.1.0`'s reset refuses any line but its four (`scripts/uat-reset.sh:90`).

The Entra apps, the fallback's certificate and Copilot Studio's connection can stay, or be deleted after the demo with the tenant.

## Observability

- **After each UAT release and reset,** two checks in `docs/DEPLOYMENT.md` (task 3.5): the public `/mcp` answers 401 without a token (decision 11), and the reset printed no line naming `unknown_principal` (decision 3).
- **The gateway's log line,** in Coolify: `auro.subject` names the agent's client ID, `reason` says whether the token check passed, and no line holds `jwt.sub` or `jwt.oid`.
- **`decisions.decision`** on UAT: actor, person and reason code for each decided call, which "a person on UAT" and the three beats read.
- **The console's decisions screen** (AURO-64), for the beats' rows.

## Risks

- **The chain doesn't pick the identity** → task 0.3 before the compose block. If neither variant works, stop and amend, because a secret on UAT contradicts ADR-020's keyless deployments.
- **Coolify strips `/mcp` or can't reach a second port** → task 2.1, then AURO-114's fallback, `auro-northwind-mcp.typeb-lab.online`, as a stop and amend.
- **Copilot Studio's MCP client needs stateful mode.** Resolved: task 2.2 found it works with the stateless listener (Checked on, 19 Nov).
- **The gateway keeps the Authorizer's old address** for about 10 minutes after the Authorizer is recreated (AURO-8's risks) → "Releasing to UAT" restarts `agentgateway` after any release that recreates the Authorizer. The reset stops and starts both together, so it's unaffected.
- **A reset without the two values** makes every gateway call `unknown_principal` → the reset prints it at step 3, task 5.1 sets them before the first walk, and "Resetting UAT"'s Check line looks for the line on every reset after, the acceptance run's among them.
- **The gate falls back to the intake agent.** Then the intake agent calls through UAT on demo day → task 1.6 makes its certificate on Thu 19 Nov, and task 5.2 tries it on UAT before the gate (decision 5). Running the beats as the intake agent is the fallback's own work.
- **AURO-107 is late.** Resolved: it merged (#368), and `release-0.2.0` carries it (task 5.1).
- **Copilot Studio's data policy blocks the connector** → the environment's admin allows it, in the README step task 5.6 follows.
- **The test pane signs in as the maker.** With "End user credentials", whoever tests signs in to the connection. Piyal isn't assigned to Auro gateway and isn't a seeded person, so Entra or the Authorizer would refuse him → the README has the test pane sign in as Maya, whose account is the team's, never as the maker.
- **`release-0.2.0` is late for the gate** → rollout step 4. Thahsan cuts it as soon as this change's final PR is on `develop`, the last of task 5.1's list to land. A cherry-pick that conflicts on `release-0.1.0` is resolved there, as ADR-003's step 2 says.

## Stop and amend, specific to this plan

- Task 0.3 shows UAT's gateway can't reach Azure without a client secret.
- Task 2.1 shows Coolify can't route `/mcp` to port 4002 with the path kept.
- Task 2.2 fails in stateless mode.
- A walkthrough needs a change to the gateway config, the claim map, the seed or a rule.
- The intake agent's fallback needs more than task 1.6's certificate, such as a credential on the case system or a change to its grants.

## Alternatives considered

- **Hold the final PR until UAT's walks pass.** UAT can't deploy a feature branch (decision 6).
- **Required agent client IDs in the reset.** Breaks AURO-62's locked reset tests (decision 3).
- **A healthcheck on `agentgateway`.** Its image has no shell, and a check on UAT alone would be a drift-check difference. The public 401 covers more in one call (decision 11).
- **Narrow the rule on IDs, or fix the steps, but not both.** Fixing only the steps can't reach the gateway's own log. Narrowing only the rule would leave the README typing IDs into shell history (decision 9).
- **`AZURE_TENANT_ID: ${ENTRA_TENANT_ID}` on UAT.** One less value to set, and one more difference for the drift check to allow (decision 1).
- **Real OpenAI and Anthropic keys on UAT.** Against ADR-020 for UAT, and no beat needs them.
- **Move AURO-114's two walkthrough requirements here.** Splits the requirement that holds AURO-30's retry (decision 7).

## I'm not sure about

From Thahsan, 18 Nov 2026:

- **The managed identity.** Whether the pinned gateway's Azure credential chain picks `auro-uat-gateway` from `AZURE_CLIENT_ID` with no secret, on a VM holding two user-assigned identities, and whether `AZURE_TENANT_ID` must be set or absent. Answered by task 0.3 on 19 Nov: it does, either way ("Checked on").
- **Timing against the gate on Mon 23 Nov.** UAT deploys only frozen branches, and the next one takes its commits from `develop` by cherry-pick (ADR-003). So this change's final PR, `release-0.2.0` and AURO-123's day 2 all have to land before the Applicant helper can call a tool on UAT, with the weekend of 21 to 22 Nov as the only slack.
- **Copilot Studio's MCP connection with OAuth.** Task 2.2 showed the stateless listener works, but it ran with no authentication. Whether the connector app's OAuth works under "End user account" (AURO-114's "End user credentials"), and who signs in when the wizard creates the connection, since the maker isn't assigned to Auro gateway, are first seen in task 5.6 (`deploy/copilot-studio/README.md`, step 3).
- **The case-key parser lead** from #328. If the gateway forwards MCP bytes as they came, a `name` and a `Name` could let Auro decide one tool while the case system runs another. It's AURO-114's and AURO-4's to settle, but UAT is where Copilot Studio's real traffic first meets the route. Task 5.7 checks each beat's decision row against the answer the beat got, and asks for A-1042 again after the pending beat, to see its status unchanged.
