# Tasks: AURO-8 the gateway checks its caller and asks the Authorizer

Foundations first. Five groups of under 600 changed lines each, as stacked sub PRs into `AURO-8/mthahzan/GatewayJwt`. Each group says what it waits for on `develop` (proposal.md, "Depends on").

The 15 Nov amendment moves the steps in the demo tenant and the gateway on UAT to AURO-122, because the tenant (AURO-78) wasn't ready. They were tasks 4.1 to 4.3 and group 6, with their two requirements.

ADR-013's new row rides in the plan PR.

The gate before group 1 is the locked tests from `specs/`, which Thahsan writes with `/tests-from-plan` under ADR-008's exception. They can't all pass until group 3. The 13 Nov amendment adds a second gate, task 0.6's re-lock, before task 4.6.

## 0. Before the plan PR, and the re-lock after the amendment

- [x] 0.1 Add the gateway API app's row to ADR-013's table, as design.md's decision 14 words it. Check: the row is in the plan PR's diff
- [x] 0.2 Run six checks against the pinned image and the spike's stubs, in one run with AURO-18's task 0.3. Ran on 11 Nov. AURO-18's four answers allow both plans' wiring. The `azp` rule runs after `extAuthz`, which changed decision 6's reasoning but not the config's shape. Check: each result is a row in design.md's "Checked on 11 Nov"
- [x] 0.3 With Thahsan's go-ahead, two messages:
  - Ask Kishon to fold decision 4's expression and claim map, with the agent from the agent claim and the person's two values, and reading two empty strings as no person, into the AURO-25 plan PR AURO-7 asked for. Say the MCP route moves to the new ticket.
  - Tell Kasun (AURO-62) five things: UAT's three gateway values and Entra's claim map; the two seed settings, the intake agent's and the Applicant helper's client IDs; that UAT's `AURO_SEED_ISSUER` must be the demo tenant's v2.0 issuer, the string AURO-76 builds for the people; how its allow-list changes; and that this ticket doesn't wait for the assertion ticket.

  AURO-107 needs no message: #190 named AURO-114 for its MCP route, and #233 adds the Applicant helper's `call` grant and the delegated person's `call` permit.

  Sent on 14 Nov, as comments on #253 and #255, and linked from #219. #219 stands in for the plan PR, because #176 and #230 merged before the messages went. By then AURO-25's #177 had handed the route to AURO-114, and AURO-114's plan built the route's metadata from the claim map. So Kishon's message asks only that AURO-25's plan text follow decision 4.

  Check: each is linked on the plan PR
- [x] 0.4 Thahsan creates the MCP route's ticket in Plane, which builds the case-system MCP server or names who does, and changes AURO-8's description to the widened scope with D-001's two gateway criteria. Agents can't write to Plane. Done on 11 Nov: AURO-114. Check: the new ticket's ID is in proposal.md's "Other plans"
- [x] 0.5 For the 13 Nov amendment, run decision 4's expression against the pinned image with task 0.2's harness: a user's token, an app's with and without `idtyp`, an Agent ID app's, and `scp` with no `oid`, then the log and spans for an `oid` canary, with `jwt.oid` in `remove` and without. Then the claim map: one config under Entra's, Keycloak's and an Okta-like map, with the `require` rule, the log and the span on the agent's variable, and a realm user's token from the laptop's Keycloak for `sid`. Ran on 13 Nov, all as decision 4 expects, and again that day once the person claim had to be non-empty, with an empty one under each map. Check: each result is in design.md's "Checked on 13 Nov"
- [x] 0.6 Once the 13 Nov amendment merges, Thahsan re-locks with eight `/tests-from-plan` runs, one requirement each, in this order:
  1. "Log lines name the agent, never the subject", replacing `observe_test.go`, `gateway_test.go` and `main_test.go`. It goes first, because it changes the helpers every gateway start uses: `jwtEnv` and `jwtVariables` gain the three claim names;
  2. "Every gateway checks tokens from one configured issuer", replacing `issuer_test.go`;
  3. "Each deployment trusts its own Keycloak", replacing `issuer_test.go`;
  4. "Each deployment names its issuer's claims", new;
  5. "Traces name the agent, never the subject", replacing `observe_test.go`;
  6. "The Authorizer gets the agent from the token's client", replacing `decisions_test.go`;
  7. "The Authorizer gets the person from a user's token", new;
  8. "The Applicant helper's connector app names its seeded principal", new.

  Task 4.6 waits for all eight. Once the shipped config reads the claim names, every locked gateway start fails until the helpers set them, and sub PRs don't run locked tests, so a sub PR with 4.6 would merge green. Ran on 13 Nov, in this order, `184db3f` to `8873cb9`. Check: all eight runs' commits are on the feature branch before 4.6's sub PR opens
