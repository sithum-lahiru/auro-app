# Tasks: AURO-122 the gateway on the demo tenant and UAT

Three small sub PRs into `AURO-122/mthahzan/UatGateway`, each well under 600 changed lines excluding locked tests, then the final PR. `-Tenant` (task 1.5) and `-Uat` (tasks 3.1 to 3.5) are Thahsan's, under ADR-008's exception (tasks 0.1 and 0.6). `-CopilotStudio` (task 3.6) is Piyal's, and Thahsan reviews it. Groups 1 and 2 otherwise change Entra and Coolify, and post their results on AURO-122 in Plane. Group 5 runs after the final PR, on UAT (design.md, decision 6).

No tenant, client or object ID goes in the repo, Plane, shell history or a typed command line, or in a file outside Vaultwarden and `~/.config/auro/` (design.md, decision 9). Commands read IDs with `read -rs` or from a mode-600 file there, and checks print whether a value matches, never the value. Secrets follow the same rule.

The gate before group 3 is the locked tests (task 0.5), and the results of tasks 0.3 and 2.1 in design.md's "Checked on". Task 0.3's result is there before the plan PR merges.

## 0. Before code

- [x] 0.1 Add AURO-122 to ADR-008's Exceptions, as #259 did for AURO-114, in its own PR to `develop` from `AURO-122/mthahzan/ReviewWaiver`: the tech lead reviews the plan and writes its locked tests. Done in #361, merged on 18 Nov as `f840b06d`. Its line says `approvals` fails on the plan PR and the final PR, but the check runs only on the final PR (`.github/workflows/ci.yml:416-419`), where it names the plan PR. Task 0.6 corrects that
- [x] 0.2 Amend AURO-114 by a plan PR into `AURO-114/mthahzan/McpRoute`, as #285 did for AURO-8: its group 2 moves here, its requirements stay (design.md, decision 7), its task 3.4's after-merge list loses 2.5, and its proposal names AURO-122. The tasks map as 2.1 to task 2.1, 2.2 to 2.2, 2.3 to 3.1 and 3.5, 2.4 to 3.6 and 5.6, and 2.5 to 5.3 and 5.7. Check: the amendment is merged before AURO-114's final PR opens. Done in #370, merged on 18 Nov, which also gave AURO-114's task 1.6 the "agent sees only permitted tools" walk that AURO-107 handed over (#368)
- [x] 0.3 Before the plan PR merges, because its answer can change "a missing UAT gateway value", probe the managed identity on the UAT VM (decision 8): the pinned `auro-agentgateway` image, a minimal config with one Azure route to `gpt-4o` and no `jwtAuth` or `extAuthz`, on `127.0.0.1` only. `AZURE_OPENAI_RESOURCE` and `AZURE_CLIENT_ID` come from a mode-600 env file under `~/.config/auro/` on the VM, and reach the container by `--env-file`. The file is written over standard input, such as `tofu output -raw gateway_identity_client_id | ssh auro@<vm-ip> 'umask 077; …'`, so the ID is on no command line. Run a say-hello request once with `AZURE_TENANT_ID` in the file and once without, then the same with `console_identity_client_id`. Remove the container and the file within the hour. Check: the results are in design.md's "Checked on", the gateway identity answers 200 and the console identity 401 or 403. If the gateway identity can't answer either way, stop and amend
- [x] 0.4 With Thahsan's go-ahead, two messages:
  - Kasun, on AURO-123:
    - day 2 runs on `release-0.1.0`, which has no gateway and no Approve or Deny in the console. `release-0.2.0`, cut from it with the commits task 5.1 lists cherry-picked, adds the gateway's values in setup step 9, two lines in `uat-seed.env`, the approvals inbox's Approve and Deny, and AURO-29's Teams bot. It's the frozen branch AURO-123's task 4.1 waits for, so Kasun re-points `auro-uat` at it, and this change's 5.1 uses the same cut;
    - both changes edit `docs/DEPLOYMENT.md`'s UAT sections, in other parts;
    - from `release-0.2.0`, the walkthrough's reset check should run "Resetting UAT"'s two new checks (task 3.5);
    - AURO-123's proposal still gives the Applicant helper's gate as Fri 20 Nov. It moved to Mon 23 Nov on 17 Nov.
  - Piyal, on AURO-122:
    - tasks 2.2, 3.6 (`-CopilotStudio`, which Thahsan reviews) and 5.6 are his, as the Applicant helper's maker;
    - task 2.2 needs Copilot Studio in the demo tenant with a maker environment that allows custom connectors, by Fri 20 Nov, and the beats need the Applicant helper built and published to Teams before Mon 23 Nov (proposal.md, Depends on);
    - the connector app's client ID and the connection's secret come through Vaultwarden;
    - as AURO-29's owner: both changes modify `deploy-flow`'s "Coolify's compose file fails loudly", AURO-29 archived first, with the case system kept, and this change's delta restates its version, so nothing is left for him to do there (proposal.md, Other plans).

  Check: both are linked from the plan PR
