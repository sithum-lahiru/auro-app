# Design: AURO-8 the gateway checks its caller and asks the Authorizer

This design builds on two changes:

- **AURO-7**, on `develop` since 11 Nov (#178), and archived. Its decisions 8 and 9 hand this ticket the JWT check and the wiring, and its config files are the ones this design edits. They're the same on `develop` as on its feature branch after #159, which this plan was written against.
- **AURO-18's plan** (merged in #163, its code not on `develop` yet), whose "The gateway's check" and "What AURO-8 builds against" are the contract the wiring meets.

Its evidence is all against agentgateway v1.7.0, the release AURO-5 pins:

- **The AURO-7 spike**, checks 1 to 4 and 8, on `AURO-7/mthahzan/Gateway-Spike`.
- **AURO-7's checks of 10 Nov**, which cover the providers, the header strip and the body limit.
- **This plan's checks of 10, 11 and 13 Nov**, under "Checked on 13 Nov", "Checked on 11 Nov" and "Checked on 10 Nov".
- **v1.7.0's schema and source**, read at the tag.
- **Microsoft Learn**, for what an Entra token carries, on 13 Nov.

Task 0.2 ran on 11 Nov, and its results are under "Checked on 11 Nov". On 13 Nov Thahsan amended the plan to name the person an agent acts for, with each deployment naming its issuer's claims (decision 4), and task 0.5 checked both against v1.7.0 the same day.

On 15 Nov he moved the steps in the demo tenant and the gateway on UAT to AURO-122, because the tenant (AURO-78) wasn't ready. Decisions 12 and 14 still say what's built and set there, and AURO-122 does it.

## Context

After AURO-7, the gateway serves `model-x` and `model-y` on port 4000. It runs from `config.yaml` on DAE, baked into `auro-agentgateway`, and from `config.local.yaml` on a laptop, where both names reach Ollama. The files differ in three places: the tracing block, `llm.providers`, and each model's `provider` and `params`. DAE holds placeholder provider credentials. Nothing checks a caller.

After AURO-18, the Authorizer serves `envoy.service.auth.v3.Authorization/Check` at `authorizer:9090` on DAE, plain gRPC, never published. It reads identity only from four values under `filter_metadata["auro"]`, and blocks a call that lacks any of them. It answers an allow with `dynamic_metadata` `route`, a registry key. Until approvals exist, it answers `unavailable` to a call carrying an approval token, or one whose answer would be pending. It answers `invalid_request` to a call that names no model.

Keycloak's issuer is fixed by `KC_HOSTNAME` on laptops and DAE, so a token fetched inside the compose network still carries the public issuer. The realm has no client an agent can use, and the seed's `intake-agent` principal has no identity. UAT runs Entra and no Keycloak (AURO-62).

Demo 1 is one flow. Maya Chen uses the Applicant helper, a Copilot Studio agent in Teams, which calls the case system's tools over MCP through the gateway (AURO-114). The Applicant helper is a `vendor_agent`, and AURO-19's starter rule `vendor-agents-act-for-a-person` forbids a vendor agent unless `context.delegated` (AURO-106). So with no person on the call, every call is denied.

## Goals / Non-Goals

**Goals:** B-002's criterion and D-001's two gateway criteria, on laptops and DAE, and ready for UAT's values. The p95 through the gateway is recorded on AURO-8's ticket. AURO-18 closes its own p95 criterion with its `authorizer.latency` log.

**Non-Goals:** see proposal.md. At design level also: no CEL on the gateway beyond requiring the agent's claim and filling the identity values, and no change to which provider serves which target.

## Interfaces

No TypeSpec or `.proto` change. Other tickets build on the config, the variables, the identity values and the realm client.

### What a caller sees

```
agent ─► Keycloak or Entra: client credentials ─► token: aud auro-gateway, the agent's claim
agent for a person ─► the same issuer, for a person ─► token: the same, with the delegation and person claims

agent ─► :4000 /v1/chat/completions, Bearer <token>
          ├─ no token, bad token, wrong issuer or audience ─► 401
          ├─ valid, no agent claim ──────────────────────────► 403
          ├─ Authorizer down, slow or erroring ───────────────► 403, plain text "authorization failed"
          ├─ Authorizer: deny, or not decided ────────────────► 403, Auro's error body
          └─ allow, route <key> ─► target for <key> ─► provider, with no token and no x-auro-* header
```

`GET /v1/models` names no model, so the Authorizer refuses it with `invalid_request`. Thahsan chose that on 11 Nov: agents ask for `model-x` or `model-y` by name.

### The config's shape

The shipped file after this change. AURO-7's `config`, `llm.providers` and model IDs are unchanged. Task 0.2 ran this shape against v1.7.0.

```yaml
frontendPolicies:
  http:
    maxBufferSize: 16777216
  logging:
    remove: [jwt.sub, jwt.oid]
    add:
      auro.issuer: jwt.iss
      auro.subject: 'jwt["${AGENTGATEWAY_AGENT_CLAIM}"]'
gateways:
  default:
    port: 4000
    jwtAuth:
      mode: strict
      providers:
        - issuer: ${AGENTGATEWAY_JWT_ISSUER}
          audiences: ["${AGENTGATEWAY_JWT_AUDIENCE}"]
          jwks:
            url: ${AGENTGATEWAY_JWKS_URL}
    authorization:
      rules:
        - require: '"${AGENTGATEWAY_AGENT_CLAIM}" in jwt && jwt["${AGENTGATEWAY_AGENT_CLAIM}"] != ""'
    extAuthz:
      host: authorizer:9090
      protocol:
        grpc:
          metadata:
            auro: '{"auro_issuer": jwt.iss, "auro_subject": jwt["${AGENTGATEWAY_AGENT_CLAIM}"], "auro_obo_issuer": "${AGENTGATEWAY_DELEGATION_CLAIM}" in jwt && "${AGENTGATEWAY_PERSON_CLAIM}" in jwt && jwt["${AGENTGATEWAY_PERSON_CLAIM}"] != "" && !(has(jwt.idtyp) && jwt.idtyp == "app") ? jwt.iss : "", "auro_obo_subject": "${AGENTGATEWAY_DELEGATION_CLAIM}" in jwt && "${AGENTGATEWAY_PERSON_CLAIM}" in jwt && jwt["${AGENTGATEWAY_PERSON_CLAIM}"] != "" && !(has(jwt.idtyp) && jwt.idtyp == "app") ? jwt["${AGENTGATEWAY_PERSON_CLAIM}"] : ""}'
      failureMode: deny
      includeRequestBody:
        maxRequestBytes: 8388608
      policies:
        http:
          requestTimeout: 500ms
llm:
  models:
    - name: target-model-x
      visibility: internal
      provider:
        reference: openai
      params:
        model: gpt-4o-2024-11-20
    - name: target-model-y
      visibility: internal
      provider:
        reference: azure
      params:
        model: gpt-4o
  virtualModels:
    - name: model-x
      routing:
        conditional:
          targets:
            - when: extauthz.route == "model-x"
              model: target-model-x
            - when: extauthz.route == "model-y"
              model: target-model-y
    - name: model-y                          # the same two targets
```

agentgateway expands every `${...}` in the file when it loads it (spike). The CEL holds one only for the three claim names, so each deployment's names become string literals before any expression runs (task 0.5). The laptop file is the same, except AURO-7's three differences. Its two targets both reference `local`. Its tracing block gains:

```yaml
    attributes:
      auro.issuer: jwt.iss
      auro.subject: 'jwt["${AGENTGATEWAY_AGENT_CLAIM}"]'
    remove: [jwt.sub, jwt.oid]
```

### Variables

| Variable | Read by | Laptop and DAE | UAT, set by AURO-122 |
|---|---|---|---|
| `AGENTGATEWAY_JWT_ISSUER` | `agentgateway` | Set in the compose file to `${KEYCLOAK_PUBLIC_URL}/realms/auro`, defaulting on a laptop as `KC_HOSTNAME` does | `https://login.microsoftonline.com/<tenant>/v2.0` |
| `AGENTGATEWAY_JWKS_URL` | `agentgateway` | Set in the compose file to `http://keycloak:8080/realms/auro/protocol/openid-connect/certs` | `https://login.microsoftonline.com/<tenant>/discovery/v2.0/keys` |
| `AGENTGATEWAY_JWT_AUDIENCE` | `agentgateway` | Set in the compose file to `auro-gateway` | The gateway API app's client ID |
| `AGENTGATEWAY_AGENT_CLAIM` | `agentgateway`'s rule, log, span and identity values | Set in the compose file to `azp` | `azp` |
| `AGENTGATEWAY_PERSON_CLAIM` | The identity values | Set in the compose file to `sub` | `oid` |
| `AGENTGATEWAY_DELEGATION_CLAIM` | The identity values | Set in the compose file to `sid` | `scp` |
| `KEYCLOAK_INTAKE_AGENT_SECRET` | `keycloak`'s realm import | From `.env` or Coolify, secret | None, because UAT has no Keycloak |

On a laptop the Authorizer reuses `AURO_AUTHORIZER_LOGIN_PASSWORD`, which `make db-reset` already reads to create `auro_authorizer_login`.

### The identity values

| Value | From | Why |
|---|---|---|
| `auro_issuer` | `jwt.iss` | Keys the identity, with the subject |
| `auro_subject` | The agent claim, `azp` on both issuers here | The client the token was issued to. Decision 3 |
| `auro_obo_issuer`, `auro_obo_subject` | `jwt.iss` and the person claim on a person's token, and `""` on any other | The person an agent acts for. Decision 4 |

The MCP route's ticket passes the same four to its ExtMcp processor.

### The realm client

In both realm files, beside `auro-registry`:

```json
{
  "clientId": "intake-agent",
  "name": "Northwind intake agent",
  "enabled": true,
  "publicClient": false,
  "secret": "${KEYCLOAK_INTAKE_AGENT_SECRET}",
  "serviceAccountsEnabled": true,
  "standardFlowEnabled": false,
  "implicitFlowEnabled": false,
  "directAccessGrantsEnabled": false,
  "protocolMappers": [{
    "name": "auro-gateway audience",
    "protocol": "openid-connect",
    "protocolMapper": "oidc-audience-mapper",
    "config": {
      "included.custom.audience": "auro-gateway",
      "access.token.claim": "true",
      "id.token.claim": "false"
    }
  }]
}
```

### The Authorizer in the local stack

```yaml
  authorizer:
    build:
      context: ../..
      dockerfile: cmd/authorizer/Dockerfile
    pull_policy: build
    environment:
      DATABASE_URL: postgres://auro_authorizer_login:${AURO_AUTHORIZER_LOGIN_PASSWORD:?...}@postgres:5432/${POSTGRES_DB:-auro}?sslmode=disable
    healthcheck:
      test: ["CMD", "/authorizer", "-healthcheck"]
    depends_on:
      postgres:
        condition: service_healthy
```

`pull_policy: build` rebuilds it on every `make up`. `make up` runs `up -d --wait` without `--build`, and this is the stack's first service built from the checkout, so without it a laptop would keep running its first build.

No `ports`. The name is `authorizer`, as on DAE, so both config files use one address. `agentgateway` waits for `keycloak`. It depends on `authorizer` only as `condition: service_started` with `restart: true`. It doesn't wait for the Authorizer to be healthy, because a call while it's down fails closed. But Compose restarts the gateway when `make up` recreates the Authorizer or `docker compose restart authorizer` runs, because the gateway keeps the address it looked up (risks). A reproduction on Compose 5.3.0 showed both, and showed that `stop` then `start` and a plain `docker restart` restart no dependent.

## Decisions

### 1. The gateway checks the token, and the Authorizer decides

The gateway refuses a request without a valid token from its issuer, and one whose token names no client. Everything about which agent may do what is the Authorizer's. An agent the registry doesn't know passes the gateway, and the Authorizer denies it as `unknown_principal` and records it as observed.

**Rejected:** allow-lists of clients in CEL. That would be a second place where access is decided, with no record, against ADR-031.

### 2. One issuer per deployment, from three variables, with its claim names from three more

v1.7.0 fetches each provider's key set when it loads the config, and won't start if any fetch fails ("failed to load JWKS", exit 1, checked on 10 Nov). After that it refreshes every 15 minutes, keeps the last good set when a refresh fails, and retries after 15 seconds. UAT has no Keycloak, and a laptop or CI may not reach Entra. So each deployment lists the one issuer it can reach, and the provider's three fields come from variables. Thahsan chose this on 10 Nov, after first choosing both issuers everywhere. Because there's one issuer, its claim names are the deployment's too (decision 4).

The keys come from inside the compose network, and the issuer is the public URL that `KC_HOSTNAME` fixes. `agentgateway` waits for `keycloak` to be healthy. On UAT the gateway API app asks for v2.0 tokens (`requestedAccessTokenVersion: 2`), because a v1.0 token has another issuer and carries the client as `appid`, not `azp`.

**Rejected:**

- **Both issuers everywhere.** UAT can't start without Keycloak.
- **Both, with UAT trusting DAE's Keycloak.** UAT couldn't start while DAE's Keycloak is down.
- **A second config file for UAT.**
- **Inline key sets.** A rotation would need a release.

### 3. An agent is named by its token's client, from the deployment's agent claim

The agent is the client a token was issued to. Its claim is the deployment's `AGENTGATEWAY_AGENT_CLAIM` (decision 4). On both issuers here that's `azp`, which Keycloak's client-credentials tokens and Entra's v2.0 tokens carry, and which stays the agent on a person's token. It reads as `intake-agent` on Keycloak, and as the app's client ID on Entra: the intake agent app's, or the Applicant helper's connector app's.

This is interim, until D-003. ADR-012 puts each issuer's subject claim in its config, which `internal/identity` reads for people. The gateway can't read that file, so each deployment names its issuer's claims itself. If D-003 chooses differently, the claim map, the seed rows and the two identity-values requirements change.

### 4. Each deployment names its issuer's claims, and the person goes with both values or none

Thahsan chose on 13 Nov to name the person now, ahead of D-003, because Demo 1's flow is a vendor agent acting for Maya, and AURO-19 forbids a vendor agent that acts for no one. ADR-031 says the person comes from the token's delegation claim.

Which claims those are depends on the issuer, so the shipped file names none of them. Each deployment trusts one issuer (decision 2), and its compose file sets that issuer's claims beside the issuer's values. This is the translation layer:

| Variable | What it names | Keycloak: laptops, DAE | Entra: UAT |
|---|---|---|---|
| `AGENTGATEWAY_AGENT_CLAIM` | The client, which is the agent | `azp` | `azp` |
| `AGENTGATEWAY_PERSON_CLAIM` | The person, on a person's token | `sub` | `oid` |
| `AGENTGATEWAY_DELEGATION_CLAIM` | A claim only a person's token carries | `sid` | `scp` |

The shipped expression reads them as `"<name>" in jwt` and `jwt["<name>"]`:

```
"<delegation>" in jwt && "<person>" in jwt && jwt["<person>"] != "" && !(has(jwt.idtyp) && jwt.idtyp == "app")
  ? auro_obo_issuer = jwt.iss, auro_obo_subject = jwt["<person>"]
  : both ""
```

Both values sit under the one condition, so the gateway sends both or neither. The person claim has to be non-empty, as the `require` rule asks of the agent claim. Without that, a token with an empty person claim would send the issuer with an empty subject, which AURO-18 refuses as `invalid_request`. AURO-18 reads two empty strings as no person, both set as a person, and one alone as invalid. The three variables are required, with no default, so a deployment that forgets them doesn't start, and can't quietly use another issuer's names.

- **Entra: `oid`, not `sub`.** An Entra v2.0 token's `sub` is pairwise, so it differs for each app a person signs in to. `oid` is the person's object ID in the tenant. AURO-76 seeds the people's identities with exactly that: issuer `https://login.microsoftonline.com/<tenant>/v2.0`, which is a v2.0 token's `iss`, and the object ID as subject. The console's Entra issuer reads `oid` too (`config/identity/issuers.example.yaml`).
- **Entra: `scp`.** An app-only token carries an `oid` as well, the service principal's, so `oid` alone can't say there's a person. A user's token carries `scp`, its delegated permissions, and an app-only token doesn't (Microsoft Learn, "Secure applications and APIs by validating claims").
- **Keycloak: `sub` and `sid`.** A realm user's `sub` is the user ID the seed gives each person. A token from a user's session carries `sid`, and a service account's client-credentials token doesn't, carrying `client_id` instead (checked on 13 Nov on a laptop). So the intake agent's token sends no person on any deployment, and "the decision names the agent" still holds.
- **One fixed guard: `idtyp` `app`.** An Entra Agent ID token's app-only form carries `scp` as empty or `/`, with `idtyp` `app`. So a token that says it's an app's never names a person, whatever the map. On an issuer without `idtyp` the guard does nothing. The gateway app turns `idtyp` on for ordinary app-only tokens too (decision 14).

Task 0.5 ran the shipped expression against v1.7.0 under Entra's map, Keycloak's, and an Okta-like one that names the agent `cid` ("Checked on 13 Nov").

**Rejected:**

- **An Entra-shaped expression,** `has(jwt.scp) && has(jwt.oid)` with `jwt.oid`, which #230's first draft had. Every other issuer would need the shipped file changed.
- **Translating in the Authorizer,** through the issuer file the console uses (ADR-012). That's one mapping for both, and the better end state, but it's what AURO-18's decision 4 rejected, and it changes AURO-18's and AURO-25's four-value contract. It's D-003's to decide, after the demo.
- **Whole CEL fragments in variables.** Code in a deployment's environment, untested by the locked tests. Claim names are data.
- **Defaults for the three variables.** A deployment that forgot them would start with another issuer's names, and name no person, or the wrong one.
- **`sub` on Entra.** Pairwise, so it matches no seeded identity, and differs between the connector app and the console.
- **`scp` alone on Entra, or `idtyp == "user"`.** The first sends an Agent ID's service principal as a person. Entra leaves `idtyp` off a user's token unless the API asks for it with `include_user_token`.
- **Waiting for D-003, due 30 Nov.** Every Demo 1 call would be denied until then, four days after the freeze.

### 5. The caller is on every authenticated request's log line and span, and the subject and the person never are

v1.7.0's access log writes `jwt.sub` on every authenticated request (`telemetry/log.rs`). On a person's token, that's the person, or derived from them, which ADR-022 keeps out of logs. Both files remove it, and add `auro.issuer` and `auro.subject`, the latter from the agent claim. The laptop's tracing block does the same for spans. The ticket's "principal id" is the identity the Authorizer looks the principal up by, and it holds no personal information.

`jwt.oid` comes off both too. v1.7.0 doesn't write it by default (task 0.5), so this keeps a later release from adding Entra's person to every line. `sub` and `oid` are the two person claims the claim map uses. A deployment whose person claim is anything else adds it to both `remove` lists, as a stop and amend. The person reaches the Authorizer, which needs it, and nothing else.

**Rejected:** Auro's principal UUID on the trace. The gateway would have to read it back from the Authorizer's answer.

### 6. A token with no client is refused

In v1.7.0 the gateway's `authorization` rules run after `extAuthz` (task 0.2). So once the wiring lands, a valid token with no agent claim still reaches the Authorizer. But it reaches it with no identity values at all: the `auro` expression fails on the missing claim, and v1.7.0 drops the whole namespace. AURO-18 refuses a call that lacks any of the four values with 403 `invalid_request`, decides nothing and writes no row.

The `require` rule reads the agent claim's variable too. With `azp` written into it, an issuer whose agent claim is `cid` got 403 on every call, though the identity values were right (task 0.5).

The `require` rule stays, for two reasons:

- **Before the wiring.** It's what refuses such a token in group 2, when there's no `extAuthz` yet.
- **A second check.** It refuses the call even if the Authorizer ever let one through.

`require` rather than `deny`, because the schema warns that a `deny` that errors lets the call through.

### 7. The `extAuthz` block is AURO-18's, with a 500 ms timeout

The block is the spike's, with the Authorizer's address and the timeout Thahsan chose on 10 Nov (AURO-7's decision 9):

- `failureMode: deny`;
- `includeRequestBody.maxRequestBytes: 8388608`;
- `requestTimeout: 500ms`, above the Authorizer's own 450 ms deadline (AURO-18's decision 14). Taking it to 450 ms or under is a stop and amend, because the gateway would then block calls whose rows are written;
- no `cache`.

`frontendPolicies.http.maxBufferSize` is 16 MiB, the spike's value, inside AURO-7's 8 to 32 MiB. A body over 8 MiB gets 413 before the Authorizer is asked, so 8 MiB is the real limit. The Authorizer's receive limit is 16 MiB.

When the Authorizer is down, slow or erroring, the caller gets the gateway's own 403, with the plain-text body "authorization failed" (spike, check 3). Only a decided or refused answer carries Auro's error body.

### 8. Two virtual models over internal targets, with no fallback and no listing

Callers keep asking for `model-x` and `model-y`. Each becomes a virtual model with one conditional target per registered key, routed on `extauthz.route`. So a call to `model-x` that the Authorizer routes to `model-y` reaches `model-y`'s target. On a laptop both targets reach Ollama, so the move shows in the decision row's `routed_to_id`.

There's no target without a `when`. AURO-18 needs a `route` that matches nothing to fail the call, not fall through, because then the call and its record would name different models. Task 0.2 showed it does. A `route` that matches no target, or no `route` at all, gets HTTP 400 with `error.code` `virtual_model_no_matching_target`, and nothing reaches a model.

The gateway asks the Authorizer before it resolves the model (spike, check 8). So a request for an internal target by name gets 403 `unknown_resource`. A name that can't be a registry key, such as an Ollama model's with its `:` tag, gets 403 `invalid_request`, because AURO-89's contract refuses it before any lookup (the 14 Nov walk). `GET /v1/models` gets 403 `invalid_request` too. The targets are also `visibility: internal`, so nothing lists them.

A target can't share a name with a virtual model, so targets are `target-<key>`. AURO-7's requirement that every listed name is a registry key changes to say every public name is (task 7.1).

### 9. The three `x-auro-*` headers never reach a model

AURO-18 asks for them to be removed, with `headers_to_remove` on an allow. Task 0.2 showed v1.7.0 honours that. With it, none of the three reached the model. Without it, all three did. So no target strips them itself. The Authorizer still receives all three, `x-auro-approval-token` included, so an approved retry can be checked.

Task 0.2 also showed the fallback works if a later release stops honouring `headers_to_remove`. A target's `requestHeaders.remove` keeps the headers from the model, and `extAuthz` still sees the approval token.

Until approvals exist, a call carrying the token is answered `unavailable` (AURO-18), so it never reaches a model. The locked tests can only see the token's strip on an allowed call once approvals land.

### 10. The Authorizer runs in the local stack, and the seed gives it rules

Every `make up` builds it from `cmd/authorizer/Dockerfile`, so a laptop runs the checkout's Authorizer. It serves and denies on a database with no rules, and tries to build them every 5 seconds while it holds none. So the first `make db-reset` shows within 5 seconds. A later reset, while it already holds rules, shows within 5 minutes, or at once on a restart (AURO-18's decision 12).