- [x] 0.7 Once the 14 Nov amendment merges, Thahsan re-locks "Auro's headers never reach a model", replacing `decisions_test.go`, so "the caller's declarations" sends `x-auro-purpose: case_intake`. Ran on 14 Nov, `234f896`. Check: the run's commit is on the feature branch before group 3's sub PR merges

## 1. The realm and the seed (`-Realm`, about 140 lines)

Waits for nothing.

- [x] 1.1 `config/keycloak/auro-realm.json` and `auro-realm.dae.json`: the `intake-agent` client as design.md shows it. Check: the realm-files scenario passes, and `make down && make up` imports the client
- [x] 1.2 `deploy/compose/compose.yaml` and `coolify.yaml`: `keycloak` takes `KEYCLOAK_INTAKE_AGENT_SECRET`, required, with a message naming it. `deploy/.env.example` and `coolify.env.example` get it, the latter under `# SECRET`. Check: the missing-secret scenario passes, deploy-flow's "every value is documented" still passes, and the secret scan finds nothing
- [x] 1.3 Get a client-credentials token as `intake-agent` from the local realm. Check: the a-real-token scenario passes
- [x] 1.4 `demo/northwind/seed.sql`: the intake agent's identity row, with `auro.seed_intake_agent_client_id`, and a comment saying UAT sets it. Check: both seed scenarios pass, and `make db-reset` runs clean
- [x] 1.5 `config/keycloak/README.md`: the client's row, and the `curl` that gets its token. Check: the command runs as written on a fresh `make up`

## 2. The caller check (`-Check`, about 220 lines)