- [x] 0.5 Once the plan merges into the feature branch, Thahsan runs `/tests-from-plan` under ADR-008's exception, for design.md's "Locked" table. Check: the locks are in `tests.lock`, and AURO-62's and AURO-8's locked tests are unedited
- [x] 0.6 Extend AURO-122's line in ADR-008's Exceptions to its sub PRs `-Tenant` and `-Uat`, in its own PR to `develop`. Like AURO-28's and AURO-30's lines, it says the `approvals` check fails on the final PR, naming the plan PR and each sub PR. `-CopilotStudio` is Piyal's, so Thahsan's approval of it is independent. Check: it's on `develop` before `-Tenant` merges. Done in #371, merged on 18 Nov as `1d39cd07`, and merged into the feature branch
- [x] 0.7 Thahsan changes AURO-122's "Done when" in Plane to this file's rule on IDs (decision 9). Check: the ticket's line says what tasks.md says
- [x] 0.8 Once the `-ReleaseTwo` amendment merges into the feature branch, Thahsan runs `/tests-from-plan auro-122-uat-gateway "Coolify's compose file fails loudly"` under ADR-008's exception, for AURO-29's two scenarios, "the bot's service" and "the bot's values are optional", which no locked test of this change covers yet. Check: `tests.lock` only gains lines, the new tests pass on the feature branch, and the locked files already there are unedited

## 1. The demo tenant (`-Tenant`, about 70 lines)

Waits for nothing. Thahsan, as an Application Administrator in the demo tenant. Tasks 1.1 to 1.4 are AURO-8's 4.1 to 4.3.

- [x] 1.1 `deploy/entra/README.md`, "Making them in the demo tenant", steps 1 to 5: Auro gateway, the intake agent with a day-long secret, its refused token, its grant, and the connector app with `http://localhost` and a day-long secret. The connector app gets Microsoft Graph's delegated `offline_access` beside `Gateway.CallForUser`, both with admin consent (decision 10). Check: step 3's refusal is `AADSTS501051`, which is "an unassigned app"
- [x] 1.2 `deploy/compose/README.md`, "Check a token from the demo tenant". First change its commands to the rule on IDs:
  - the IDs read with `read -rs`, not typed into `export`;
  - the claims printed as matches, such as whether `iss` is the tenant's v2.0 issuer and `aud` the gateway app, not as values;
  - the gateway's log lines (`:232`, `:259`) filtered to what the check needs, such as the `reason` and whether `auro.subject` matches the app's ID, never the line itself;
  - Maya's sign-in URL (`:244`) built in a variable and opened in the browser (`open`, `xdg-open` or `wslview`), not echoed;
  - and Maya's object ID looked for with `grep -cFf` from a mode-600 file.

  Then run it: the `docker run` with Entra's claim map, the intake agent's token and a Graph token. Check: "an Entra token" and "a token for another audience" pass, nothing the section prints holds an ID, and no ID is in the shell's history afterwards