### 11. Real provider credentials go on DAE last

AURO-7 keeps placeholders until every call needs a token and an allow. DAE keeps its realm and its data across deploys, so two things this change adds never reach it on their own. Group 5's runbook adds them once, by hand:

- **The intake agent's identity.** DAE's seed runs once, and a second run fails on its fixed ids. So the runbook inserts the `registry.principal_identity` row as the seed does, with DAE's issuer.
- **The `intake-agent` client.** Keycloak imports `auro-realm.dae.json` only when the realm doesn't exist (`docs/DEPLOYMENT.md`, "Keycloak's realm"). So the runbook adds the client in DAE's admin console as the file has it, with the secret Coolify holds (task 7.3).

The row goes in before the client exists. If the Authorizer saw the intake agent's token first, `ObservePrincipal` would add an observed principal for that issuer and subject, and the call would be denied `unknown_principal` (AURO-18). `registry.principal_identity`'s `UNIQUE (issuer, subject)` would then keep the seeded identity out until that row was moved.

After the final PR's first deploy and those two steps, the DAE walkthrough shows four things:

- `keycloak` resolves from `connect` only to DAE's own Keycloak container;
- a call without a token gets 401;
- a call with the intake agent's token reaches the Authorizer;
- a call gets 403 while the Authorizer is stopped.

