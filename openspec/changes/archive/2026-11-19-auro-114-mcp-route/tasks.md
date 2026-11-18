# Tasks: AURO-114 the MCP route through agentgateway

One code group, under 600 changed lines excluding locked tests, as a sub PR into `AURO-114/mthahzan/McpRoute`, after the steps in group 0. The 18 Nov amendment moved group 2, UAT and the Applicant helper, to AURO-122.

## 0. Before code

- [x] 0.1 Run the config in design.md against v1.7.0, with stubs for ExtMcp and the case system, under the laptop's claim map and Entra's. Record in design.md, under "Checked on", whether:
  - it validates against v1.7.0's schema, with `llm.gateways` and `mcp.gateways` as written;
  - a chat request on 4002 and an MCP request on 4000 each get neither a reply nor a list;
  - the MCP listener answers 401 with no token, and the stub case system never sees the `authorization` header;
  - the person's two values reach ExtMcp as both or neither, for a person's token, an agent's and an app's;
  - a header removal on the MCP target, rather than the route, still lets the processor read `auro_approval_token`, and keeps the header from the stub on `tools/list` (decision 4);
  - the access log line and the laptop's span for a `tools/call` hold an argument canary or a token canary;
  - the remote processor has a timeout setting. If it does, the config sets 500 ms, as on the model route, and the plan adds "slow past 500 ms" to the fail-closed requirement, with a scenario.

  Done when the results are in design.md before the plan's review. Any of the stop-and-amend items is a stop.
- [x] 0.2 With Thahsan's go-ahead, comment each clash in `proposal.md` on its plan's PR or ticket. Four carry an ask:
  - AURO-117's owner builds to "What AURO-117 builds to";
  - Kasun adds the `/mcp` path to UAT's plan;
  - Kishon notes the three changes to AURO-25's expected config;
  - Sabesan keeps the connector `case-system`.

  Done when each comment is linked from the plan PR.
- [x] 0.3 Thahsan rewrites AURO-114's Plane ticket to this plan's scope, with "Tier: T2." first, and puts the contract and an owner on AURO-117, because agents can't write to Plane. Done when both tickets show it
- [x] 0.4 `/tests-from-plan`, run by the plan's reviewer once the plan merges into the feature branch. Done when the locks are in `tests.lock`

## 1. The route (`-Route`, about 250 lines)

Starts once AURO-8's final PR is on `develop` and merged into the feature branch.

- [x] 1.1 Both config files: `gateways.mcp`, `llm.gateways` and the `mcp` block, as design.md shows them after task 0.1. Check: the "listeners", "target", "processor" and "metadata" scenarios pass, and so does AURO-7's `TestTheLaptopsConfigIsTheShippedConfigWithLocalTargets`, run by hand
- [x] 1.2 `deploy/compose/compose.yaml`: `agentgateway` publishes `127.0.0.1:4002` beside 4000, and its comment says why. Check: both ports scenarios pass
- [x] 1.3 `deploy/compose/README.md`, "Call the case system through the gateway": the intake agent's token, then `initialize`, `tools/list` and the three calls with `curl`, with what each should return before and after approvals. Check: the commands run as written, once AURO-117's service is in `compose.yaml`
- [ ] 1.4 `docs/DEPLOYMENT.md`, "The MCP route on DAE": nothing to set, and the check from the `connect` container on the stack's network. Check: the steps run on DAE after the merge
- [x] 1.5 Run AURO-8's config and local-stack locked tests by hand, and list on the sub PR the ones that fail only because of the second listener. They're the ones task 3.1 modifies
- [x] 1.6 Once AURO-18, AURO-19, AURO-25 with #234 and AURO-107 with #233 are on `develop`, and `extmcp` is registered (AURO-107's final PR, #368): run the end-to-end scenarios, then the laptop walkthrough with AURO-117's server. The walkthrough includes AURO-25's criterion "agent sees only permitted tools", which AURO-25 handed to whoever registers `extmcp` and AURO-107 handed here, because it needs this route (#368's comment and its archived `deviations.md`): the intake agent's `tools/list` holds `search_cases`, `update_case` and `send_case_file`, as #234 lists a forbidden tool, and its `send_case_file` call is denied under `case-files-stay-in-the-agency`. An unknown agent's list is empty. Check: the results are on the sub PR

## 2. UAT and the Applicant helper (moved to AURO-122)

