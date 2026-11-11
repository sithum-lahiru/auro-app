# Design: AURO-7 model routes through the gateway

This design rests on three sets of evidence, all against agentgateway v1.7.0, the release AURO-5 pins:

- **The AURO-7 spike**, on the branch `AURO-7/mthahzan/Gateway-Spike` under `spikes/gateway/README.md`. It's cited by check number.
- **The checks of 10 Nov 2026**, listed under "Checked against v1.7.0" below. They ran the pinned image against a stub upstream with fake credentials, and cover what the spike never ran.
- **The Azure check of 10 Nov 2026**, listed under "Checked against Azure" below. It ran the pinned image against a real Azure OpenAI resource, on a free trial subscription.

## Interfaces

No TypeSpec or `.proto` change. Other tickets build on three things: the endpoint, the model names and the variables.

### What a caller sees

```
agent ─► agentgateway:4000 /v1/chat/completions ─┬─► model-x ─► OpenAI, US                  shipped
                                                 ├─► model-y ─► Azure OpenAI, Canada East   shipped
                                                 └─► model-x, model-y ─► ollama:11434        laptop
```

The caller sends a Chat Completions request with no credential, and `model` picks the route:

| `model` | Shipped file | Laptop file |
|---|---|---|
| `model-x` | Provider `openai`, model `gpt-4o-2024-11-20` | Provider `local`, the model named by `OLLAMA_MODEL` |
| `model-y` | Provider `azure`, deployment `gpt-4o` | Provider `local`, the model named by `OLLAMA_MODEL` |

These are the seed's registry keys: `model-x` is `gpt-4o` on `openai` in the US, approved for internal and public data, and `model-y` is `gpt-4o` on Azure, approved for personal information too. Any other name gets HTTP 404 with `error.code` `model_not_found` and reaches no upstream, including the local model's own name. The wildcard route AURO-5 added goes away. `GET /v1/models` lists the two names.

### The config's shape

Every field below is in v1.7.0's schema, and the checks of 10 Nov ran each one.

```yaml
# config/agentgateway/config.yaml, the shipped file
config:
  storage:
    mode: readOnly
gateways:
  default:
    port: 4000
llm:
  providers:
    - name: openai
      provider: openAI
      params:
        apiKey: ${OPENAI_API_KEY}
    - name: anthropic
      provider: anthropic
      params:
        apiKey: ${ANTHROPIC_API_KEY}
    - name: azure
      provider: azure
      params:
        azureResourceName: ${AZURE_OPENAI_RESOURCE}
        azureResourceType: openAI
  models:
    - name: model-x
      provider:
        reference: openai
      params:
        model: gpt-4o-2024-11-20
    - name: model-y
      provider:
        reference: azure
      params:
        model: gpt-4o
```

`config.local.yaml` has the same `config`, `gateways` and model names. Its `llm.providers` is one entry, and both models reference it:

```yaml
frontendPolicies:
  tracing:                    # as AURO-5 set it
    host: otel-collector:4317
    protocol: grpc
    randomSampling: "true"
llm:
  providers:
    - name: local
      provider: ollama
      params:
        baseUrl: http://ollama:11434/v1
  models:
    - name: model-x
      provider:
        reference: local
      params:
        model: ${OLLAMA_MODEL}
    # model-y is the same
```

Neither file sets `frontendPolicies.http.maxBufferSize`. Decision 8 says why.

### Variables

Each compose file passes these to `agentgateway`, each as `${VAR:?message}`. agentgateway expands variables across its whole file. An unset one stops the start, naming the variable. An empty one loads and sends no credential, so the compose check is what refuses an empty value.

| Variable | For | Laptop | DAE | Secret |
|---|---|---|---|---|
| `OLLAMA_MODEL` | The local model both laptop routes use. `ollama-pull` reads it too, as it does today | Yes | | No |
| `AGENTGATEWAY_SESSION_KEY`, passed as `SESSION_KEY` | Encrypting MCP session IDs. 32 bytes of hex | Yes | Yes | Yes |
| `OPENAI_API_KEY` | `model-x` | | Yes | Yes |
| `ANTHROPIC_API_KEY` | The `anthropic` provider, which no registered model uses yet | | Yes | Yes |
| `AZURE_OPENAI_RESOURCE` | The Canada East resource's name | | Yes | No, but it's a tenant's, so it's never in the repo |
| `AZURE_TENANT_ID`, `AZURE_CLIENT_ID` | The Entra app that calls Azure (ADR-020) | | Yes | No, the same |
| `AZURE_CLIENT_SECRET` | That app's secret | | Yes | Yes |