The first comes first because the gateway fetches its keys from `keycloak` over plain HTTP. `auro-dae` joins Coolify's predefined network, where Coolify's docs say names "can be prefixed to prevent collisions". So another resource's `keycloak` there could serve keys that sign tokens with DAE's issuer. AURO-7's walkthrough checks `agentgateway`'s name the same way, and if `keycloak` resolves anywhere else, that's a stop and amend.

Only then do the real values go into Coolify, and a call reaches the providers. If any step fails, the placeholders stay. Group 5 writes the runbook, and the walk follows the merge, because `deploy.yml` only runs from `develop`. It also follows AURO-18's own DAE walkthrough, which puts on AURO-8's ticket whether `authorizer:9090` accepts a connection from `connect`.

**Rejected:** rebuilding DAE's `keycloak` and `auro` databases instead. That drops what AURO-18's rebuild, AURO-64 and AURO-76 put there.

### 12. UAT uses Entra and the gateway's managed identity

UAT's compose file sets the three JWT values to the demo tenant's. For Azure, it sets `AZURE_CLIENT_ID` to the `auro-uat-gateway` identity's client ID and no secret. `DefaultAzureCredential` then skips the client-secret link and should pick that user-assigned identity. AURO-7 said this has to be proved before UAT runs the gateway. If it doesn't work, the stop-and-amend list covers it.