Waits for nothing more: AURO-7 landed on `develop` on 11 Nov (#178).

- [x] 2.1 Both config files: `jwtAuth` and the `azp` rule on the gateway, and `frontendPolicies.logging`, as design.md's config. Check: the files-set-the-check scenario and every caller-check gateway scenario pass, and so does AURO-7's laptop-config test, run by hand
- [x] 2.2 `config.local.yaml`'s tracing block: `attributes` and `remove`, as task 0.2 confirmed them. Check: the tracing-block scenario passes
- [x] 2.3 `deploy/compose/compose.yaml` and `coolify.yaml`: `agentgateway` gets the three variables and waits for `keycloak` to be `service_healthy`. Check: the on-a-laptop and on-DAE scenarios pass, and `make up` returns on a fresh `.env`
- [x] 2.4 `deploy/compose/README.md`: getting the token, say hello with it, what 401 and 403 mean, and the gateway's row. Check: the README's commands run as written
- [x] 2.5 Walk the laptop: the token, say hello with and without it, and the call's trace in Langfuse with `OBSERVE=1`. Check: the results are on the sub PR, with the caller-on-the-trace scenario's observation

## 3. The wiring (`-Wiring`, about 330 lines)

Waits for AURO-18 and AURO-19, and for group 4's task 4.6. Task 3.5 also waits for task 0.7's re-lock. 3.2's expression is the first to read the person's and the delegation's claim names, and only 4.6 sets them in the compose files, so without it `make up` stops at the gateway.

- [x] 3.1 `deploy/compose/compose.yaml`: the `authorizer` service, as design.md shows it. Check: the services scenario passes, and the local-stack scenarios pass by hand
- [x] 3.2 Both config files: the `extAuthz` block, its `auro` metadata as decision 4 writes it and task 0.5 ran it, and `frontendPolicies.http.maxBufferSize`. Check: the block scenario, both config scenarios for the identity values, and the a-missing-name scenario pass
- [x] 3.3 Both config files: the internal targets and the two virtual models. No target strips the `x-auro-*` headers, because task 0.2 showed `headers_to_remove` is honoured. Check: the routes scenario passes, and so does AURO-7's laptop-config test, run by hand
- [x] 3.4 `deploy/compose/README.md`:
  - `make db-reset` before a call;
  - what Auro's 403 body says, and that a plain `authorization failed` means the Authorizer is unreachable;
  - that `/v1/models` is refused;
  - scene 3's route, seen in the decision row;
  - stopping the Authorizer.

  Check: the `repo-scaffolding` scenarios pass by hand, including no-rules-yet. Walked on 14 Nov (#274), all but no-rules-yet (deviations.md)
- [x] 3.5 Run the end-to-end stack's locked scenarios. Check: every `gateway-decisions` scenario that isn't a walkthrough passes, and so does `gateway-auth`'s no-token scenario with the Authorizer behind the gateway
- [x] 3.6 Walk scene 3 on a laptop, with the 300 calls for the p95 through the gateway. Check: the results, and the p95 from `authorizer.latency`, are on the sub PR and AURO-8's ticket. Walked on 14 Nov: p95 1.99 ms over 301 decisions, on #274 and AURO-8's ticket

## 4. Entra (`-Entra`, about 260 lines)

Waits for group 2. It needs only the caller check, so it lands before group 3, while AURO-18 and AURO-19 are still coming, and group 3 needs its task 4.6.

It landed in #219, with 4.4 to 4.6 and the two READMEs that tasks 4.1 and 4.2 were to write (deviations.md).

Tasks 4.1 to 4.3 moved to AURO-122 on 15 Nov, with their requirement, "The demo tenant's tokens pass the same check". The READMEs give the steps as decision 14 has them, and no step in them has run against a tenant. The requirement's five walkthrough scenarios stand at `78bdf7c`, in `specs/gateway-auth/spec.md`, and AURO-122 takes them from there. The three tasks, as they were written here, where "the sub PR" is now AURO-122's:

- 4.1 In the demo tenant, set up what decision 14 lists, and record each step in `deploy/entra/README.md`:
  - Auro gateway, with `Gateway.Call` for users and applications, the admin-only `Gateway.CallForUser` scope, and the `idtyp` claim;
  - the Northwind intake agent app;
  - the Applicant helper's connector app, with Copilot Studio's redirect;
  - Maya's assignment.

  Check: each step can be repeated, and no tenant, app or secret value is in the repo
- 4.2 `deploy/compose/README.md`: the `docker run` that checks a demo-tenant token on the compose network, with Entra's claim map, and the intake agent's token, a Graph token, and Maya's through the connector app by the authorization code flow. Check: the commands run as written
- 4.3 Run the five demo-tenant walkthrough scenarios. Then delete the intake agent app's secret, and the connector app's temporary `http://localhost` redirect and day-long secret. Check: the results and the deletions are on the sub PR
- [x] 4.4 `demo/northwind/seed.sql`: the intake agent's identity row moves to `5eed0200-...0005`, and the Applicant helper's joins it at `...0006`, with `auro.seed_applicant_helper_client_id` and a comment saying UAT sets it (decision 13). Check: the four seed scenarios pass, AURO-67's seed suite still passes, and `make db-reset` runs clean
- [x] 4.5 Both config files: `jwt.oid` joins `jwt.sub` in `frontendPolicies.logging.remove`, and in the laptop's tracing `remove`. Check: the logging-block, tracing-block and what-the-log-holds scenarios pass, and so does AURO-7's laptop-config test, run by hand
- [x] 4.6 The claim map (decision 4), once task 0.6's eight runs are on the feature branch:
  - `deploy/compose/compose.yaml` and `coolify.yaml`: `agentgateway` sets Keycloak's names, `AGENTGATEWAY_AGENT_CLAIM` `azp`, `AGENTGATEWAY_PERSON_CLAIM` `sub` and `AGENTGATEWAY_DELEGATION_CLAIM` `sid`;
  - both config files: the `require` rule, the log's `auro.subject` and the laptop span's read `AGENTGATEWAY_AGENT_CLAIM`;
  - `deploy/compose/README.md`: the hosted-routes `docker run` sets Keycloak's names.

  Check: the files-set-the-check, Keycloak's-names, logging-block and tracing-block scenarios pass, every caller-check gateway scenario still passes, and so does AURO-7's laptop-config test, run by hand

## 5. DAE (`-Dae`, about 80 lines)

Waits for group 3, and for AURO-18's DAE walkthrough on AURO-8's ticket, which shows `authorizer:9090` accepts a connection from `connect`.

- [x] 5.1 `docs/DEPLOYMENT.md`, after AURO-7's "Adding the gateway to the running DAE", in decision 11's order:
  - the intake agent's `registry.principal_identity` row, as the seed inserts it, with DAE's issuer;
  - then the `intake-agent` client in DAE's admin console, as `auro-realm.dae.json` has it, with task 7.3's secret;
  - then the checks, starting with where `keycloak` resolves;
  - then the real provider values.

  It also says that a deploy that recreates the Authorizer restarts `agentgateway` after it, because the gateway keeps the old address for about 10 minutes (design.md, risks). UAT's own step is AURO-122's, since 15 Nov. Rolling back puts the placeholders back first. Check: every command is written as the walkthrough will run it, with each request from `connect` as a Python one-liner, and the row's SQL matches the seed's

## 6. UAT (moved to AURO-122)

It waited for groups 3 and 4, for AURO-62's `coolify.uat.yaml` and `scripts/uat-reset.sh`, and for AURO-18's `authorizer` service in that file, which AURO-18 adds only if AURO-62 lands first. Maya's walk also needed her Entra identity in UAT's seed (AURO-118), and AURO-19's group 2b (#241). If any of them wasn't on `develop` by task 7.2, this group and its requirement were to move to a follow-up ticket.

On 15 Nov AURO-62's two files weren't on `develop`, and UAT had no tenant or subscription (AURO-78). So this group and its requirement, "UAT runs the gateway with Entra and its managed identity", moved to AURO-122, with task 7.1's allow-list delta. The requirement's two walkthrough scenarios stand at `78bdf7c`, in `specs/gateway-decisions/spec.md`, and AURO-122 takes them from there. The three tasks, as they were written here, where "the sub PR" is now AURO-122's:

- 6.1 `deploy/compose/coolify.uat.yaml`: `agentgateway` with the demo tenant's three values, Entra's claim map, `azp`, `oid` and `scp`, and `AZURE_CLIENT_ID`, and no client secret. `scripts/check-coolify-files.sh`'s allow-list stops excusing its absence, and names its UAT differences instead. AURO-62's "Releasing to UAT" in `docs/DEPLOYMENT.md` gains the step task 5.1 gives DAE: a release that recreates the Authorizer restarts `agentgateway` after it. Check: `make check` passes, and the step is in that section
- 6.2 AURO-62's `scripts/uat-reset.sh` reads two new values, `AURO_SEED_INTAKE_AGENT_CLIENT_ID` and `AURO_SEED_APPLICANT_HELPER_CLIENT_ID`, from `~/.config/auro/uat-seed.env` with `AURO_SEED_ISSUER`, and sets `auro.seed_intake_agent_client_id` and `auro.seed_applicant_helper_client_id` from them. Without them, UAT seeds the agents' subjects as `intake-agent` and `applicant-helper`, which no Entra token carries, and every call there is denied `unknown_principal`. Without a value, the reset still seeds, with the seed's subject, and prints that it did, without any value. That keeps AURO-62's locked reset tests whole, because their values file holds only its four settings, and a refusal would fail "a reset". The values go over standard input like the tenant's, and stay out of the command line and output. Check: the script's scenarios pass with a stubbed `UAT_SSH` and AURO-62's four-value file, and with the new values its seed step sets all four
- 6.3 Walk UAT's two scenarios: the intake agent's token through the gateway to `model-y`, and Maya's through the connector app, whose decision row names her and whose reason isn't `unknown_principal`. Maya's needs the connector app's temporary `http://localhost` redirect and a day-long secret again, as decision 14 says, and both are removed after. Check: the results and the removal are on the sub PR, or a stop and amend if the managed identity isn't picked

## 7. Close

- [x] 7.1 Add `MODIFIED` deltas for what this change made false. AURO-7's can be written now, because it archived on 11 Nov. AURO-62's allow-list delta went to AURO-122 on 15 Nov, with task 6.1, which is what changes the list. The deltas:
  - **`model-gateway`, "A registered name reaches whichever backend the config names".** Its three scenarios start the stubbed gateway with the three JWT values and the three claim names set, and each call sends a valid token, through a gateway with no `extAuthz`.
  - **`model-gateway`, "Only registered names answer".** Every public name is a registry key, and the internal targets aren't. An unknown model gets 403 `unknown_resource`. `GET /v1/models` gets 403 `invalid_request`.
  - **`model-gateway`, "The gateway runs one pinned release, from files in git".** "Both files load", "a missing value stops the start" and "the image runs the shipped file" start with the three JWT values and the three claim names set. They prove the load by a 401 to a request without a token.
  - **`model-gateway`, "Every hosted provider names its credential".** "The configured key goes upstream" sends a valid token, through a gateway with no `extAuthz`.
  - **`model-gateway`, "MCP session IDs are encrypted".** "A key is configured" starts with the three JWT values and the three claim names set.
  - **`model-gateway`, "Prompts stay out of the gateway's logs".** "Every stubbed call above" sends a valid token, through a gateway with no `extAuthz`.
  - **`deploy-flow`, "The gateway on DAE has no public address and no real credentials".** Real credentials are allowed behind the checks.

  Check: `openspec validate auro-8-gateway-jwt --strict` passes, and each delta restates the whole requirement it modifies. Written in #283, through the end-to-end stack rather than a gateway with no `extAuthz` (deviations.md). Checked on 15 Nov: all seven are there, and each keeps every scenario its requirement has on `develop`
- [x] 7.2 Merge `develop` into the feature branch. Then run every locked scenario, and the README's smoke test on a fresh `.env`. Check: each passes, and the result is on the final PR. Done on 16 Nov at `60df668`, with nothing new on `develop` to merge: the 18 locked tests pass, and so does every step of the compose README's "Run" and "Check", with the example's placeholder secret
- [x] 7.3 Before the final PR merges, set a generated `KEYCLOAK_INTAKE_AGENT_SECRET` on `auro-dae` in Coolify. It's also the secret task 5.1's runbook gives the client in the admin console. Check: Coolify lists it, so the next deploy can't fail on a missing value
- [x] 7.4 `/self-review`, then the final PR into `develop`, which archives this change. It names AURO-122 for the demo tenant and UAT, and says no Entra token has passed the gateway yet. Check: CI is green apart from `approvals`, which ADR-008's exception expects. Done in #293 on 16 Nov: `/self-review`, then CI green at `ee9b560` apart from `approvals`

## Workflow follow-up

- When AURO-18's group 6 PR opens, link task 0.2's config and its four answers from it, as AURO-18's task 0.3 asks.
- On the first deploy after the merge, walk DAE in decision 11's order, and set the real provider values last. Put the result on the ticket. `deploy.yml` only runs from `develop`, so it can't run sooner.
- Tell AURO-4's threat model four things:
  - TM-GW-1 holds for the agent. For the person on a user's Entra token, the locked tests show it under Entra's claim names, and AURO-122's walkthroughs show it on a real token.
  - TM-GW-7 is In place, now that `failureMode` is set.
  - The gateway's log no longer holds `jwt.sub` or `jwt.oid`.
  - The Authorizer's port takes a call from anything on its networks, with no caller authentication, so a container there can ask for decisions under any identity. That's AURO-18's server, which the gateway now depends on. Whether the pinned gateway refetches Keycloak's key set after start, or a rotated key needs a gateway restart, is unchecked (#293's review).
- With Thahsan's go-ahead, tell Kasun on #255 that AURO-122, not this change, adds `agentgateway` to `coolify.uat.yaml` and changes the allow-list, which task 0.3 told him this change would do. So AURO-62's "the gateway on UAT before AURO-8" rule stays in force after this change lands, until AURO-122.
- Add proposal.md's line to D-003's draft (AURO-20). When D-003 lands, amend the two identity-values requirements if it names agents or the person by other claims.
