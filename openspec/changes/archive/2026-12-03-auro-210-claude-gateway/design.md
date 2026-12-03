# Design: AURO-210 Claude through the gateway, as an approved model on UAT

## Context

- **The gateway** (`config/agentgateway/config.yaml`, ADR-018) declares three providers: `openai`, `anthropic` and `azure`. Only the first and third have a model. AURO-7 tested the Anthropic provider end to end, but only against a stub: the call goes to `/v1/messages` with the key in `x-api-key`, and the reply comes back in the Chat Completions shape. No current Claude model has been called through it.
- **The names callers ask for are registry keys.** Each virtual model has one conditional target per registered key, chosen by `extauthz.route`, the key the Authorizer returns. There's no fallback, so a route that no target matches fails the call (AURO-8, AURO-18).
- **The Authorizer reads models from the registry,** `registry.resource` of type `model` with its `registry.model` and current `registry.model_approval` rows. No Go code names `model-x` or `model-y`. The rules that apply are in the seed:
  - `intake-agent-uses-models` and `staff-use-models` allow.
  - `model-approval` checks the approval and the data classes.
  - `pii-to-approved-model` routes `pii` to `model-y`.
  - `pii-stays-in-canada` forbids `pii` to a model outside Canada.

  A `pii` call to a US model matches both of the last two. `demo/northwind/cases.yaml` shows that the route wins for `model-x`: "personal information meant for Model X goes to Model Y" is `allow`, `routed`, by `pii-to-approved-model`. Model C is in the US too, so it behaves the same.
- **`model-z` is taken.** It's the codebase's stock name for a model nobody registered:
  - `cases.yaml`'s "a model nobody registered is denied"
  - `cmd/authorizer/wire_test.go`, `internal/policy/evaluate_test.go`, `internal/policy/policytest/policytest_test.go` and `internal/decisionlog/writer_test.go`
  - a locked `cedar-evaluator` scenario, and AURO-19's locked `names_test.go`

  `model-c` appears nowhere, so this change uses it and leaves `model-z` unregistered.
- **Northwind's approved list,** `demo/northwind/resources/models.yaml` (AURO-73), already lists `claude-sonnet-us` for `internal` and `public` data. No runtime code reads that file, so it doesn't make Claude callable. Its entry has family `claude-sonnet-4.5` and version `2025-09-29`: Claude Sonnet 4.5, which Anthropic retired on 30 Nov 2026.
- **ADR-010** gives the demo's models as "Standard deployments in Canada East", and its secrets as "Coolify secret variables". UAT calls no model outside Canada today. `model-x`'s OpenAI key is a placeholder there, "because UAT calls no OpenAI model". So Model C would be the first model UAT serves from the US, and the first outside Azure. That needs an ADR (decision 8).
- **UAT** runs `coolify.uat.yaml`. Its gateway has the placeholder `change-me` for `ANTHROPIC_API_KEY`, with the message "UAT calls no Anthropic model". Only `/mcp` has a domain (AURO-122), so the model route on port 4000 is reachable only from `auro-uat`'s network. AURO-122's task 5.2 planned its `model-y` check that way, with the intake agent's token and the request from a container on that network, but it wrote no recipe down. So this change writes one (decision 5). The intake agent app's only certificate is AURO-122's demo-day fallback, which expires on 7 Dec 2026 (`deploy/entra/README.md`), more than a week before this change can reach UAT.

## Interfaces

No contract changes: no TypeSpec and no `.proto`. The interfaces are the gateway's config, the seed's rows, Northwind's lists and an ADR.

### Config: `config/agentgateway/config.yaml`

```diff
   models:
     - name: target-model-x
       ...
     - name: target-model-y
       ...
+    # Claude through Anthropic's API, US hosted, for internal and public data
+    # only (ADR-036). Its id is a fixed model version (AURO-210, decision 4).
+    - name: target-model-c
+      visibility: internal
+      provider:
+        reference: anthropic
+      params:
+        model: claude-sonnet-5-5

   virtualModels:
     - name: model-x
       routing:
         conditional:
           targets:
             - when: extauthz.route == "model-x"
               model: target-model-x
             - when: extauthz.route == "model-y"
               model: target-model-y
+            - when: extauthz.route == "model-c"
+              model: target-model-c
     - name: model-y
       ...the same three targets
+    - name: model-c
+      routing:
+        conditional:
+          targets:
+            - when: extauthz.route == "model-x"
+              model: target-model-x
+            - when: extauthz.route == "model-y"
+              model: target-model-y
+            - when: extauthz.route == "model-c"
+              model: target-model-c
```