Every call on UAT needs the Authorizer too, so UAT's file needs AURO-18's `authorizer` service. AURO-18 adds it there only if AURO-62 lands first, so AURO-122 waits for it.

Since 15 Nov this decision is AURO-122's to build and prove. This change ships the config those values are set on.

### 13. A real client for the intake agent, and both agents linked in the seed

The `intake-agent` client can only use client credentials, and an audience mapper puts `auro-gateway` in its access tokens. Both realm files get it. Two `registry.principal_identity` rows give the seed's agents an identity each:

| Principal | Row id | Subject |
|---|---|---|
| `intake-agent` | `5eed0200-0000-4000-8000-000000000005` | `auro.seed_intake_agent_client_id`, or `intake-agent` when that isn't set |
| `applicant-helper` | `5eed0200-0000-4000-8000-000000000006` | `auro.seed_applicant_helper_client_id`, or `applicant-helper` when that isn't set |

- **Kind and source:** `oidc`, `seeded`.
- **Issuer:** the people's, from `auro.seed_issuer`. On UAT that's the demo tenant's v2.0 issuer, the same string AURO-76 builds from `auro.seed_microsoft_tenant` for the people.
- **UAT** sets the intake agent app's client ID and the Applicant helper's connector app's, because those are the `azp` its Entra tokens carry.