That's two on a laptop and seven on DAE. `deploy/.env.example` gains only the session key, as 64 zeros, because a value that isn't hex stops the start. `coolify.env.example` holds a placeholder for each of DAE's seven: a `change-me-` value for each provider value, and 64 zeros for the session key, because the locked tests start the gateway with that file's values. DAE generates its own session key with `openssl rand -hex 32`, and keeps the six provider placeholders until AURO-8 (decision 7).

### Where each file runs

| | Laptop | DAE |
|---|---|---|
| Config | `config.local.yaml`, mounted read-only | `config.yaml`, inside `auro-agentgateway` |
| Image | agentgateway v1.7.0 by digest | `FROM` that digest, plus the file |
| Address | `127.0.0.1:4000` | `agentgateway:4000` on the compose network, with no domain |
| Backends | Ollama for both names | OpenAI and Azure, with placeholder credentials until AURO-8 |
| Traces | With `OBSERVE=1` | None yet |

## Decisions

### 1. A route is named by its registry key

`docs/data-model.md` says the gateway routes to a `model` row and never to a bare name, and ADR-031's route rules carry `@route_to("<model key>")`. AURO-18's decision 5 takes the body's `model` as `registry.resource.key`, and answers a reroute with another key. So the gateway's names are the registry's: `model-x` and `model-y`, the only models the seed registers. When AURO-8 wires the Authorizer, nobody's calls change.

AURO-73's Northwind keys get routes when R-003 registers them. If they replace the seed's keys, the gateway's names change with them, one line per model in each file.

### 2. A hosted model pins a dated version

A provider's silent update is a new model (`docs/data-model.md`). So `model-x` asks OpenAI for `gpt-4o-2024-11-20`, the seed's family on the seed's provider. `model-y` asks Azure for deployment `gpt-4o`, a Standard deployment of `gpt-4o` 2024-11-20 in Canada East (ADR-020). The seed says Canada Central for `model-y`, which AURO-63 fixes.

On Azure a deployment's name doesn't pin its version. Its version upgrade policy does. Created with the default, a deployment moves to a new default version within two weeks of Microsoft naming one. The trial's deployment came out as `OnceNewDefaultVersionAvailable`, and the CLI can't change the policy afterwards. So `model-y`'s deployment is created with `NoAutoUpgrade`, which keeps it on 2024-11-20 until that version retires on 14 Apr 2027. AURO-62 creates it, and its UAT check confirms the response's `model` is `gpt-4o-2024-11-20`.

### 3. Providers are declared once, and a model points at one

Each provider is configured once, with its credential, under `llm.providers`, and each model names one with `reference`. That's how the ticket's four backends are each two lines away: pointing `model-x` at Anthropic changes its `reference` to `anthropic` and its `params.model` to `claude-sonnet-4-5-20250929`, and nothing else. On a laptop, `local` serves the model named by `OLLAMA_MODEL`, which `deploy/.env.example` sets to `qwen2.5:0.5b`. The checks of 10 Nov switched `model-x` between OpenAI, Anthropic, Azure and Ollama this way. Anthropic is declared and tested, and no registered model points at it.

### 4. Two files, checked against each other

The shipped file can't hold the Ollama provider or the tracing block. DAE has neither service, and DAE's stack joins Coolify's predefined network, where a host called `ollama` or `otel-collector` might be another resource's. A laptop gets its own file, where both names reach Ollama, so `make up` and AURO-8's walkthrough need no provider credential.

They differ in three places only: the laptop's tracing block, `llm.providers`, and each model's `provider` and `params`. A locked test removes those three, then the laptop's `frontendPolicies` if that leaves it empty, and compares the rest, which holds the names, the storage mode, the gateway and every policy AURO-8 adds. `auro-realm.json` and `auro-realm.dae.json` already work this way.

### 5. A thin image carries the shipped file