- [x] 1.3 Steps 6 and 7: an unassigned person who isn't a Global Administrator, then Maya once she's assigned `Gateway.Call`, asking for `Gateway.CallForUser offline_access`. Check: "an unassigned person" is refused with `AADSTS50105`, and "a user's token" passes, with no line holding Maya's object ID
- [x] 1.4 Step 8: delete the intake agent's secret, and the connector app's day-long secret and `http://localhost`. Put the three apps' client IDs in Vaultwarden. Check: `az ad app credential list` prints an empty list for both apps, the deletions and dates are on AURO-122, and no value is in the repo
- [x] 1.5 `-Tenant`, once 1.6 has run: 1.2's commands, `offline_access` in the connector app's permissions, the intake agent's fallback certificate as 1.6 made it (decision 5), the dates in `deploy/entra/README.md`'s table, its "none has run yet" and the compose README's "None of this section has run yet" lines, and any step that proved wrong in either README. Check: the sub PR changes only those two files, and each fixed step ran as written
- [x] 1.6 After 1.4, and before 1.5's sub PR opens, the fallback's credential (decision 5): a self-signed certificate on the intake agent app, expiring within a week after Tue 1 Dec. Its private key goes in Vaultwarden, and under `~/.config/auro/`, mode 600, on the machine that would drive the fallback, nowhere else. Task 5.2 tries it on UAT. Otherwise it stays unused unless the gate on Mon 23 Nov switches the demo to the intake agent. Check: the app lists one certificate and no secret, and the key is in no repo, Plane or message

## 2. Probes on UAT's server

No repo change. Each result goes in design.md's "Checked on" and on AURO-122.

- [x] 2.1 AURO-114's 2.1. Thahsan makes `auro-northwind-gateway.typeb-lab.online`'s DNS-only record first. A throwaway Docker Compose resource on the UAT server, as `auro-uat` is, not a Docker Image application or a one-click service, with one service, `traefik/whoami` at a pinned digest, exposing 4002, and the domain entry `https://auro-northwind-gateway.typeb-lab.online:4002/mcp`. Check: `dig +short auro-northwind-gateway.typeb-lab.online` prints the VM's IP, because the zone's proxied wildcard answers for any name. Then, on Coolify's default "Path prefixes", `/mcp` echoes `/`. With "Keep paths as-is", `/mcp` echoes `/mcp`, and `/` gets the proxy's 404. Then delete it. If the last check fails, stop and amend, with `auro-northwind-mcp.typeb-lab.online` as the fallback
- [x] 2.2 AURO-114's 2.2, by Piyal, before Fri 20 Nov: a throwaway Docker Compose resource on the UAT server running the pinned gateway with only a stateless `mcp` listener and no `jwtAuth`, in front of AURO-117's `auro-case-system` image, behind 2.1's domain entry and setting. Add it to a test agent through the wizard, with no authentication. Check: the test pane lists the case system's tools. Then delete both the same day, because neither has authentication. If it fails, stop and amend to stateful mode

## 3. UAT's files (`-Uat`, about 260 lines, and `-CopilotStudio`, about 60)

Waits for 0.3, 0.5 and 2.1. Task 3.6 also waits for 2.2.

