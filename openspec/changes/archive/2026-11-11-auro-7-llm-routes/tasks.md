# Tasks: AURO-7 model routes through the gateway

Foundations first. Three groups of under 600 changed lines each, as stacked sub PRs into `AURO-7/mthahzan/LlmRoutes`.

ADR-018's amended lines ride in the plan PR (`design.md`, decision 10).

The gate before group 1 is the locked tests from `specs/`, written with `/tests-from-plan` by Thahsan, who is also the plan's reviewer (`proposal.md`). They can't all pass until group 3.

## 0. Before code

These need people, not code. 0.1 and 0.2 came before the plan PR opened. 0.3 to 0.8 happen on it, before it merges.

- [x] 0.1 Name the plan's reviewer, who also locks its tests. Thahsan, waiving ADR-008's independent review for this ticket, AURO-8 and AURO-18 on 10 Nov 2026. Check: the name is on `proposal.md`'s Plane line
- [x] 0.2 Thahsan sets AURO-7's tier to T2 on Plane, because agents can't write to Plane. Check: the ticket shows T2, read on 10 Nov 2026
- [x] 0.3 Name who supplies the laptop walkthrough's keys and Azure resource. Thahsan supplies the OpenAI and Anthropic keys from Type B's accounts. Azure is the trial subscription Piyal set up, where Thahsan made the resource, the `gpt-4.1-mini` deployment and the app on 10 Nov, capped at $200 (`design.md`, "Checked against Azure"). Still open: the spend limits on the OpenAI and Anthropic keys. Check: each has a name against it in `design.md`
- [x] 0.4 Thahsan changes AURO-18's draft to hand the wiring to AURO-8, not AURO-7, in that ticket's own thread. Check: AURO-18's plan PR names AURO-8 wherever its draft named AURO-7 for the wiring
- [x] 0.5 With Thahsan's go-ahead, ask Kishon for a plan PR on AURO-25 that moves the MCP route, the processor config and the approval-token strip from B-001 to AURO-8. Check: the request is linked on the plan PR
- [ ] 0.6 With Thahsan's go-ahead, ask Kasun for a plan PR on AURO-62 that lets `agentgateway` be absent from `coolify.uat.yaml` until AURO-8, because its allow-list is fixed in its deploy-flow delta and its locked drift test runs on the repo's own two files. Also tell Kasun which two deploy-flow requirements both plans modify, that `model-y`'s deployment needs `NoAutoUpgrade`, and that `gpt-4.1-mini` 2025-04-14 is listed as Deprecated. Check: Kasun's plan PR is linked on this one
- [x] 0.7 With Thahsan's go-ahead, tell Chamika how the plan reads the criterion (`proposal.md`, Problem). Check: the comment is linked on the plan PR
- [x] 0.8 With Thahsan's go-ahead, comment on auro#153 (AURO-107) that the MCP route and its service name come from AURO-8, not B-001. Check: the comment is linked on the plan PR

## 1. Routes on a laptop (`-Routes`, about 220 lines)

- [x] 1.1 `config/agentgateway/config.yaml` as `design.md`: the three providers, each credential named, `model-x` and `model-y`, read-only storage, no tracing, no buffer limit, and the schema comment at the v1.7.0 tag. Check: the shipped-file-names-no-laptop-host, storage-is-read-only, each-keyed-provider, missing-value-stops-the-start, shipped-routes, same-request-four-backends, Anthropic-translated, unknown-model and configured-key-goes-upstream scenarios pass
- [x] 1.2 `config/agentgateway/config.local.yaml`: the same names and policies, the `local` provider, and the tracing block. Check: the two-files-agree and nothing-sensitive-in-the-log scenarios pass
- [x] 1.3 `deploy/.env.example`: `AGENTGATEWAY_SESSION_KEY` as 64 zeros, with a comment saying a laptop may keep it and DAE never does. Check: the secret scan finds nothing in it
- [x] 1.4 `deploy/compose/compose.yaml`: `agentgateway` mounts `config.local.yaml` and takes `OLLAMA_MODEL` and `SESSION_KEY` from `AGENTGATEWAY_SESSION_KEY`, each required. Check: the laptop's-ports and missing-laptop-value scenarios pass, both-files-load and models-are-listed pass for `config.local.yaml`, and the gateway's log under `make up` holds no "no session key configured"
- [x] 1.5 `deploy/compose/README.md`: the gateway's row with `model-x` and `model-y`, its "D-001 adds the Authorizer" note changed to say AURO-8 adds sign-in and the Authorizer, both curls naming `model-x` (the smoke test's and the Langfuse section's), what a 404 for another name means, and "Check the hosted routes". That section holds the exact `docker run` from `design.md`'s test strategy, the plain, streamed and forced-tool requests, the copy whose `model-x` references `anthropic` with model `claude-sonnet-4-5-20250929`, and the copy whose `model-y` asks for a test deployment's name, for a subscription with no `gpt-4o` quota. The README names no tenant or resource. Check: on an unchanged copy of `.env.example`, `make up` returns, the three `repo-scaffolding` scenarios pass, and the README's commands run as written
- [x] 1.6 Run "Check the hosted routes" with real values exported, with Azure on the trial's `gpt-4.1-mini` deployment. Check: the result for each backend is on the sub PR, naming any that couldn't be reached and the Azure deployment's model and type

## 2. The image (`-Image`, about 120 lines)