The intake agent's row took `...0004` in group 1 (#196), which AURO-76's branch also gives Microsoft 365 Copilot's identity. Whichever landed second would fail the seed on its primary key, so this change moves its own row to `...0005`, before either reaches `develop`.

### 14. The demo tenant's apps are set by hand, and recorded

`deploy/entra/README.md` records each step, as it does for the console app. Since 15 Nov AURO-122 runs the steps in the demo tenant, and until it does, none of them has been checked against a tenant:

- **Auro gateway**, an API app with no credential:
  - single tenant, with `requestedAccessTokenVersion: 2`;
  - one app role, `Gateway.Call`, for users and applications;
  - one delegated scope, `Gateway.CallForUser`, that only an admin can consent to;
  - the `idtyp` optional claim on access tokens (decision 4);
  - Assignment required, so Entra refuses a token for it to an app or a person not assigned `Gateway.Call`.

  `Gateway.Call` allows users because Maya has to be assigned. "Default Access" satisfies Assignment required only while an app exposes no named role (Microsoft Learn, AADSTS50105). Admin-only consent means no person can let another app act for them.
- **Northwind intake agent**, the demo client's own agent, assigned `Gateway.Call`. For the laptop test it gets a secret that expires within a day, deleted afterwards, as ADR-013 allowed for the console's test.
- **The Applicant helper's connector app**, the client Copilot Studio's MCP connection signs people in with (OAuth 2.0, Manual). It holds the delegated `Gateway.CallForUser`, with admin consent, and Copilot Studio's callback URL as a Web redirect URI. Copilot Studio needs a client secret for it. That secret lives only in the connection, expiring within a month after the demo. Its `azp` is the Applicant helper's subject in the seed (decision 13).
- **Maya**, assigned `Gateway.Call`. Her tokens come from the connector app.

The MCP connection keeps Copilot Studio's default, "End user credentials". With "Maker-provided credentials" every call would carry the maker's token, so the maker would be the person. The connection itself is AURO-114's, with its route.

AURO-122's walkthroughs, on a laptop and on UAT, get Maya's token by the authorization code flow. For each, the connector app gets a temporary `http://localhost` redirect URI and its own client secret that expires within a day, apart from Copilot Studio's. Both are removed afterwards.

The plan PR adds a row to ADR-013's table: "Auro gateway | The audience of agents' tokens, and who may get one | None, it only receives tokens". The intake agent and the connector app are the client's apps, not Auro's, so they get no row.

## Checked on 13 Nov: task 0.5

Task 0.2's harness ran again, with the pinned image and its `ext_authz` stub. First, Entra's claims written into the expression, as #230's first draft had them, and `jwt.oid` beside `jwt.sub` in the logging and tracing `remove`. Tokens were signed with the run's key, each with `sub` `pairwise-canary-4c81`.

| Token | `auro_obo_issuer`, `auro_obo_subject` at the stub |
|---|---|
| A user's: `scp`, and `oid` `oid-canary-7a3f` | The issuer, and `oid-canary-7a3f` |
| A user's, with `idtyp` `user` | The same |
| An app's: `oid` and `roles`, no `scp`, no `idtyp` | `""`, `""` |
| An app's, with `idtyp` `app` | `""`, `""` |
| An Agent ID app's: `scp` `/`, `idtyp` `app` | `""`, `""` |
| `scp` with no `oid` | `""`, `""` |

`auro_subject` was the token's `azp` each time, and every call got 200. The gateway loaded the config, so v1.7.0 accepts the ternary and `has()` in the metadata expression. The user's call's three spans, and the gateway's log, held neither canary nor a `jwt.oid` key, with or without `jwt.oid` in `remove`.

Then the harness ran decision 4's shipped expression, with the three claim variables, and the `require` rule, the log's `auro.subject` and the span's on the agent's variable. One config, started once per map:

| Map: agent, person, delegation | Token | Agent sent | Person sent |
|---|---|---|---|
| Entra: `azp`, `oid`, `scp` | A user's | The connector app | Its `oid` |
| | An app's, `oid` and `roles` | The intake agent | None |
| | An Agent ID app's, `scp` `/`, `idtyp` `app` | Its client | None |
| Keycloak: `azp`, `sub`, `sid` | A service account's, `client_id`, no `sid` | The intake agent | None |
| | A realm user's, with `sid` | Its client | Maya's seeded `sub` |
| Okta-like: `cid`, `sub`, `scp` | A user's | Its `cid` | Its `sub` |
| | An app's, no `scp` | Its `cid` | None |

Every call got 200, and each log line's `auro.subject` was that map's agent claim. A token with no `cid` got 403 under the Okta-like map. Before the `require` rule moved to the variable, that map's calls got 403 even with the right values at the Authorizer, because the rule still named `azp`.

Later that day the same harness ran again, after #230's review asked for the person claim to be non-empty, with `jwt["<person>"] != ""` in the condition. Every token above sent what it did before. Three more carried their map's delegation claim with an empty person claim: Entra's with `oid` `""`, Keycloak's with `sub` `""`, and the Okta-like map's with `sub` `""`. Each sent no person, with its agent as before, and every call got 200.

The same day, on the laptop's realm:

- **The intake agent's client-credentials token** carried `scope`, `client_id`, and no `sid`, `scp`, `oid` or `idtyp`.
- **A realm user's token,** Maya's, through a public client made for the check and deleted after it, carried `sid` and her seeded `sub`, `a0000000-0000-4000-8000-000000000001`, and no `client_id`.

## Checked on 11 Nov: task 0.2

This is AURO-8's task 0.2 and AURO-18's task 0.3, in one run. It used the pinned image and the AURO-7 spike's stubs, with the spike's `ext_authz` stub changed in two ways:

- **What it records:** the values under `filter_metadata["auro"]`.
- **What it answers:** an allow sends `headers_to_remove` for the three `x-auro-*` headers, as AURO-18 will, unless the request asks it not to.

The gateway ran the config shape above, with three differences:

- the stubs' addresses;
- a key set from a file;
- a third target that strips the headers itself.

Tokens were signed by a key pair made for the run. The first four rows are AURO-18's answers.

