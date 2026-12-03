# Tasks: AURO-210 Claude through the gateway, as an approved model on UAT

Direct commits on `AURO-210/kasun/ClaudeThroughGateway` (design.md, decision 7), then one final PR into `develop`. Kasun builds it, and Thahsan reviews and writes the locked tests. Group 3 runs on UAT after the merge, once a frozen branch carries the change.

## 0. Before code

- [x] 0.1 Thahsan picks the Claude model in the plan review (design.md, decision 4), and the plan PR writes its id and family into design.md before it merges. Check: design.md names one id, and no "Claude's pinned id" placeholder is left in it
- [x] 0.2 Settle whose Anthropic account the key comes from, and put the key in Vaultwarden. Its value never goes in a message, a ticket or a commit. Check: Kasun or Thahsan confirms on AURO-210 that the key is in Vaultwarden, without the value
- [x] 0.3 The live check, thrown away afterwards (design.md, decision 4). On a laptop, run the pinned gateway image as "Check the hosted routes" does, with a throwaway copy of `config.yaml` whose `target-model-x` references `anthropic` and `claude-sonnet-5-5`, and the key read into the shell without echo. Send the plain request, the same with `"temperature": 0.2`, the streamed one, and the tool request with `tool_choice: "auto"` and a prompt asking for the tool, then the same tool request forced. Write each status, the response's `model`, and whether `thinking` or a `refusal` came through, into `deviations.md`. Stop and amend if the plain or streamed request fails (design.md, "Stop and amend"). Check: five answers are written down before 0.4
- [x] 0.4 `/tests-from-plan`, run by Thahsan once the plan merges into the feature branch and 0.3's answers are in. Done when `scripts/check-locked-tests.sh auro-210-claude-gateway` passes on the feature branch
- [x] 0.5 Comment on AURO-74 that this change adds Model C's rows to `demo/northwind/seed.sql`'s model inserts, with ids `5eed0400-…-0f` and `5eed0500-…-03`, near the comments its plan changes. Claude drafts the text, and Kasun posts it. Check: the comment is linked from the plan PR

## 1. The gateway, the data and the ADR

- [x] 1.1 `docs/adrs/adr-036-serve-a-us-model-for-internal-and-public-data-on-the-demo.md`, as design.md's Interfaces describe it, and its row in `docs/adrs/README.md`. Check: it names ADR-010 as the decision it amends for the demo, and the README lists it
- [x] 1.2 `config/agentgateway/config.yaml` as design.md's Interfaces show: `target-model-c` on `anthropic`, the virtual model `model-c`, a `model-c` target on each virtual model, and the two comments. Check: the locked "the models are listed", "the routes" and "a target by name" pass
- [x] 1.3 `config/agentgateway/config.local.yaml`, the same on the `local` provider. Check: `model-gateway`'s "the two files agree" holds, and `repo-scaffolding`'s say-hello for `model-c` returns 200 on a laptop with Ollama
- [x] 1.4 Model C's three rows in `demo/northwind/seed.sql`, as design.md shows. Check: `make db-reset`, then the locked "the seed's row" and "no rule names it" pass
- [x] 1.5 The two `demo/northwind/cases.yaml` cases, and the Claude entry in `demo/northwind/resources/models.yaml`. Check: `cmd/authorizer`'s cases and parity tests and `internal/models`' tests pass, and so do the locked "the intake agent calls Model C", "personal information goes to Model Y" and "the approved list names it"
- [x] 1.6 The end-to-end stack's Model C scenarios. Check: the locked "the shipped routes", "Model C is allowed", "a call to Model C is moved" and "an unknown model" pass
- [x] 1.7 `deploy/compose/coolify.uat.yaml`'s message and `coolify.uat.env.example`'s comment, and UAT's Anthropic key in `docs/DEPLOYMENT.md`'s UAT values. Check: `scripts/check-coolify-files.sh` passes, and so does the locked "UAT's key stays out of the repo"
- [x] 1.8 `deploy/compose/README.md`'s "Check the hosted routes": `model-c` on Anthropic in place of `model-x` on Anthropic, with its tool request on `auto`. Check: `model-gateway`'s "a live call to each backend" and "streaming and a tool call" pass for `model-c`, with the key from 0.2 read into the shell without echo
- [x] 1.9 `demo/northwind/WALKTHROUGH.md`: a Model C beat with design.md's two UAT calls and decision 5's exact commands, and a note on step 16 that the first reset after this change sets a new baseline. Check: the beat names AURO-210, its commands put the token on no command line, and the other beats' pass marks are unchanged
- [x] 1.10 `deploy/entra/README.md`: the Northwind intake agent's table row and its Credential bullet record that AURO-122's fallback certificate expires on 7 Dec, and that AURO-210's UAT walk adds a certificate of its own, expiring within a day and deleted after the walk (design.md, decision 5). Check: both lines name AURO-210's certificate, and no other app's entry changes

## 2. Close

- [x] 2.1 `make check` is green, and AURO-210's locked suites pass locally
- [x] 2.2 The locked tests pass on CI
- [x] 2.3 `/self-review`. Done when its findings are fixed or logged in `deviations.md`
- [ ] 2.4 The final PR into `develop` archives the change, with its four deltas synced into `openspec/specs/`. Done when Thahsan has squash-merged it

## 3. On UAT, after the merge

- [ ] 3.1 Once a frozen branch carries this change, and Thahsan has named who deploys it, put the key from 0.2 on `auro-uat` in Coolify, marked secret. Check: the deploy's run passes `Check the environment reports this version`
- [ ] 3.2 Deploy, restart `agentgateway` once the Authorizer is healthy, then reset UAT. Check: the reset's counts are one row up on `registry.resource`, `registry.model` and `registry.model_approval`, and they're recorded on AURO-210 as the new step 16 baseline
- [ ] 3.3 Before the walk, add the walk's certificate to the Northwind intake agent app: self-signed, expiring within a day, and only its public part, as `deploy/entra/README.md`'s step 9 adds the fallback's. Its private key goes in Vaultwarden and under `~/.config/auro/`, mode 600, and nowhere else. Kasun adds it, or Thahsan if Kasun's Entra role can't add an app credential. Check: the app lists that certificate and no secret
- [ ] 3.4 Walk "a call to Claude on UAT" and "personal information on UAT" with that certificate (design.md, decision 5), then delete it from the app, Vaultwarden and `~/.config/auro/`. Check: both pass, the result is posted on AURO-210 with the decision rows' times, and the app no longer lists the walk's certificate