- [x] 2.1 `deploy/agentgateway/Dockerfile`: `FROM` the digest `compose.yaml` pins, the build labels `deploy/keycloak/Dockerfile` sets, `COPY` of `config.yaml` and the `CMD`. `.github/CODEOWNERS` gains `/deploy/agentgateway/` for `@mthahzan`, beside `/config/agentgateway/`. Check: the one-pin scenario passes
- [x] 2.2 `deploy/compose/coolify.env.example`: the seven values, `change-me-` placeholders for the six provider values and 64 zeros for the session key, `# SECRET` above the four secrets, and a comment that the provider values stay placeholders until AURO-8 and that the session key is generated with `openssl rand -hex 32`, not the `base64` the file's header gives for other secrets. Check: both-files-load and models-are-listed pass for `config.yaml`, a-key-is-configured and image-runs-the-shipped-file pass, and the secret scan finds nothing
- [x] 2.3 `make/images.mk`: `agentgateway` joins `DAE_IMAGES`, and the comment above it says the list holds images only Type B's own environments run, DAE and UAT, so `images` leaves them out: Keycloak, because clients bring their own identity provider (ADR-012), and `agentgateway`, the upstream image plus this repo's config, because how a client deployment gets its gateway config isn't decided yet. Check: `make image-agentgateway` builds `auro-agentgateway:dev`, and `make images` still builds seven
- [x] 2.4 `ci.yml`: the `images` job builds it, and the `images` path filter gains `config/agentgateway/**`. `deploy.yml`: the build step names it and the count becomes nine. `docs/DEPLOYMENT.md`: "All eight images" becomes nine. Check: the sub PR's `images` job lists nine images, and the workflow lint passes
- [x] 2.5 Once group 2 is merged, open a throwaway draft PR into the feature branch that changes only a comment in `config/agentgateway/config.yaml`, and close it unmerged. Check: its `images` job runs, which is the gateway's-config scenario, with the run linked on group 3's PR
- [x] 2.6 Run `trivy image --scanners vuln --severity CRITICAL --ignore-unfixed` on `auro-agentgateway:dev`. Check: it finds nothing, or the finding is raised with Thahsan before group 3, as the stop-and-amend list says

## 3. DAE (`-Dae`, about 170 lines)

- [x] 3.1 `deploy/compose/coolify.yaml`: the `agentgateway` service on `auro-agentgateway`, with `pull_policy: always`, `restart: unless-stopped`, the seven variables each required, and no `ports`, `labels` or command. Check: the no-way-in, only-the-gateway-holds-the-credentials, missing-gateway-value and every-value-is-documented scenarios pass
- [x] 3.2 `docs/DEPLOYMENT.md`: "Adding the gateway to the running DAE", with each command the four DAE walkthrough scenarios run, in their order, and the request from `connect` as a Python one-liner. Step 6 says the six gateway provider values keep their placeholders until AURO-8, and the table at the top lists `agentgateway` with no domain. The Values section says only `agentgateway` holds the provider credentials. Rolling back says a tag from before this change fails, and what to check after a revert. Check: every command in the section is written as the walkthrough will run it, with no placeholder a reader has to guess
- [x] 3.3 If AURO-62 is on `develop` by now, check that its allow-list lets `agentgateway` be absent from `coolify.uat.yaml`. Check: `make check` passes. If it fails, stop and amend, because the fix is a delta to AURO-62's requirement

## 4. Close

- [x] 4.1 Merge `develop` into the feature branch, then run every locked scenario and the README's smoke test on a fresh `.env`. Check: each passes, and the result is on the final PR
- [x] 4.2 Before the final PR merges, set the seven values on `auro-dae` in Coolify: the six provider placeholders and a generated session key. Check: Coolify lists all seven, so the next deploy can't fail on a missing value
- [ ] 4.3 Before the final PR opens, check that AURO-62's amendment from 0.6 has merged into its feature branch, or that AURO-62 is on `develop` with it, so this change can't turn Kasun's CI red. Check: the amendment's PR is linked on the final PR
- [x] 4.4 `/self-review`, then the final PR into `develop`, which archives this change. Check: CI is green, including `locked-tests` and `images`, and the PR's description names the new `AGENTGATEWAY_SESSION_KEY` for every laptop's `.env`. `approvals` fails, because only the author approves (ADR-008's waiver, `design.md`'s risks), and the PR says so

## Workflow follow-up

- On the first deploy after the merge, run the four DAE walkthrough scenarios from `docs/DEPLOYMENT.md` and the `deploy-flow` image scenario, and on the second deploy the rollback scenario, because only then does an earlier tag hold `auro-agentgateway`. Put the results on this ticket and AURO-8's. `deploy.yml` only runs from `develop`, so none of this can run sooner.
- When the final PR merges, Thahsan tells the team to add `AGENTGATEWAY_SESSION_KEY` to `.env`, because every target that reads the compose file fails without it.
- Tell AURO-4's threat model that DAE runs the gateway with placeholder credentials and no caller check until AURO-8, and that tracing's config moved to `config.local.yaml`.
- The Dependabot ticket AURO-5 left for `compose.yaml`'s digests takes `deploy/agentgateway/Dockerfile` too.
- The checks of 10 Nov ran from a throwaway harness. Adding them to the spike branch would let them run again when the pin moves.
- AURO-8's plan starts from `design.md`'s decisions 8 and 9.