| Question | Result |
|---|---|
| 1. One `metadata` expression delivers the four values under `filter_metadata["auro"]` | Yes. The CEL map arrived as one namespace, `auro`, with four string fields |
| 2. Two of them can be empty strings | Yes. `auro_obo_issuer` and `auro_obo_subject` arrived as `""` |
| 3. A header in `headers_to_remove` reaches the model | No. With it, none of the three reached the upstream, and the Authorizer saw all three. Without it, all three reached the upstream |
| 4. Where a call goes when `route` matches no target | Nowhere. A `route` that matches nothing, and no `route` at all, both got HTTP 400 `virtual_model_no_matching_target`, and the upstream got no request. `route` `model-y` on a call to `model-x` reached `model-y`'s target |
| 5. The `authorization` rule runs before `extAuthz` | No, it runs after. A token with no `azp` reached `extAuthz` with no `auro` namespace at all, because the failed map was dropped whole. Then the rule refused it with 403 (decision 6) |
| 6. Tracing `attributes` and `remove` with `jwt.*` | Yes. The server span carried `auro.issuer` and `auro.subject`, and no `jwt.sub`. The subject's canary was in no span. Langfuse's view is still group 2's walkthrough |
| The fallback strip | With `headers_to_remove` off and `requestHeaders.remove` on the target, the Authorizer still saw `x-auro-approval-token`, and the upstream got none of the three |

The harness was throwaway, in the session's scratch space. A "no" to rows 1 or 2 would have stopped AURO-18 and this plan's group 3. Neither was a no.

After the review on #176, the same harness, with its token signed again, sent two more requests:

- **A valid token.** The `ext_authz` stub got 11 headers and no `authorization`, so `jwtAuth` removes the token before the Authorizer is asked.
- **No token.** The gateway answered 401, and neither stub got a request, so `jwtAuth` runs before `extAuthz`.

## Checked on 10 Nov

Run with the pinned image, a key pair made for the run, and tokens it signed.

| Question | Result |
|---|---|
| Two providers, one key set URL unreachable | Exit 1 before serving, "failed to load JWKS" |
| Key set refresh | Every 15 minutes. A failed refresh keeps the last good set and retries in 15 seconds (`resource_manager.rs`) |
| Entra's key sets | `common/discovery/v2.0/keys` answers 200. A made-up tenant's answers 400 |
| `strict`, no token or a malformed one | 401 |
| A valid token | 200 on `GET /v1/models` with no `extAuthz`. A chat call passed the check and reached the route |
| A valid token with no `azp` | 403 "authorization failed" with the `require` rule, 200 without it |
| The default log line | Holds a `jwt.sub` field (`telemetry/log.rs`) |
| `logging.remove` and `logging.add` | The line held `auro.issuer` and `auro.subject="intake-agent"`, and no `sub` |
| Algorithms | Keys are RSA, EC or Ed25519 only, so a `none` or symmetric token has no key to match |
| Clock leeway | Not set, so the library's 60 seconds |
| `extAuthz` `metadata` | Schema: each key names a `filter_metadata` namespace, and its value is one CEL expression |

## Data changes

Two seed rows, in `demo/northwind/seed.sql`, one per agent (decision 13). The intake agent's moves from `...0004` to `...0005` before it reaches `develop`, so no environment holds the old id. No migration and no schema change. The rollback is the revert, then `make db-reset` on a laptop. UAT reseeds from the file through AURO-62's `scripts/uat-reset.sh`. DAE can't, because a second seed run fails on the seed's fixed ids, so group 5's runbook inserts the intake agent's row once (decision 11). DAE needs no Applicant helper row, because its gateway trusts Keycloak, and Copilot Studio's tokens come from Entra. A revert leaves that row and the client on DAE, where they do no harm.

## Test strategy