`deploy/agentgateway/Dockerfile` is the pinned upstream image, the build labels `deploy/keycloak/Dockerfile` sets, `COPY config/agentgateway/config.yaml /config.yaml` and `CMD ["-f", "/config.yaml"]`. It builds through `make image-agentgateway` as `auro-agentgateway`, beside `auro-keycloak` in `DAE_IMAGES`. It isn't a shipped image: how a client deployment gets its gateway config isn't decided yet. So `DAE_IMAGES`'s comment changes to say the list holds images only Type B's own environments run, DAE and UAT, and `make images` still builds seven. DAE already gets its config this way: Keycloak's realm and the registry's issuer file are both inside images. A rollback by `IMAGE_TAG` then takes the config back with it. The image holds variable names and no secret.

Dependabot doesn't watch this Dockerfile. It would move the Dockerfile's digest and leave `compose.yaml`'s, and ADR-018 wants an agentgateway upgrade tested. The pin moves by hand, in all four places at once. That's a gap against ADR-006, which wants every pin watched, until the follow-up ticket closes it.

### 6. Every hosted provider names its credential, and Azure uses the default chain

- **API keys.** The `openai` and `anthropic` providers set `params.apiKey` from a variable. OpenAI then gets the key as a bearer token, and Anthropic as `x-api-key` with no `Authorization` header. A caller's own `Authorization` header is replaced. In the checks, a model with no `apiKey` and a `baseUrl` sent no credential and passed the caller's header on, so no hosted provider goes without one.
- **Azure.** The `azure` provider sets no `baseUrl` and no `auth` block, which gives `DefaultAzureCredential`. With `AZURE_TENANT_ID`, `AZURE_CLIENT_ID` and `AZURE_CLIENT_SECRET` set, it tries the client secret first: Entra refused the fake tenant by name, and the caller got HTTP 500 "backend authentication failed". That's DAE's path (ADR-020), and the secret is read from the container's environment, never expanded into the file. It worked against real Azure on 10 Nov ("Checked against Azure"). A `baseUrl` drops this chain (spike, check 6), so no hosted provider sets one.
- **Managed identity isn't proven.** The chain reaches it only where the metadata service answers, so it can't run off Azure. UAT's VM has two user-assigned identities (AURO-62), and nothing here shows the chain picking the gateway's from `AZURE_CLIENT_ID`. If it can't, UAT needs an `auth.azure.explicitConfig.managedIdentity` block with the identity's client ID. That's for AURO-62 and AURO-8 to prove before UAT runs the gateway.

### 7. DAE holds placeholder credentials until AURO-8

Until AURO-8, the gateway answers anyone who can reach it. On DAE it gets no `ports`, no domain and no proxy label, and only its own service carries the credential variables. That keeps the internet out. It doesn't keep out other resources on Type B's Coolify host: `auro-dae` has Connect To Predefined Network on (`docs/DEPLOYMENT.md`, step 5), and Coolify's docs say that option is for reaching "resources on the selected Coolify destination". They don't say what else is on that network, or whether every service joins it.

So the six provider values stay placeholders on DAE in this change. Whoever reaches the gateway gets a provider's refusal, which costs nothing and exposes nothing. Real credentials go in with AURO-8, when every call needs a valid token and the Authorizer's allow. The session key is generated, because a placeholder there would leave MCP session IDs readable.

The DAE walkthrough still records which networks the container joined and whether another resource reaches ports 4000, 15000, 15020 and 15021, because the same exposure applies to AURO-18's port (its decision 3) and to AURO-8's real credentials.

It also records what `agentgateway` resolves to from `connect`. Coolify's docs say names on the predefined network "can be prefixed to prevent collisions". Nothing on DAE calls a service in its own stack by name yet, so this would be the first. If the name doesn't resolve to the gateway's own container, that's a stop and amend, and the same goes for AURO-18's and AURO-76's `authorizer:9090`.

### 8. Each unsafe default is set by the ticket that adds its block

The spike's hardening checklist has 17 rows. This is where each lands:

| Lands | Rows |
|---|---|
| Here | `config.storage.mode: readOnly`. `SESSION_KEY` from a secret. Admin on localhost, with 15020 and 15021 unpublished. A credential on every hosted provider, and no host override. `frontendPolicies.tracing`, not `config.tracing`. The image pinned by digest, with the config loaded by that release in a test |
| AURO-8 | `jwtAuth.mode: strict`, with one provider per deployment, whose issuer, key set URL and audience come from variables. `extAuthz.failureMode`, `requestTimeout` and `includeRequestBody.maxRequestBytes`. `frontendPolicies.http.maxBufferSize`. No `extAuthz.cache`. Concrete models `visibility: internal` behind the names callers use. ExtMcp `failClosed` with one MCP target per route. A `route` no target matches fails the call, in place of the spike's Canadian model as the last target |
| AURO-18 | The Authorizer's 16 MiB receive limit, and denying a call that lacks any of the four identity values |

**The safe fallback changed.** The spike made the Canadian model the last conditional target, with no `when`, so a missing or failed `route` landed on the model approved for personal information. AURO-18's contract replaces that: a call whose `route` matches no target fails, because otherwise the call and its decision record would name different models (decision 9).

**The buffer limit moved.** The spike set `maxBufferSize` because a gateway-level `extAuthz` reads the body before model processing, where the default is 2 MiB. Without `extAuthz`, a model request already gets 32 MiB: a 20 MiB body passed and a 33 MiB one got 413. Setting 16 MiB lowered that, and the 20 MiB body got 413. So this change leaves it alone, and AURO-8 sets it with the block, knowing it caps model requests too.

**Routing on the Authorizer's answer waits for the Authorizer.** A virtual model picks its target from `extauthz.route`. With no Authorizer, every request would fall to the last target, so this change keeps plain models.

### 9. What AURO-8 builds on

AURO-18 fixes the Authorizer's side in its design's "What AURO-7 builds against", which AURO-8 inherits. In short:

- **The server.** `authorizer:9090`, plain gRPC, never published. It serves `envoy.service.auth.v3.Authorization/Check` with a 16 MiB receive limit.
- **The block.** The spike's: `host: authorizer:9090`, `protocol: {grpc: {}}`, `failureMode: deny`, `includeRequestBody.maxRequestBytes: 8388608` and `policies.http.requestTimeout: 500ms`. `maxBufferSize` goes with it, at least 8 MiB and no more than 32 MiB.
- **Identity.** A `metadata` entry puts `auro_issuer`, `auro_subject`, `auro_obo_issuer` and `auro_obo_subject` under `filter_metadata["auro"]`, from AURO-8's claims: `auro_issuer` from `jwt.iss`, `auro_subject` from `jwt.azp`, and the person's two as empty strings until D-003. All four are always there, and the last two are empty strings when the token carries no person. v1.7.0 drops a failing expression without a word.
- **Names and routes.** Callers keep asking for `model-x` and `model-y`. Each becomes a virtual model over internal targets, with one target for every registered key, routed on `extauthz.route`, and a `route` no target matches fails the call instead of falling through.
- **Headers.** `x-auro-data-classes`, `x-auro-purpose` and `x-auro-approval-token` never reach a model. The Authorizer asks with `headers_to_remove`, and if v1.7.0 ignores that, each model's `requestHeaders.remove` strips them, which the checks of 10 Nov showed working.
- **Answers.** Every block is HTTP 403 with an OpenAI-style error body. Only `allow` lets a call through.

Two things AURO-18 left open are decided here:

- **The timeout is 500 ms.** Thahsan chose it on 10 Nov 2026. It's the spike's value and 10 times the Authorizer's 50 ms p95 budget, so a hung Authorizer holds an agent for half a second at most before its 403. AURO-76's client waits 2 s, but that's Connect's batch path, where no caller is waiting.
- **No `extAuthz` on an MCP gateway.** AURO-18's adapter refuses a request with no `model`, and tool calls are decided through ExtMcp (AURO-25).

AURO-18's task 0.3 sends AURO-8 four results from v1.7.0: how the `metadata` entry is spelled, how an expression yields an empty string, whether `headers_to_remove` is honoured, and where a call goes when `route` matches no target. AURO-8 also checks a fifth: with each model's `requestHeaders.remove` in place, `extAuthz` still receives `x-auro-approval-token`. A strip that ran first would leave every approved retry pending, which is the ordering AURO-25's design raises for MCP.