- [x] 3.1 `deploy/compose/coolify.uat.yaml`: the `agentgateway` service as design.md shows it, with 0.3's answer for `AZURE_TENANT_ID`, and its header without "It also leaves out agentgateway". `deploy/compose/coolify.yaml`: `- "4002"` under `agentgateway`'s `expose`. Check: `docker compose --env-file deploy/compose/coolify.uat.env.example -f deploy/compose/coolify.uat.yaml config -q` exits 0, the locked `gateway-auth`, `gateway-decisions` and "Coolify's compose file fails loudly" scenarios pass, and so do AURO-8's and AURO-62's compose tests, run by hand
- [x] 3.2 `deploy/compose/coolify.uat.env.example`: the seven values, as design.md shows them. Check: "every value is documented" passes, and the secret scan finds nothing
- [x] 3.3 `scripts/check-coolify-files.sh`: the allow-list and the refusal in design.md, with `agentgateway`'s `depends_on` dropped when Keycloak is its only entry, and its closing line without "until AURO-122". Check: the locked "The two Coolify files stay in step" scenarios pass, AURO-62's drift tests pass unedited, and `make check` passes
- [x] 3.4 `scripts/uat-reset.sh`: the two values as a pair (decision 3), sent with the other four, the line it prints at step 3 without them, the refusals for one alone or a value that isn't a GUID, and "the reset's settings" in place of "four settings". Check: the locked reset scenarios pass, and so do AURO-62's reset tests
- [x] 3.5 `docs/DEPLOYMENT.md`:
  - the opening's count: UAT runs seven images, the gateway among them, or eight if AURO-29's bot landed first;
  - the environments table's UAT "Model gateway" cell (line 11), which still says "None until AURO-114";
  - setup step 9: the gateway's seven values in the table, with `AGENTGATEWAY_SESSION_KEY` marked secret, and "replace every placeholder" saying that `OPENAI_API_KEY` and `ANTHROPIC_API_KEY` keep theirs;
  - "Releasing to UAT": a release that recreates the Authorizer restarts `agentgateway` after it, as DAE's runbook says. Then, once the gateway's domain is set, an MCP `initialize` to `https://auro-northwind-gateway.typeb-lab.online/mcp` with no token answers 401 (decision 11);
  - "Rolling back": UAT's gateway steps, as design.md's rollback gives them;
  - "Resetting UAT": the values file's two rows, six settings, `agentgateway` in the container list (line 446), and a Check line that also wants no line naming `unknown_principal`, and, once the gateway's domain is set, the same 401;
  - "UAT's public addresses": the gateway's row names AURO-122, with the domain entry and "Keep paths as-is" that 2.1 checked.

  Check: each step reads as group 5 will run it, and `make check` passes
- [x] 3.6 `-CopilotStudio`, by Piyal: `deploy/copilot-studio/README.md`, from AURO-114's design ("The Applicant helper's MCP connection") and 2.2's run, in order: the wizard, the callback URL on the connector app, the environment's data policy, "End user credentials", the test pane signed in as Maya, then publishing to Teams. No tenant, client or object ID. Check: 5.6 follows it as written
- [x] 3.7 Two runbook fixes, a few lines committed on the feature branch directly:
  - `docs/DEPLOYMENT.md`'s "Rolling back", UAT's step 2: check `teams-bot` is gone too, and, if AURO-123's task 4.3 has moved the Azure Bot's endpoint to UAT, move it back as "Moving back" says (design.md, Rollback);
  - `demo/northwind/WALKTHROUGH.md`'s step 16, which AURO-123's task 4.4 runs (Kasun, 19 Nov): its Pass also wants no line naming `unknown_principal`, and, once the gateway's domain is set, the 401 that "Resetting UAT" checks.

  Check: the rollback step reads as design.md's, and step 16 names both of "Resetting UAT"'s checks

## 4. Close