**Locked tests** (`/tests-from-plan`, written by Thahsan under ADR-008's exception), in Go under `tests/acceptance/auro-8-gateway-jwt/`. They need Docker and no network beyond pulling and building images. They import nothing new: Envoy's Go types aren't in `go.mod` until AURO-18, so no test fakes the Authorizer, and the wiring is tested black box.

- **Files.** Both gateway config files, both realm files and the seed:
  - the gateway has the check;
  - the identity values and the `extAuthz` block are as decided;
  - the two files still differ only in AURO-7's three places;
  - the realm clients agree.
- **Compose.** `docker compose config` on both compose files: the three JWT variables, the three claim names, the waits, the `authorizer` service and the published port.
- **The caller-check gateway.** The pinned image runs a test config with three parts:
  - from the shipped file: `gateways.default`'s `jwtAuth` and `authorization`, and `frontendPolicies.logging`;
  - added for the test: one public model, `model-x`, at the stub upstream;
  - pointed at the test's own services: the three JWT variables, at **the key server**, which the test runs apart from the stub upstream and which serves its key set, and the laptop's claim map, `azp`, `sub` and `sid`.

  **A valid token** carries the key server's issuer and the audience, `azp` `intake-agent`, `sub` `subject-canary-91c2`, and an `exp` an hour ahead. The bad tokens each change one thing. A valid token has no `sid` or `scp`, so it names no person under either map. **A person's token** adds the map's delegation claim and sets its person claim: `sid` and `sub` under the laptop's map, `scp` and `oid` under Entra's. An app's token adds `oid` with `roles`, or with `scp` `/` and `idtyp` `app`.
- **A real Keycloak token.** The pinned Keycloak image imports `auro-realm.json`, and its client-credentials token passes the caller-check gateway.
- **The end-to-end stack.** Five containers:
  - Postgres, migrated and seeded with `auro.seed_issuer` set to the key server's issuer;
  - the Authorizer, built from the checkout;
  - the key server;
  - the stub upstream;
  - the pinned gateway, running a copy of the shipped `config.yaml` with AURO-7's stubbed provider changes, the three JWT variables at the key server, and a claim map: the laptop's, unless a scenario names Entra's.

  Its scenarios can't pass until group 3, with AURO-18 and AURO-19 on `develop`. A scenario under Entra's map starts a stack of its own, and sends the Applicant helper, a `vendor_agent`, so it also needs AURO-19's group 2b (#241), which lets the gateway's actor resolve as its registered type.
- **The seed.** On `dbtest`'s database, as the seed's other tests run.

**The say-hello request**, in the scenarios and the walkthroughs, is a Chat Completions request, `POST /v1/chat/completions`, for `model-x` unless the scenario names another model, with one user message, "Say hello". `gateway-auth`'s "Chat Completions request" is the same request.

**Walkthroughs**, by Thahsan, each from a written script:

- **On a laptop.** In group 2: the token, and say hello with and without it. In group 3:
  - allowed;
  - routed, seen in the decision row;
  - denied;
  - the Authorizer stopped;
  - 300 requests for the p95 through the gateway, from AURO-18's `authorizer.latency` line;
  - the trace in Langfuse.
- **Against the demo tenant**, in AURO-122 since 15 Nov, not in this change. A `docker run` of the pinned image on the compose network, with the three values for the tenant, because the compose file fixes them for Keycloak. The README gives the command. It needs only group 2's caller check, so it can run before AURO-18 and AURO-19 land. It sends the intake agent's token, a Graph token, and Maya's token through the connector app, and Entra refuses an unassigned app and an unassigned person.
- **On DAE**, after the merge, in decision 11's order, from the runbook group 5 writes.
- **On UAT**, in AURO-122 since 15 Nov, not in this change, once AURO-62's file is on `develop` with the Authorizer in it: an Entra token through the gateway to Canada East, and Maya's, whose decision row names her.

**By hand before each sub PR:** the `repo-scaffolding` scenarios, and AURO-7's locked test for "The laptop's config is the shipped config with local targets", `TestTheLaptopsConfigIsTheShippedConfigWithLocalTargets`. That requirement still holds after this change, so this change doesn't repeat it, and only AURO-7's own PR runs the test (ADR-008).

## Non-functional requirements

- **Performance.** One signature check per request against keys in memory, then one `ext_authz` hop, which the spike measured at under 0.4 ms at p95 against a stub. The Authorizer's budget is 50 ms at p95, and the timeout is 500 ms. On a laptop, `make up` waits for Keycloak and builds the Authorizer, from Docker's cache after the first time.
- **Security.**
  - **The token:** strict mode, one issuer, one audience, an asymmetric key set fetched over the compose network or HTTPS, and expiry checked with 60 seconds' leeway. The token never reaches the Authorizer or a provider, because `jwtAuth` removes it first. The run after the review on #176 showed that for the Authorizer ("Checked on 11 Nov"), and "a valid token" locks it for the provider.
  - **Failing closed:** a key set that can't be fetched stops the start, and the Authorizer down, slow or erroring gives 403. Setting `failureMode` puts TM-GW-7 In place.
  - **Credentials:** real provider credentials reach DAE only after decision 11's walkthrough, and the intake agent's secret is in `.env` or Coolify.
  - **The person:** only from a token Entra issued to a user, through an app an admin consented for, to a person assigned `Gateway.Call` (decision 14). An app's own token can't name one (decision 4).
  - **The claim map:** each deployment's three names are required, with no default, so a missing one stops the start rather than naming no person, or the wrong one.
  - **Threat model:** closes TM-GW-1 for the agent. For the person on a user's Entra token, the locked tests show it under Entra's claim names, and AURO-122's walkthroughs show it on a real token.
- **Privacy.**
  - **What's logged:** no token, `sub`, `oid` or other claim value in a log line or span. The issuer and client ID identify an app, not a person (ADR-022), and locked scenarios look for canaries in `sub` and `oid`.
  - **The person's object ID:** it goes to the Authorizer, which looks the person up by it, as AURO-76's seeded identities and the console's sign-ins already do. The gateway keeps nothing.
  - **What's left on the request:** the three `x-auro-*` headers never reach a provider. Other caller headers still do, and the Non-goals say so.
  - **The Authorizer:** it sees the body and stores none of it (AURO-18).
- **Accessibility.** N/A, because there's no UI.

## Rollout and rollback

- **Laptops.**
  - Copy `KEYCLOAK_INTAKE_AGENT_SECRET` from `deploy/.env.example` into `.env`.
  - Run `make down && make up`, which imports the client and builds the Authorizer, then `make db-reset` for its rules.
  - Every call now needs the README's token.
- **DAE.** Before the final PR merges, the new secret goes into Coolify, and AURO-18's `authorizer` service must already be there. After the merge, decision 11's order: the identity row, then the client, then the checks, with the real provider values last.
- **UAT.** AURO-122's, since 15 Nov. With AURO-62, and once AURO-18's `authorizer` service is in `coolify.uat.yaml`: `agentgateway` joins that file with the tenant's values, and the allow-list stops excusing its absence. `~/.config/auro/uat-seed.env` gains the intake agent app's and the connector app's client IDs, and the next reset seeds them.
- **Entra.** AURO-122's, since 15 Nov: the steps, by hand, recorded in `deploy/entra/README.md`. Removing Maya's assignment, or the connector app's consent, stops her calls at Entra.
- **Rollback.**
  - Revert the final PR and deploy.
  - Put the provider placeholders back in Coolify first, because a reverted gateway answers anyone on the network again.
  - If a key may have been used meanwhile, rotate it at its provider.

## Observability

- **Logs:** every authenticated request's log line, laptop and DAE, carries `auro.issuer` and `auro.subject`, and never the person. A refused call shows `http.status` and `reason`: JwtAuth, Authorization or the Authorizer's.
- **The person:** only in the decision row's `on_behalf_of_id`, as Auro's principal ID.
- **Traces:** on a laptop with `OBSERVE=1`, each trace carries `auro.issuer` and `auro.subject` too.
- **Decisions:** every decided call is a row in `decisions.decision`, written by the Authorizer, with its latency and `routed_to_id`. AURO-18's `authorizer.latency` line summarises the p95 per entry point.
- **Alerts:** nothing alerts on a run of 401s, or on the Authorizer being unreachable. Both show as 403s and log lines.

## Risks

- **High.** Three other plans have to land first: AURO-18, AURO-19 and AURO-62. AURO-7 landed on 11 Nov (#178). Groups 3, 5 and 6 each wait on some of them, against the freeze on Thu 26 Nov. Groups 1, 2 and 4 wait on none of them, so they land first, and group 4, Entra, can be done while AURO-18 and AURO-19 are still coming. *Since then:* AURO-19 and AURO-18 reached `develop` on 14 Nov (#266, #271), and groups 1 to 5 are built. Group 6, the one that waited for AURO-62, moved to AURO-122 on 15 Nov.
- **Low.** A later agentgateway release changes what task 0.2 found: the metadata map, the header strip, the no-fallback routing, the rule order, or the token kept from the Authorizer. Moving the pin is a stop and amend, and task 0.2's checks are the ones to run again.
- **Medium.** D-003 may name agents or people by other claims. This plan decides Entra's delegated tokens ahead of it (decision 4), and the proposal gives D-003's draft the line. If D-003 chooses otherwise, the CEL, the seed rows and three requirements change.
- **Medium.** Copilot Studio's MCP connection set to "Maker-provided credentials" makes the maker the person on every call. The connection is AURO-114's, and decision 14 says it keeps "End user credentials". AURO-122's walkthrough on UAT, with Maya's row, would show it.
- **Low.** The laptop's claim map names a person on a realm user's token, but no realm client gets one with the gateway's audience. So on laptops and DAE only the locked tests exercise the person, and AURO-122's demo-tenant walkthroughs do the rest.
- **Low.** A deployment sets the wrong claim map, say Keycloak's names on UAT. Entra's tokens carry no `sid`, so no person is sent, Maya's calls are denied by `vendor-agents-act-for-a-person`, and AURO-122's walkthrough on UAT shows it.
- **Medium.** No Entra token passes the gateway before this change archives, because since 15 Nov the demo tenant's walkthroughs are AURO-122's. Entra's side of the check, the v2.0 issuer, the gateway API app as audience and the key set at `discovery/v2.0/keys`, and Entra's claim names, `azp`, `oid` and `scp`, rest on the locked tests, task 0.5's run on its harness, and Microsoft Learn's account of what an Entra token carries. A fault shows first in AURO-122's walkthrough. A wrong issuer, audience or key set gets 401 on every call, and a token without `azp` gets 403. A wrong person or delegation claim sends no person, so every Applicant helper call is denied by `vendor-agents-act-for-a-person`. The fix is then UAT's values in its compose file. A fix that changes the shipped config is AURO-122's stop and amend, because this change will have archived.
- **Medium.** AURO-19's group 2b (#241) isn't on `develop` when group 3 runs. AURO-18 and AURO-25 type every gateway caller `agent`, so `Resolve` denies the Applicant helper, a `vendor_agent`, `unknown_principal`, and Demo 1 has no flow. The row still names the helper and Maya, so only the reason shows it: "Entra's claim map" fails in task 3.5, and "a person on UAT" in AURO-122.
- **Low.** Another change takes `5eed0200-...0005` or `...0006` in the seed before these land. The seed then fails on its primary key in that change's tests, or in this one's.
- **Medium.** The end-to-end tests depend on the seed's rules producing scene 3's route. If AURO-19 or AURO-107 changes those rules, the expected route may change.
- **Medium.** Nobody checks this change independently (ADR-008's exception). The locked tests, the walkthroughs and `/self-review` are what's left.
- **Low.** Keycloak not healthy means no gateway, on laptops and DAE.
- **Medium.** The gateway keeps the address it looked up for `authorizer`. When the Authorizer restarts or redeploys on another address, every model call fails closed with "authorization failed" until the gateway looks again, though the Authorizer is healthy. The 14 Nov check, with task 0.2's harness, restarted the stand-in Authorizer on a new address: calls failed for 605 seconds, then passed on their own. So a deploy that recreates the Authorizer restarts agentgateway after it. On a laptop, Compose does it for `make up` and `restart authorizer`, through `restart: true` ("The Authorizer in the local stack"), and the compose README covers `stop` then `start`. On DAE, task 5.1's runbook does, and on UAT, AURO-122 adds it to AURO-62's "Releasing to UAT", as task 6.1 was written.
- **Medium.** On DAE, `keycloak` resolves to another resource's container on Coolify's predefined network, which would then decide whose tokens pass. The DAE walkthrough checks the name before anything else (decision 11).

**If this is wrong, and how we would know.**

- **Within an hour:** a locked test fails, `make up` hangs on the gateway, or say hello returns 403 after `make db-reset`. For the person, "the decision names the person" or "an app's own token names no person" fails.
- **On DAE:** the gateway restarts with "failed to load JWKS", or a call with a valid token gets 403 for a reason other than a rule. After a deploy, calls get the plain-text "authorization failed" while the Authorizer is healthy, and the gateway's log has `ext_authz request failed`.
- **On UAT, in AURO-122:** Maya's decision row has no `on_behalf_of_id`, or the Applicant helper's calls are denied `unknown_principal`, or by `vendor-agents-act-for-a-person`.
- **Within a week:** scene 3's route doesn't move the call to `model-y`.

## Stop and amend, specific to this plan

- A second JWT provider, or a key set from a file or inline.
- Any CEL beyond requiring the agent claim and filling the identity values, or a person from anything but decision 4's condition.
- An issuer that needs more than the three claim names, a default for any of them, or a person claim other than `sub` or `oid` without its own `remove` entry.
- Any claim value in a log line or span beyond `iss` and the agent claim.
- A credential on Auro gateway, or user consent allowed on `Gateway.CallForUser`.
- A virtual model with a fallback target, or a call that reaches a model the Authorizer didn't route it to.
- A path that skips `extAuthz`, `/v1/models` included.
- An `x-auro-*` header reaching a provider, or the approval token not reaching the Authorizer.
- Real provider credentials on DAE before decision 11's walkthrough passes.
- `keycloak` on DAE resolving to anything but DAE's own Keycloak container.
- UAT's managed identity needing an `auth` block in the shipped file. Since 15 Nov AURO-122 is where this shows, and it stops there.
- Any Go code that reads a JWT, or publishing the gateway on DAE.
- Moving the pin off v1.7.0.

## I'm not sure about

From Thahsan, 10 November 2026, picked from the first draft's risks. One of the four he picked is gone: the claim that AURO-8 would break AURO-7's locked tests was wrong, because a change's locked tests run only on its own PR (ADR-008).

- **Naming agents by `azp` before D-003.** The agent identity ADR is due 30 Nov and may choose another claim. Then the CEL, the seed row and the identity-values requirement change, close to the freeze. *Since then:* on 13 Nov Thahsan put the person on the token ahead of D-003 too (decision 4), so D-003 now records both rather than deciding them.
- **Tracing hasn't run.** Only the log line has been checked. *Since then:* task 0.2 showed spans carry `auro.issuer` and `auro.subject`, and no `jwt.sub`. Whether Langfuse shows them is still group 2's walkthrough.
- **The intake agent on UAT.** How it authenticates there, with a secret or a federated credential from the VM's identity, and who runs scene 3's agent. Neither this plan nor AURO-62 says. *Since then:* it's AURO-122's question, with the rest of UAT.

From Thahsan, 11 November 2026, picked from the risks the rework raised. The notes say what has changed since.

- **The case system's MCP server.** Nobody builds it. *Since then:* Thahsan moved the MCP route to its own ticket, AURO-114, which builds the server or names who does.
- **Six plans before the freeze.** *Since then:* with the MCP route gone, it's four: AURO-7, AURO-18, AURO-19 and AURO-62. AURO-7 landed on 11 Nov (#178), so three are left. The freeze is Thu 26 Nov. AURO-19 and AURO-18 landed on 14 Nov (#266, #271), and since 15 Nov AURO-62 holds up AURO-122, not this change, so none is left.
- **End-to-end tests bound to the seed's rules.** "A call is moved" expects scene 3's route from the seed. If AURO-19 or AURO-107 changes those rules, the locked expectation may no longer hold, and that's a deviation.

From Thahsan, 13 November 2026, picked from the amendment's risks.

- **Maker credentials on Copilot Studio's connection.** With "Maker-provided credentials", every call carries the maker's token, and the maker becomes the person. Nothing in this repo can hold or check the setting. AURO-114's plan (#239) records "End user credentials" in a README, and only AURO-122's walk on UAT, the last, would show it. If the maker isn't a seeded person, every call is denied `unknown_principal`. If Maya made the agent, the rows look right, and nothing shows it.