The header comment's "model-x or model-y" becomes "model-x, model-y or model-c". The provider's "Declared and tested, with no registered model on it yet" comment goes.

### Config: `config/agentgateway/config.local.yaml`

The same `target-model-c` and virtual model, with `provider.reference: local` and `params.model: "${OLLAMA_MODEL}"`, as the other two have. `model-gateway`'s "the two files agree" check then holds.

### Seed: `demo/northwind/seed.sql`

```diff
 INSERT INTO registry.resource (...)
 VALUES
   ('5eed0400-...-000000000001', 'model', 'model-x', 'Model X', ...),
   ('5eed0400-...-000000000002', 'model', 'model-y', 'Model Y', ...),
+  ('5eed0400-0000-4000-8000-00000000000f', 'model', 'model-c', 'Model C', 'seeded', 'active', NULL, '{}', 'US', '{}',
+   '{}', '5eed0100-0000-4000-8000-000000000001', pg_temp.seed_now(), pg_temp.seed_now()),
   ...

 INSERT INTO registry.model (resource_id, family, provider, kind, deployment_kind, region)
 VALUES ... ;
+
+-- Model C names its version: the id the gateway sends Anthropic.
+INSERT INTO registry.model (resource_id, family, provider, version, kind, deployment_kind, region)
+VALUES ('5eed0400-0000-4000-8000-00000000000f', 'claude-sonnet-5.5', 'anthropic',
+        'claude-sonnet-5-5', 'frontier_api', 'api', 'us');

 INSERT INTO registry.model_approval (...)
 VALUES ...,
+  ('5eed0500-0000-4000-8000-000000000003', '5eed0400-0000-4000-8000-00000000000f', 'approved', '{internal,public}',
+   '5eed0100-0000-4000-8000-000000000001', pg_temp.seed_now()::date + 180, pg_temp.seed_now());
```

The comment above the resources gains a sentence: "Model C is Claude, in the US, approved for internal data only, like Model X." The owner is Model X's. `5eed0400-…-0f` and `5eed0500-…-03` are free on `develop` and on AURO-74's branch.

### Policy cases: `demo/northwind/cases.yaml`

Two cases after Scene 3's, which `cmd/authorizer`'s cases and parity tests run against the seed in `make check`:

```yaml
  - name: internal data goes to Model C
    principal: agent:intake-agent
    action: invoke
    resource: model:model-c
    data_classes: [internal]
    expect: allow
    reason_code: allowed
    rule: intake-agent-uses-models

  - name: personal information meant for Model C goes to Model Y
    principal: agent:intake-agent
    action: invoke
    resource: model:model-c
    data_classes: [pii]
    expect: allow
    reason_code: routed
    routed_to: model:model-y
    rule: pii-to-approved-model
```

"a model nobody registered is denied" keeps `model:model-z`.

### Approved list: `demo/northwind/resources/models.yaml`

`claude-sonnet-us` names the model the gateway pins: `family: claude-sonnet-5.5` and `version: claude-sonnet-5-5`, in place of `claude-sonnet-4.5` and `"2025-09-29"`. Its key and its display name, "Claude Sonnet (US)", stay as they are, because AURO-73's locked "the Northwind file loads" wants that key (`tests/acceptance/auro-73-approved-models/load_test.go:21`). It stays one of three models.

### Deploy: `deploy/compose/coolify.uat.yaml` and `coolify.uat.env.example`

```diff
-      ANTHROPIC_API_KEY: ${ANTHROPIC_API_KEY:?set to the placeholder, because UAT calls no Anthropic model}
+      ANTHROPIC_API_KEY: ${ANTHROPIC_API_KEY:?set to Northwind's Anthropic key on auro-uat, or the placeholder where no Model C call is made}
```

The example keeps `change-me`, with a comment that `auro-uat` holds the real key. `scripts/check-coolify-files.sh` compares resolved values, so the message doesn't count as a difference from `coolify.yaml`.