On 18 Nov this group moved to AURO-122, so this change's final PR doesn't wait for UAT. AURO-122 already held AURO-8's tenant and UAT steps, and its plan merged that day (#360). This change's two UAT requirements stay in `specs/mcp-route/`, "UAT reaches the route at `/mcp` on the gateway's name" and "The Applicant helper calls the case system for the signed-in person", and AURO-122 walks their scenarios. The tasks map as 2.1 to AURO-122's 2.1, 2.2 to its 2.2, 2.3 to its 3.1 and 3.5, 2.4 to its 3.6 and 5.6, and 2.5 to its 5.3 and 5.7. AURO-122 runs them against its own plan, which changed some steps: it probes with a Docker Compose resource, and its README's test pane signs in as Maya. The tasks, as they were written here:

- 2.1 First, before this change can reach UAT, check Coolify's path handling with a throwaway application on the UAT server, as a Docker Image or with the Docker Compose build pack, not a one-click service: an echo server, such as `traefik/whoami` at a pinned digest, on port 4002, with the domain entry `https://auro-northwind-gateway.typeb-lab.online:4002/mcp`, as 2.3's will be. Check: on Coolify's default "Path prefixes", `/mcp` echoes `/`. With "Keep paths as-is", `/mcp` echoes `/mcp`, and `/` gets the proxy's 404. Then delete it. If the second check fails, stop and amend, with `auro-northwind-mcp.typeb-lab.online` as the fallback
- 2.2 Once the demo tenant is up, before 20 Nov, probe Copilot Studio's MCP client: a throwaway application on the UAT server running the pinned v1.7.0 gateway with only a stateless `mcp` listener and no `jwtAuth`, in front of a stub MCP server with fictional tools and canned answers: AURO-117's image if it's built by then, or a stub like task 0.1's, but not the reference `everything`, `fetch` or `filesystem` servers, whose tools read the container's environment or fetch URLs, behind 2.1's domain entry and setting. Add it to a test agent through the wizard, with no authentication. Check: the test pane lists the stub's tools. Then delete both the same day, because the stub has no authentication. If it fails, stop and amend to stateful mode
- 2.3 `deploy/compose/coolify.uat.yaml` and `docs/DEPLOYMENT.md`'s UAT section: port 4002 where the proxy reaches it, and on `auro-uat` the domain entry and "Keep paths as-is" that 2.1 checked. The table and the public addresses name AURO-114 and `/mcp` where they name AURO-8 for the gateway's name. If `scripts/check-coolify-files.sh` compares DAE's file with UAT's, its list names the difference. Check: `make check` passes
- 2.4 `deploy/copilot-studio/README.md`: the Applicant helper's MCP tool, from design.md's table, in order: the wizard, the callback URL on the connector app, the environment's data policy, "End user credentials", the test pane, then publishing to Teams. No tenant, client or object ID. Check: 2.5 follows the steps as written in the demo tenant
- 2.5 After the final PR, on the first frozen branch that carries this change: "the path" walkthrough, then 2.4's steps in the demo tenant, then "the demo's three beats" once AURO-117's server, AURO-118's seed and the Applicant helper are on UAT. Check: the results, with each row's actor and person, are on AURO-114's ticket. If the path or the connection's sign-in fails here, the fourth name or stateful mode is a new change

## 3. Close

- [x] 3.1 `specs/gateway-decisions/`: `MODIFIED` deltas for AURO-8's four requirements that named one listener, written once AURO-8 archived on 16 Nov: "Every model call asks the Authorizer, and fails closed", "The Authorizer gets the agent from the token's client" and "The Authorizer gets the person from a user's token" name `gateways.default`, and "The Authorizer runs in the local stack" publishes 4000 and 4002. Task 1.5 found the fourth. Then `/tests-from-plan` for the four. Done when the amendment has merged into the feature branch and the locks are in `tests.lock`
- [x] 3.2 Merge `develop` into the feature branch, then run every locked scenario. Check: each passes, and the result is on the final PR
- [x] 3.3 "A retry with a token", if AURO-30 and AURO-28 are on `develop`. If not, the final PR says it waits, and AURO-30's walkthrough carries it
- [ ] 3.4 `/self-review`, then the final PR into `develop`, which archives this change. It lists what runs after the merge: 1.4 on DAE, and 3.3 if it waits, and says AURO-122 walks the UAT scenarios. Check: CI is green