Three more findings pass to AURO-8:

- A literal `$` in a CEL expression is expanded as a variable (spike).
- Headers the Authorizer adds on an allow reach the model provider (spike).
- Every other header a caller sends reaches the provider too, except the credential the gateway sets.

### 10. ADR-018's sentence changes in the plan PR

ADR-018's Consequences said B-001's config sets all five defaults. It now reads:

> Several defaults are unsafe for us, so the config sets them explicitly, each in the ticket that adds its block: B-001 sets the session key and a credential on every hosted provider, with no overridden host, and B-002, which wires the gateway to the Authorizer, sets the JWT mode, the failure mode and the body limits.

Its Consequences also said neither Azure API had run against Azure. That line now reads, and the Decision's matching sentence says the same:

> Both Azure APIs, Chat Completions and Responses, ran through the gateway against Azure on 10 Nov 2026, with Entra's client-secret credential and key access off, on a test subscription's Global Standard deployment. A Standard deployment in Canada East hasn't run yet.

## Checked against v1.7.0

Run on 10 Nov 2026 with the pinned image, a stub upstream and fake credentials. The harness is throwaway and isn't in the repo.

| Question | Result |
|---|---|
| Providers declared once, models referencing them | `model-x` reached OpenAI, Anthropic, Azure and Ollama in turn, changing only its `reference` and `params.model`. An unreferenced provider loads. A model's `params` merge with its provider's |
| Anthropic's route | Chat Completions in, Messages out: `system` lifted out, `max_tokens: 4096` added when the caller sets none, `anthropic-version: 2023-06-01`. A plain call, a streamed call and a tool call each came back in the Chat Completions shape |
| Upstream paths | Azure `/openai/v1/chat/completions`. OpenAI and Ollama `/v1/chat/completions` when `baseUrl` ends `/v1`. Anthropic appends `/messages` to the base path, so `/v1/messages` when `baseUrl` ends `/v1` |
| `params.apiKey`, with a `baseUrl` | OpenAI got a bearer token, and Anthropic `x-api-key` with no `Authorization` header, even when the caller sent one. The default hosts weren't tried, because that calls the provider |
| No `apiKey`, with a `baseUrl` | No credential sent, even with `OPENAI_API_KEY` in the container's environment. The caller's `Authorization` header reached the upstream |
| An unlisted model, or an internal one asked for by name | 404, `model_not_found`, no upstream call. No `model` field: 400, `missing_model` |
| `GET /v1/models` | The public models' names in `data[].id`. An internal model isn't listed |
| An upstream 401 | Passed to the caller with the upstream's status and body |
| Body limit | Above, under decision 8 |
| `SESSION_KEY` | Absent: a warning, "no session key configured". Not hex: exit 1. 64 hex characters: no warning |
| A variable unset, or empty | Unset: exit 1, naming it. Empty: loads, and the provider sends no credential |
| Azure, default chain | Above, under decision 6. With nothing set it fails in about a second, and with fake values set in under half a second, both with HTTP 500 "backend authentication failed" |
| A provider's `defaults.auth` | A static key there reached the upstream for a model referencing that provider, with nothing on the model |
| The laptop file with no `ollama` or `otel-collector` host | Starts and serves. The local model answers 503 |
| A model's `requestHeaders.remove` | The three `x-auro-*` headers didn't reach the upstream. Other caller headers did |
| The log | No prompt, reply, key or tool argument after the model, streaming, tool and header calls. A request line holds the model, token counts, cost and the caller's address |
| The image, scanned as the deploy gate scans | No fixable CRITICAL or HIGH. The scan covered the OS packages; Trivy didn't list the gateway binary as a target |

None of this called a real provider. Live behaviour is the walkthrough's.

## Checked against Azure

Run on 10 Nov 2026 by Thahsan, with the pinned image and a gateway file shaped like `model-y`'s: the `azure` provider with no `baseUrl` and no `auth` block, so the default credential chain runs. The prompts were Northwind text. The script and file are throwaway and aren't in the repo.

The resource was on a free trial subscription Piyal set up for testing, which Azure caps at its $200 credit. That subscription is on Azure OpenAI's Free Tier, with no quota for `gpt-4o` of any kind, so the deployment was `gpt-4.1-mini` 2025-04-14 as Global Standard. The resource is in Canada East with key access off, and an Entra app holds Cognitive Services OpenAI User on it.