### ADR: `docs/adrs/adr-036-serve-a-us-model-for-internal-and-public-data-on-the-demo.md`

A new ADR, added to `docs/adrs/README.md`. ADR-035 is AURO-20's. It records:
- **The context:** ADR-010's "Standard deployments in Canada East" for the demo's models.
- **The decision:** the demo may also serve one model hosted outside Canada, through its provider's own API with a key held as ADR-010's demo secrets are. That model is approved for `internal` and `public` data only, and a call labelled `pii` is moved to a Canadian model by rule.
- **The consequences:**
  - The route depends on the caller's label, its `x-auro-data-classes` header, and Auro doesn't read the prompt. An unlabelled prompt that holds personal information would reach the provider in the US, so the demo sends that model only Northwind's fictional data.
  - The provider sees the prompts it's sent in the US.
  - Its key is a secret to rotate.
  - Its model versions retire on the provider's schedule.

It amends ADR-010 for the demo only, and leaves client production, ADR-020 and its Key Vault rule as they are.

## Decisions

### 1. A third key, not a new backend for an existing one

Model X keeps OpenAI and Model Y keeps Azure, so scene 3, the seeded week and every rule stay as they are. Claude gets its own key, approval and decision rows, so the Audit trail shows Claude calls as their own model.

### 2. `model-c`, "Model C"

The same pattern as the other two, with no vendor name in a key, a display name or a rule (ADR-009). Kasun chose "Model …" over "Claude Sonnet" as the display name on 2 Dec. He then chose `model-c` over `model-z`, which is the stock unregistered model (Context). The provider and the model id are in `registry.model`, which is where a vendor's name belongs.

### 3. Approved for `internal` and `public`, in the US

Model C matches Model X's residency and approval, and the list's `claude-sonnet-us` entry. A call labelled `pii` is moved to Model Y by the existing `pii-to-approved-model` rule, as Model X's is, and no rule changes.

The label is the caller's: `internal/extauthz` reads the `x-auro-data-classes` header and strips it before the upstream, and nothing in the gateway reads the prompt. So an unlabelled prompt that holds personal information reaches Claude. Model X works the same way, but UAT's OpenAI key is a placeholder, so nothing has left Canada until now. UAT holds only Northwind's fictional data, and ADR-036 records the limit. Serving Model C on the demo at all is ADR-036's decision (decision 8).

### 4. Claude Sonnet 5.5, then called for real before the tests

The model is **Claude Sonnet 5.5, `claude-sonnet-5-5`, family `claude-sonnet-5.5`**. Thahsan picked it in the plan review on 2 Dec:
- It keeps the list's `claude-sonnet-us` key, which AURO-73's locked "the Northwind file loads" wants.
- It's half Claude Opus 5.5's price: $2 and $10 per million tokens against $4 and $20.
- Both refuse a forced `tool_choice` and think by default, so the gateway risk is the same either way.

The gateway sends one id and never an alias that can move, like the dated `gpt-4o-2024-11-20`. Current Claude ids name one fixed version with no date suffix, so `claude-sonnet-5-5` is itself the pin. Sonnet 4.5, which the approved list names, retired on 30 Nov 2026.

Current Claude models differ from what AURO-7's stub answered:
- they refuse a forced `tool_choice` with a 400
- they refuse a non-default `temperature` with a 400, which many Chat Completions clients send
- they run adaptive thinking by default, so replies can hold `thinking` blocks
- they can stop with `refusal`

So before `/tests-from-plan`, a throwaway live check runs through the pinned gateway image with the real key: the plain, streamed and tool requests of `deploy/compose/README.md`'s "Check the hosted routes", and the plain request with `"temperature": 0.2`. It uses a throwaway copy of `config.yaml` whose `target-model-x` references `anthropic` and `claude-sonnet-5-5`, as AURO-7's "four backends" scenario does. Each answer goes into `deviations.md`. The tool request uses `tool_choice: "auto"` with a prompt that asks for the tool. That's how `model-gateway`'s walkthrough sends it to Model C.

### 5. UAT's call comes from inside `auro-uat`'s network, and the token never touches a command line

The model route has no domain on UAT, and this change doesn't give it one. The walkthrough runs these steps:

1. **Get the token.** On the laptop, from the repo root, the intake agent's token comes from the walk's own certificate. That's a certificate task 3.3 adds to the intake agent app, expiring within a day, not AURO-122's fallback, which expires on 7 Dec. Its private key is in Vaultwarden and under `~/.config/auro/`, mode 600, only, and it's deleted after the walk. The token comes from azure-identity's `CertificateCredential` in the repo's uv environment, with the other settings `python/intake-agent/README.md` names. It goes into a shell variable and is never echoed or written to a file.
2. **Send it to the VM.** It's piped on stdin over `ssh` to a Python process in the `connect` container on `auro-uat`'s network, which reads it from stdin. So it's never on a command line, in shell history or in the VM's process list.
3. **Make the calls.** That process sends the say-hello request to `http://agentgateway:4000/v1/chat/completions`, then the same with `x-auro-data-classes: pii`. It prints only each status, the response's `model` and the reply's first 40 characters.

The exact commands go in `WALKTHROUGH.md`'s new beat (task 1.9). `deploy/entra/README.md` records the walk's certificate (task 1.10).

### 6. The key lives in Coolify and Vaultwarden

The real Anthropic key goes on `auro-uat` in Coolify, marked secret, with a copy in Vaultwarden. ADR-010 holds the demo's secrets that way. It goes nowhere else: not the repo, the ticket, a commit or a log. Whose Anthropic account it comes from is open (task 0.2).

### 7. Direct commits, no sub PRs

The change is about 220 changed lines: the ADR, config, seed, cases, the approved list, two compose messages and docs. So it's committed on the feature branch and goes to `develop` in one final PR, after the locked tests.

### 8. An ADR for a demo model outside Canada

ADR-010's demo column puts every model in Canada East. Rather than leave the plan at odds with it, ADR-036 records the exception and its limits: `internal` and `public` only, `pii` moved by rule, and the key as a demo secret. Client production is unchanged.

## Data changes

The seed only: one resource, one model row and one approval. No migration, no schema change and no backfill. A database gets Model C from its next reset or `make db-reset`. Rolling back is the seed without those rows and a reset. Nothing else references them, and the decision rows a walkthrough writes go with the reset.

## Test strategy

- **The live check (task 0.3):** `claude-sonnet-5-5` through the pinned gateway, before the locked tests are written. Its answers decide whether the gateway's translation is good enough as it is (see "Stop and amend").
- **Locked, written by Thahsan with `/tests-from-plan`:**
  - The parsed config files: "the models are listed" and "the routes".
  - The end-to-end stack: "the shipped routes", "Model C is allowed", "a call to Model C is moved", "an unknown model" with Claude's id, and "a target by name".
  - The seed: "the seed's row", "no rule names it" and "the approved list names it".
  - The seeded rules: "the intake agent calls Model C" and "personal information goes to Model Y".
  - "UAT's key stays out of the repo".
- **Earlier locked tests this change outdates:** AURO-7's `routes_test.go` and AURO-8's `decisions_test.go` each want exactly `model-x` and `model-y`. They aren't edited. CI runs only the final PR's own suite, because a later change may rightly alter what an earlier one locked (ADR-008). This change's deltas restate both scenarios.
- **Unit tests in `make check`:**
  - `cmd/authorizer`'s cases and parity tests run the two new `cases.yaml` cases against the seed.
  - `internal/models`' tests still load three models from `models.yaml`.
  - `internal/db`'s seed tests load the seed.
  - No Go or Python code changes.
- **Walkthrough, by a person:**
  - On a laptop: `repo-scaffolding`'s say-hello for `model-c`.
  - On UAT, after the deploy and a reset: "a call to Claude on UAT" and "personal information on UAT".
  - The live Anthropic calls in "Check the hosted routes", now to `model-c`, with the tool request on `auto`.

## Non-functional requirements

- **Performance:** no change on the request path beyond one more conditional target per virtual model. The gateway's p95 doesn't move. Claude's own latency is the provider's.
- **Security:** the key reaches the gateway only as an environment variable (`model-gateway`, "Every hosted provider names its credential"). There's no `baseUrl` or override. The caller's token never reaches Anthropic, as AURO-7 tested. UAT's walkthrough token never appears on a command line, and its certificate lives a day and is deleted after the walk (decision 5).
- **Privacy:** Model C isn't approved for `pii`, and a call labelled `pii` moves to Model Y in Canada East (ADR-020). Auro reads the caller's label, not the prompt, so an unlabelled prompt goes to Model C in the US as it is. The demo sends Model C only Northwind's fictional data, which ADR-036 records. The decision log holds metadata only (ADR-022).
- **Accessibility:** N/A, no UI change.

