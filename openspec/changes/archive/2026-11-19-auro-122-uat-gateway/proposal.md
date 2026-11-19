Tier: T2

# AURO-122: the gateway on the demo tenant and UAT

Plane: AURO-122, "The gateway on the demo tenant and UAT: Entra apps, model route and MCP route". Author: Thahsan (`mthahzan`). Reviewer: Thahsan, who also writes its locked tests and reviews its sub PRs `-Tenant` and `-Uat`, under ADR-008's exception for AURO-122 (#361, decided 18 Nov, and task 0.6 for the sub PRs). So the `approvals` check, which runs only on the final PR, fails there, naming the plan PR and both of Thahsan's sub PRs. ADR-008's line doesn't name the `release-0.2.0` amendment (#381), so it needs an approval from someone other than Thahsan, asked of Kasun, whose AURO-123 it changes, or the check names it too. Copilot Studio's steps are Piyal's, as the Applicant helper's maker (18 Nov), and his `-CopilotStudio` sub PR gets Thahsan's review as usual.

## Problem

AURO-8 and AURO-114 built the gateway's caller check, its wiring to the Authorizer and the MCP route, and tested them under Keycloak on a laptop and DAE. On 15 Nov the demo tenant (AURO-78) and the Auro UAT subscription didn't exist, so every step that needs them moved here: AURO-8's tasks 4.1 to 4.3 and group 6, with two requirements, and AURO-114's group 2.

Both exist now. The tenant has been up since 16 Nov, the subscription since 17 Nov, and AURO-123 finished UAT's day 1 on 18 Nov. But:

- No Entra token has ever passed the gateway. The Auro gateway app, the intake agent app and the Applicant helper's connector app aren't made, so the person under Entra's claim names rests only on AURO-8's locked tests.
- UAT runs no gateway. `coolify.uat.yaml` leaves `agentgateway` out until this ticket, and `scripts/check-coolify-files.sh` fails if it's there.
- Copilot Studio has nothing to connect to. `/mcp` on `auro-northwind-gateway.typeb-lab.online` has no domain entry, and the path handling it needs is unchecked.

Who has it: Demo 1 on Tue 1 Dec, which is one flow, the Applicant helper calling the case system through the gateway on UAT for Maya. Why now: the script's gate is Mon 23 Nov (Thahsan, 17 Nov). If the Applicant helper can't call a tool through the gateway on UAT by then, the demo switches to the intake agent. The freeze is Thu 26 Nov.

Tier T2: it puts the gateway on UAT's request path, publicly for `/mcp`, and changes requirements that AURO-8 and AURO-62 locked.

## What changes

- **Three Entra apps and one assignment in the demo tenant,** as `deploy/entra/README.md` records them: Auro gateway, the Northwind intake agent and the Applicant helper's connector app, with Maya assigned `Gateway.Call` and the connector app consented for `offline_access`. The README's steps are run in its order, so each of Entra's refusals is seen before the grant that lifts it. The walkthrough secrets and redirect are deleted after. The README's commands change so that no ID is typed or printed.
- **The fallback's credential.** A certificate on the intake agent app on Thu 19 Nov. UAT's walkthrough gets the intake agent's token with it, and otherwise it's unused unless the gate switches the demo to the intake agent.
- **The five demo-tenant walkthroughs** of "The demo tenant's tokens pass the same check", on a laptop, against the pinned image with Entra's claim map.
- **`agentgateway` on UAT.** `coolify.uat.yaml` runs it with the demo tenant's issuer, key set and audience, Entra's claim map (`azp`, `oid`, `scp`) and the `auro-uat-gateway` managed identity's client ID, with no client secret. It exposes 4000 and 4002, and publishes neither.
- **The drift check names the gateway's differences** instead of excusing its absence: the identity values, the dependency on Keycloak, and the Azure secret DAE holds and UAT doesn't.
- **The reset seeds the agents' client IDs.** `scripts/uat-reset.sh` reads two optional values, both or neither, `AURO_SEED_INTAKE_AGENT_CLIENT_ID` and `AURO_SEED_APPLICANT_HELPER_CLIENT_ID`, so the seed names the two agents by the subjects their Entra tokens carry.
- **Two checks after each UAT release and reset:** the public `/mcp` answers 401 without a token, and the reset didn't say it seeded the agents without their client IDs.
- **`/mcp` on the gateway's name.** A domain entry on `auro-uat` routes `https://auro-northwind-gateway.typeb-lab.online/mcp` to port 4002 with the path kept, after a throwaway check of Coolify's path handling. Port 4000 stays unpublished.
- **The Applicant helper's MCP connection,** probed first on a throwaway gateway, then recorded in `deploy/copilot-studio/README.md` and set up in the demo tenant by Piyal.
- **The UAT walkthroughs,** after the final PR, on `release-0.2.0`, which takes this change from `develop` by cherry-pick (ADR-003), with AURO-107, AURO-114, AURO-30, AURO-132 and AURO-29 and the two fixes task 5.1 lists: "a call on UAT", "a person on UAT", "the path" and "the demo's three beats".

## Non-goals

- **Changing the caller check, the claim map or the MCP route.** They're AURO-8's and AURO-114's, and they're on `develop` or in flight. A walkthrough that fails because of one is a fix in its ticket, or a stop and amend here.
- **Standing UAT up.** That's AURO-123: the apply, the console app, Coolify, Postgres, the first deploy and the people's seed values.
- **Building the Applicant helper** in Copilot Studio, or publishing it to Teams. Piyal does both (Depends on). This change adds its MCP tool and connection, and `deploy/copilot-studio/README.md` records the steps, publishing among them.
- **Running the beats as the intake agent.** If the gate falls back, that's its own work. This change only has the intake agent's credential ready.
- **A public route to the model listener.** No beat in the adopted script calls a model through Auro. UAT's model walkthrough runs from inside the stack's network.
- **OpenAI and Anthropic on UAT.** UAT's models are the Canada East Azure deployments (ADR-020, `demo-environment`). The two keys stay placeholders, because the shipped config reads them.
- **Approvals, the Teams bot, the inbox's Approve and Deny, and the retry.** AURO-28, AURO-29, AURO-132 and AURO-30 build them. This change only carries their commits onto UAT in `release-0.2.0` (task 5.1), and sets up none of the bot's values or its domain.
- **The live hook.** None in Demo 1 (12 Nov).
- **The case-key parser lead** from #328. It stays with AURO-114 and AURO-4. This change only runs the traffic that would show it (design.md, "I'm not sure about").

## Blast radius

| Kind | Touched |
|---|---|
| Entra, demo tenant | Three new app registrations and their Enterprise applications, one assignment for Maya, admin consent on two apps, `offline_access` among it. The connector app gets Copilot Studio's callback URL and the connection's secret. The intake agent app gets the fallback's certificate |
| Azure | Nothing new. The `auro-uat-gateway` identity and its Cognitive Services OpenAI User role exist since AURO-123's apply. It starts being used |
| Coolify | On `auro-uat`: the gateway's values, a domain entry for `/mcp` and "Keep paths as-is". Two throwaway Docker Compose resources on the UAT server, and a probe container on the VM, all deleted the same day |
| DNS | `auro-northwind-gateway.typeb-lab.online`, DNS only, made by Thahsan |
| Copilot Studio | The Applicant helper's MCP tool and connection, and a throwaway test agent for the probe |
| Repo | `deploy/compose/coolify.uat.yaml`, `coolify.yaml` (one exposed port), `coolify.uat.env.example`, `scripts/check-coolify-files.sh`, `scripts/uat-reset.sh`, `docs/DEPLOYMENT.md`'s UAT sections and its environments table, `deploy/entra/README.md`, `deploy/compose/README.md`'s demo-tenant check, the new `deploy/copilot-studio/README.md`, `demo/northwind/WALKTHROUGH.md`'s gateway address and step 16, and ADR-008's line for AURO-122 (task 0.6) |
| UAT's database | Two more seed settings on each reset. No schema change |
| Modules, tables, endpoints, jobs, flags | None. No Go, Python, TypeSpec, `.proto` or migration changes |

## Depends on

- **On `develop`:** AURO-8 (#293), AURO-62 (#255, #310), AURO-117 (#348) and AURO-28 (#326). AURO-118's seed code came with AURO-76 (#286).
- **On `develop` since the plan merged:** AURO-107 (#368), which registers ExtMcp on the Authorizer and brings the Applicant helper's grant and the beats' rules, AURO-114 (#373), AURO-30 (#347), AURO-132 (#362) and AURO-29 (#377). Each reaches UAT only through `release-0.2.0` (task 5.1).
- **AURO-114's final PR,** for the MCP listener in the image. Task 0.2 amends AURO-114 first, so its final PR doesn't wait for the steps it hands here.
- **AURO-123's day 2,** for a deployed, reset UAT. Group 5 runs on it.
- **Copilot Studio in the demo tenant** (AURO-78, Piyal), by Fri 20 Nov for task 2.2: a maker environment that allows custom connectors, with billing that can publish to Teams.
- **The Applicant helper built and published to Teams** (Piyal), before Mon 23 Nov, for the three beats.
- **For the pending beat:** AURO-30 (#347), so it waits rather than being refused, and AURO-29's Teams card (#377) or AURO-132's console inbox (#362), for Jordan's approval. All three are on `develop`, and `release-0.2.0` carries them (task 5.1).

## Other plans

- **AURO-114** (Thahsan, merged 19 Nov, #373). Its group 2 moved here (task 0.2): 2.1 and 2.2 are tasks 2.1 and 2.2, 2.3 is in group 3, 2.4 in groups 3 and 5, and 2.5 in group 5. Its requirements "UAT reaches the route at `/mcp` on the gateway's name" and "The Applicant helper calls the case system for the signed-in person" stay in its spec, as walkthroughs this change runs. Its sub PR #305 edits `docs/DEPLOYMENT.md` and `deploy/compose/README.md`, which groups 3 and 1 also edit, in other sections.
- **AURO-123** (Kasun, in flight). Its non-goals leave `coolify.uat.yaml` and `scripts/uat-reset.sh` to others, so there's no clash there. Both changes edit `docs/DEPLOYMENT.md`'s UAT sections: its runbook fixes go to `develop` the same day, and this change merges `develop` daily. Its task 3.3 fills `uat-seed.env` with four values. Task 5.1 here adds the two agents'. Its day 2 runs on `release-0.1.0`, cut on 18 Nov with no gateway, and this change reaches UAT on `release-0.2.0` (design.md, Rollout), which also carries its runbook fixes (#372), because AURO-29's commit needs them. With AURO-28 already in `release-0.1.0` and AURO-29 added, `release-0.2.0` is the frozen branch its task 4.1 waits for, cut once: Kasun re-points `auro-uat` at it, as 4.1 says, and Thahsan runs its deploy (task 5.1).
- **AURO-29** (Piyal, archived 19 Nov, #377) modified `deploy-flow`'s "Coolify's compose file fails loudly", adding `teams-bot` to its service list and two scenarios, with the case system kept. A `MODIFIED` block replaces the whole requirement, so this change's delta restates AURO-29's version with its own changes (amended 19 Nov), and task 0.8 locks AURO-29's two scenarios into this change's suite, because AURO-29's own stops running once archived. Its `teams-bot` lines in both Coolify files and both env examples merged beside this change's `agentgateway` on 19 Nov, and `docs/DEPLOYMENT.md` now counts eight images on UAT, the bot and the gateway among them. Its `deploy/entra/README.md` edit is the Teams bot's section and row, and task 1.5 edited the table's other rows. `release-0.2.0` carries it (task 5.1), so Jordan can approve on the Teams card on UAT.
- **AURO-134** (Kishon, plan in review) adds the console app's `login_hint` optional claim to `deploy/entra/README.md`'s console section. Task 1.5 edits the gateway's sections and the table, so it's only a merge.
- **AURO-107** (Sabesan, merged, #368) registers ExtMcp, which the MCP route needs, and edits `demo/northwind/seed.sql` for the beats' grants and rules. This change doesn't edit the seed, only the settings the reset passes it.
- **AURO-63** (Kishon, in flight) adds requirements to `demo-environment` and changes the seed. This change modifies a different `demo-environment` requirement, so there's no clash.
- **AURO-30** (Thahsan, merged, #347). The pending beat waits rather than refuses on UAT once `release-0.2.0` carries it.
- **AURO-4** (Thahsan, held for the external reviewer). AURO-8's follow-up tells it that AURO-122's walkthroughs show TM-GW-1 on a real Entra token. This change's workflow follow-up sends that.