| Question | Result |
|---|---|
| The default chain with a client secret | Signed in to Entra, and the keyless resource accepted the token |
| Chat Completions | HTTP 200 with a reply, in three runs |
| Chat Completions, streamed | HTTP 200, chunks ending in `[DONE]`, with token usage on the last chunk |
| The Responses API | HTTP 200, with no output cap set |
| Azure's rate limit | HTTP 429 `rate_limit_exceeded`, passed to the caller with Azure's own status and body. The Free Tier let about every other call through, even 15 seconds apart |
| The gateway's log | Path, status and response model for each call. No prompt or reply |

It didn't prove `model-y`'s real deployment, `gpt-4o` as Standard in Canada East, where prompts stay in Canada. That runs on UAT, in Type B's subscription.

## Data changes

None.

## Test strategy

**Locked tests** (`/tests-from-plan`), in Go under `tests/acceptance/auro-7-llm-routes/`. They need Docker, no provider credential, and no network beyond pulling the pinned image. They work three ways:

- **Files.** They parse both config files, the Dockerfile and `compose.yaml`: read-only storage, the two files agree, one pin, every hosted provider names its credential, no host override in the shipped file, no laptop host in it.
- **Compose.** They run `docker compose config`, as AURO-67's `deploy_flow_test.go` does: a laptop's ports, a missing laptop value, no way in on DAE, only the gateway holds the credentials, a missing gateway value.
- **The real gateway.** `testcontainers-go` runs the image `compose.yaml` names beside a stub upstream that answers in each provider's own shape and records the path, the headers and the body. The suite also builds `auro-agentgateway` from the Dockerfile and starts it, so what DAE runs is run once.

**The stubbed gateway**, which the specs name, is that image running a copy of the shipped `config.yaml` with three changes, all in `llm.providers`. Each provider gets a `baseUrl` at the stub: ending `/v1` for OpenAI and Anthropic, and with no path for Azure. The `azure` provider gets a static key in `defaults.auth`, because a `baseUrl` drops Azure's default credential. And a fourth provider, `local`, is added at the stub ending `/v1`, as the laptop file's is. The models aren't touched, and the `apiKey` lines stay, so the stub sees the keys from the test's environment. The four-backend scenario then varies only `model-x`'s `reference` and `params.model` between runs, using the model IDs in decision 3.

That proves the names, the providers, the model IDs, the key wiring and the translation each way. It can't prove a real host or Azure's credential.

**CI and the deploy.** The SBOM scenario runs on the final PR. The gateway's-config scenario needs a PR that changes only `config/agentgateway/config.yaml`, so a throwaway draft PR does that after group 2 and is closed unmerged. The `deploy-flow` image scenario runs on the first deploy after the final PR merges, and its rollback scenario on the second, because only then does an earlier tag hold `auro-agentgateway`.

**Walkthroughs**, by Thahsan, each from a written script:

- **On a laptop**, before group 1's PR, from "Check the hosted routes" in `deploy/compose/README.md`, which group 1 writes. It runs the pinned image with `docker run --rm` on the shipped file, mounted read-only, with port 4000 published as `127.0.0.1:4001`, because `make up` holds 4000. Each variable is passed by name with `-e NAME`, never with its value on the command line, and the real values are exported in the shell for that run, as the spike did: OpenAI and Anthropic keys from Type B's accounts, which Thahsan supplies, so `.env` keeps no provider credential. The Azure values come from the trial subscription in "Checked against Azure". It holds the exact requests: a plain call, a streamed call and a call that forces one named tool, for `model-x` on OpenAI and on Anthropic, and for `model-y` on Azure. Anthropic runs from a scratch copy whose `model-x` references `anthropic`, and Azure from one whose `model-y` asks for the trial's deployment, `gpt-4.1-mini`, because the trial has no `gpt-4o` quota. The README shows both changes. The results go on the PR, naming any backend that couldn't be reached.
- **On DAE**, on the first deploy after the final PR merges, from "Adding the gateway to the running DAE" in `docs/DEPLOYMENT.md`, which group 3 writes. `deploy.yml` only runs from `develop`, so it can't run sooner. The request from the `connect` container is a Python one-liner, because its image has no `curl`. The results go on the ticket and AURO-8's.