- [x] 4.1 Merge `develop` into the feature branch, with AURO-107's and AURO-114's final PRs in it. AURO-29 archived on 19 Nov (#377), so the `-ReleaseTwo` amendment rewrote `specs/deploy-flow/`'s "Coolify's compose file fails loudly" on `develop`'s text, keeping AURO-29's service and scenarios, and task 0.8 locks its two scenarios into this change's suite, because AURO-29's own stops running once it's archived. Then run this change's locked scenarios, and AURO-62's and AURO-8's by hand, because CI runs only this change's suite. Check: each passes, `openspec validate auro-122-uat-gateway --strict` passes, and the result is on the final PR
- [ ] 4.2 `/self-review`, then the final PR into `develop`, which archives this change. It lists group 5 as running after the merge, and says AURO-122 stays open until 5.7's results are on it (decision 6). Check: CI is green apart from `approvals`, which ADR-008's exception expects

## 5. UAT, after the final PR

On `release-0.2.0`, cut from `release-0.1.0` with the commits task 5.1 lists cherry-picked from `develop` (ADR-003). Waits for AURO-123's tasks 3.1 and 3.3, its day 2. Results go on AURO-122, each with its time.

- [ ] 5.1 Thahsan cuts `release-0.2.0` from `release-0.1.0`, cherry-picks these squash commits from `develop` with `-x`, in `develop`'s order, and pushes it: AURO-145 (#369, `b3d67f58`), AURO-132 (#362, `a3f854c3`), AURO-107 (#368, `7bc99c95`), AURO-30 (#347, `2536edc1`), AURO-114 (#373, `4dd113e8`), AURO-123's runbook fixes (#372, `d9234388`), AURO-29 (#377, `aa30c75e`), then this change's. AURO-29's needs #372's before it. Checked on 19 Nov on a throwaway copy of `release-0.1.0`: the seven apply cleanly in that order, the result builds, and this change's diff applies on top (design.md, "Checked on"). With AURO-28 already in `release-0.1.0` and AURO-29 added, this is the frozen branch AURO-123's task 4.1 waits for, so it's cut once: Kasun re-points `auro-uat` at it, as 4.1 says, and Thahsan runs its deploy. A commit that reaches `develop` after the cut goes to `release-0.2.0` by PR, with a twin PR to `develop`. When Kasun re-points `auro-uat`, he also sets the gateway's values from setup step 9 and adds the two lines to `uat-seed.env` from Vaultwarden (Kasun, 19 Nov). Thahsan deploys, then the reset runs with that `uat-seed.env`. The bot's own values and domain are AURO-29's and AURO-123's steps. Check: the deploy passes its checks, the reset prints no line naming `unknown_principal`, `agentgateway`'s log shows its key set loaded, and the console's approvals inbox shows Approve and Deny to Jordan on a pending approval
- [ ] 5.2 "a call on UAT", with the intake agent's token from 1.6's certificate, as the fallback would get it, not a new secret. The token is read into a variable, and the say-hello request goes from a container on `auro-uat`'s network, because port 4000 has no domain. Check: the scenario passes, and the intake agent app still lists no secret
- [ ] 5.3 On `auro-uat`, the gateway's domain entry and "Keep paths as-is", as 3.5 says, then a redeploy. Then "the path", with the same token. Check: the scenario passes, and the console still signs Maya in
- [ ] 5.4 "a person on UAT": `http://localhost` and a day-long secret on the connector app again, Maya's token by the authorization code flow, then the request as in 5.2. Check: the decision row names `applicant-helper` and `maya.chen`, with a reason other than `unknown_principal`. It's the row the ticket's "Done when" names
- [ ] 5.5 Delete 5.4's secret and `http://localhost`. Check: the deletions are on AURO-122
- [ ] 5.6 Piyal follows `deploy/copilot-studio/README.md` in the demo tenant. Thahsan adds the callback URL to the connector app, and makes the connection's secret, expiring within a month after the demo, into Vaultwarden. Check: the test pane, signed in as Maya, lists the case system's tools
- [ ] 5.7 "the demo's three beats", with AURO-30 on UAT. Jordan approves the pending beat on the Teams card once AURO-123's task 4.3 has moved the Azure Bot's endpoint to UAT. Until then, he approves from `/approvals` in the console (AURO-132), because a card answered before the move goes to DAE's bot. After the pending beat, Maya asks "Summarise case A-1042." again, a call decided and recorded like the first. Check: each beat's result and its decision row's actor and person are on AURO-122, and the last answer shows A-1042's status as the first beat did. If the first two beats don't pass by Mon 23 Nov, the demo switches to the intake agent (Thahsan, 17 Nov), with task 1.6's certificate

## Workflow follow-up

- Tell AURO-4's threat model that 5.4 showed TM-GW-1 for a person on a real Entra token, with the date, and that UAT's `/mcp` is public behind the caller check.
- UAT's deploy log: done in AURO-145 (#369, merged 18 Nov). `scripts/ci/deploy-verify.sh` now says only whether the issuer answered as `ISSUER_URL`. The deploy steps' `env:` headers still show the value in the raw log, which making `ISSUER_URL` a secret would remove, as a T1 of its own.
- Close AURO-122 in Plane once 5.7's results are on it. If the gate falls back to the intake agent, close it once 5.4's are, with the fallback's beats on a ticket of their own.
- After the demo, the tech lead deletes the intake agent's certificate and the connection's secret, or lets them expire, with the tenant's other apps.