## Rollout and rollback

1. The locked tests pass, then the final PR merges into `develop`.
2. The tech lead cuts a frozen branch that carries it. Before the deploy, the real key goes on `auro-uat` in Coolify.
3. Deploy UAT from the frozen branch, then restart `agentgateway` once the Authorizer is healthy, as after every release.
4. Reset UAT, so the registry gets Model C. The reset's printed counts set a new step 16 baseline: one more `registry.resource`, `registry.model` and `registry.model_approval` row. Record it on AURO-210.
5. Add the walk's day-long certificate to the intake agent app, walk the two UAT scenarios, then delete the certificate. Record the result on AURO-210.

**Rollback:**
- **Claude only:** put `change-me` back on `auro-uat` and redeploy. Calls to `model-c` then fail at Anthropic, and every other route is untouched.
- **The whole change:** revert it on `develop`, then cut, deploy and reset. The ADR stays, marked superseded, if the decision is reversed.

## Observability

- **The decision log.** Each call is a `gateway` decision on the resource keyed `model-c`, or routed to `model-y`, and it shows in `/decisions` as Model C. The Overview's summary counts it with the others.
- **The gateway's own log.** Its request lines name the caller by issuer and client, never the person (ADR-022). A key Anthropic refuses shows as the upstream's 401 on `model-c` calls only.
- **Within an hour,** a failure shows as a `model-c` call answering 401 or 5xx while `model-y` answers 200. The walkthrough's two UAT calls check exactly that.

## Risks

- **The gateway's translation of a current Claude reply.** agentgateway v1.7.0 was tested against a stub, not against a model that returns `thinking` blocks or a `refusal`, or that refuses a `temperature` it passes on. The live check (task 0.3) finds out before any code.
- **The walk's credential.** AURO-122's fallback certificate expires on 7 Dec, so the walk gets its own, a day long (task 3.3). If it isn't deleted after the walk, it expires within the day anyway.
- **The pinned model retires.** Anthropic retires model versions on a published schedule, as it did Sonnet 4.5 on 30 Nov. The id is pinned, so a retirement fails `model-c` calls rather than moving them to another model. Picking a new model is then a change to the config, the seed and the approved list.
- **No Anthropic account or key by the CMHC build.** Then Model C is registered and routed, but its calls fail on UAT. The walkthrough's UAT step would be recorded as blocked rather than passed.
- **The reset.** UAT gets Model C only from a reset, which wipes the demo's runs. So it waits for a moment the demo can take it, and it needs the new step 16 baseline.
- **DAE.** A `model-c` call there gets Anthropic's refusal of the placeholder, like any other DAE call before its keys are set.

## Clashes

- **AURO-74 (Sabesan, `SharedRules-Plan`, #513)** changes only comments in `demo/northwind/seed.sql` and `demo/northwind/cases.yaml`, naming the packs' new paths. A textual conflict is possible near the model inserts and the Scene 3 cases, and whoever lands second keeps both sides. Sabesan confirmed on 2 Dec that the two Model C cases decide the same under AURO-74: `intake-agent` is inside the starter's scope, and `approved-models` has no scope and stays pinned.
- **AURO-149 (Kishon)** names `coolify.uat.yaml` in its plan. Its branch doesn't change the file yet, and its plan doesn't touch the gateway's service.
- **AURO-64** is archived on `develop` since 16 Nov. Its branch is stale, so it isn't a clash.
- **AURO-20 (Thahsan)** holds ADR-035, so this change's ADR is 036.

## Stop and amend, specific to this plan

- The live check (task 0.3) fails in a way the config can't fix, such as a translation error on a plain or streamed request.
- A rule has to change or name Model C.
- Any Go, Python or Authorizer code needs to change.
- UAT's model route needs a domain.
- The ADR's limits change, for example Model C needs `pii`.

## I'm not sure about

Nothing beyond what's already open above (Kasun, 2 Dec): the account, the reset and DAE are under "Risks". The model was open until Thahsan picked it in the plan review (decision 4).