**By hand before each sub PR:** the `repo-scaffolding` scenarios, which are the README's smoke test.

CI's `secret-scan` job is the placeholders scenario. There are no unit tests, because there's no Auro code.

## Non-functional requirements

- **Performance.** No Auro code is on the path. The spike measured the gateway's own p95 at under 0.25 ms against a stub. One request can hold up to 32 MiB in memory, which is the release's default.
- **Security.** The gateway checks no caller yet. A laptop binds it to `127.0.0.1`. DAE gives it no address and holds placeholder provider credentials, so nobody who reaches it can spend anything. Real credentials live only in the shell, for the laptop walkthrough. Storage is read-only, so what runs is what's in git.
- **Privacy.** The gateway logs and traces metadata, never a prompt or a reply (ADR-022), and a locked test looks for a canary in the prompt, the reply and the keys. A request's log line holds the caller's address. `model-x` processes in the US, so it's approved for internal and public data only, which the Authorizer enforces once AURO-8 wires it. A caller's headers reach the provider. Every test and walkthrough prompt is "Say hello" or Northwind text.
- **Accessibility.** N/A, because there's no UI.

## Rollout and rollback

- **Laptops.** Each developer adds `AGENTGATEWAY_SESSION_KEY` from `deploy/.env.example` to `.env`. Without it, everything that reads the compose file fails naming it: `make up`, `make down`, `make logs`, `make db-migrate`, `make db-reset` and `scripts/run-registry.sh`. The final PR's description says so, and Thahsan tells the team when it merges. A request now names `model-x` or `model-y`. The local model's own name gets 404, where it used to reach Ollama.
- **DAE.** Before the final PR merges, the seven values go into Coolify: the six provider placeholders as the example has them, and a generated session key. Without them `coolify.yaml` refuses to start, and the next deploy by anyone would fail. The first deploy builds nine images and starts `agentgateway` with no domain. Then the walkthrough.
- **UAT.** No change. AURO-62's allow-list carries `agentgateway`'s absence until AURO-8.
- **Rollback.** Revert the final PR and deploy, then check that the `agentgateway` container is gone, and stop it from Coolify's page if it's left running. Pinning `IMAGE_TAG` to a tag from before this change fails for the whole stack, because `auro-agentgateway` has no such tag. The rollback scenario in `deploy-flow` and the runbook's Rolling back section say so.

## Observability

On a laptop with `OBSERVE=1`, each call is a trace in Langfuse with the model, token counts and latency, as AURO-5 set up. On DAE there's only the gateway's log in Coolify until the collector gets there. Nothing alerts on a gateway that is down: it has no healthcheck, because its image has no shell, and `deploy-verify.sh` doesn't call it. Nothing is written to Auro's decision log, because no decision is made yet.

## Risks

- **High.** AURO-8 now carries the gateway's part of the demo: JWT, the wiring, the walkthrough and DAE's real credentials. It needs this change, AURO-18 and AURO-19 on `develop` first, and AURO-18 rates its own size as high risk against 26 Nov.
- **Medium.** `model-y`'s real deployment hasn't run: `gpt-4o` 2024-11-20 as Standard in Canada East. The Azure path is proven on a trial's Global Standard `gpt-4.1-mini` ("Checked against Azure"), and the Standard deployment runs on UAT, in Type B's subscription. The trial lapses 30 days after sign-up, around 10 Dec 2026, or when its credit is spent.
- **Medium.** The registry's keys may change. AURO-63, R-003 or AURO-73 could replace `model-x` and `model-y`, and the gateway's names follow in one line per model in each file.
- **Medium.** Nobody checks this change independently. On 10 Nov 2026 Thahsan waived ADR-008's review for AURO-7, AURO-8 and AURO-18, so Thahsan writes the plan, its locked tests and the code. The locked tests, the walkthroughs and `/self-review` are the checks left. CI's `approvals` job fails on any PR into the feature branch that only its author approved, as it did on #138, and the final PR says so.
- **Medium.** A caller's headers reach the model provider. An agent that puts a case number in a header sends it to the US on `model-x`. AURO-8 strips the three `x-auro-*` headers, and no rule yet says which others are allowed.
- **Low.** Anthropic's translation adds `max_tokens: 4096` when the caller sets none, so a longer reply is cut there. No registered model uses Anthropic yet.
- **Low.** Anthropic's translation is proven against a stub, not against Anthropic. The laptop walkthrough covers the live provider.
- **Low.** A fixable CRITICAL in agentgateway's image would fail every team's deploy, and we can only move the pin. Today's scan found none.
- **Low.** Coolify rewrites the compose file, and an empty entrypoint list didn't survive that (AURO-67). The image's `CMD` carries the flag, so `coolify.yaml` sets no command.

**If this is wrong, and how we would know.** Within an hour, a locked test fails or the smoke test fails on a fresh `.env`. On DAE, the first deploy fails on a value nobody set, or `agentgateway` shows restarting in Coolify. Within a week, AURO-8 can't add its blocks without changing what callers ask for.

## Stop and amend, specific to this plan

- `jwtAuth`, `extAuthz`, `extProc`, a virtual model, an MCP route or `frontendPolicies.http.maxBufferSize` in either file.
- A real provider credential on DAE, or a domain, a published port, a proxy label or an inbound API key for `agentgateway` there.
- `agentgateway` not resolving on DAE to its own container, from `connect`.
- `agentgateway` in `coolify.uat.yaml`, or AURO-62 on `develop` first without its absence allowed, which needs a delta to AURO-62's requirement.
- A route named by anything but a registry key.
- Anything in the image beyond the upstream image, the build labels, the config file and the `CMD`, or any Auro code on the model path.
- Moving the pin off v1.7.0. AURO-25 vendors `ext_mcp.proto` at that release.
- Another difference between the two config files beyond decision 4's three.
- A hosted provider that needs a `baseUrl` or an explicit `auth` block, such as a private endpoint.
- A fixable CRITICAL in the upstream image with no newer release to move to.

## Alternatives considered

- **One config file for every environment.** Rejected. DAE would list a local provider that can never answer, and would send its traffic and traces to host names it doesn't own.
- **Hosted targets on laptops too.** Rejected by Thahsan on 10 Nov. Every call meant to succeed would need real keys in `.env`, and AURO-8's 300-request walkthrough would be billed.
- **AURO-73's keys as route names.** Rejected by Thahsan on 10 Nov. Nothing registers them yet, so once wired the Authorizer would deny each one, and scene 3's reroute to `model-y` would find no target.
- **Mount the config on DAE from the repo.** Rejected. DAE gets config inside images today, and a mounted file wouldn't roll back with `IMAGE_TAG`.
- **Real keys on DAE behind the predefined network.** Rejected. Coolify's docs don't say what else is on it, and AURO-8 brings a real caller check within the sprint.
- **The wiring in this change, merging last.** Rejected by Thahsan on 10 Nov. Its identity values come from AURO-8's claims and its walkthrough needs AURO-8's client, so this change would wait for AURO-18, AURO-19 and AURO-8 with a branch open over two weeks.
- **Each provider's model written in full on each model, with no shared providers.** Rejected. Switching a backend would mean rewriting the model's whole entry, and a credential would appear once per model.

## I'm not sure about

From Thahsan, 10 November 2026, picked from the risks the first draft raised. The notes after each say what has changed since.

- **Coolify's shared network.** Whether "no domain and no published port" is enough. *Since then:* `auro-dae` has Connect To Predefined Network on, and Coolify's docs don't say what else is on that network. DAE keeps placeholder credentials until AURO-8, so here it only matters for what the walkthrough records.
- **The upstream image in the scan gate.** `auro-agentgateway` joins the gate that fails on a fixable CRITICAL, and we can't patch agentgateway's image, only move the pin. *Since then:* today's scan found none.
- **What the ticket's criterion means.** *Answered by Thahsan on 10 Nov:* the client asks for a registered name, and the four backends are each two config lines away from it (decision 3). Chamika wrote the criterion, and hears it on the plan PR.
- **Anthropic's translation.** *Since then:* a plain call, a streamed call and a tool call translated correctly against a stub. The live provider is still untested until the walkthrough.
