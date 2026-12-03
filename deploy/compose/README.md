# Local stack

Postgres 16, Keycloak, Ollama and agentgateway on Docker Compose (ADR-006). `make up OBSERVE=1` adds the OTel collector and Langfuse v4, where each call through agentgateway shows up as a trace.

## Run

Run these from the repo root with mise active ([Getting started](../../README.md#getting-started)). `make up` waits until every service is healthy and the model named by `OLLAMA_MODEL` is pulled. The first start downloads the Ollama image, about 3 GB, and the model, about 400 MB for `qwen2.5:0.5b`.

```bash
cp deploy/.env.example .env
make up
```

Compose reads every value in `.env`, whichever services start, so `make up` needs the Langfuse values too. If your `.env` is older than `deploy/.env.example`, copy the new values across.

| Service | Address | Sign in with |
|---|---|---|
| Postgres | `127.0.0.1:5432`, database `auro` | `POSTGRES_USER` and `POSTGRES_PASSWORD` from `.env` |
| Keycloak | `http://127.0.0.1:8081` | See [config/keycloak/README.md](../../config/keycloak/README.md) |
| Ollama | `http://127.0.0.1:11434` | No sign-in |
| agentgateway | `http://127.0.0.1:4000/v1/chat/completions`, configured in [config/agentgateway/config.local.yaml](../../config/agentgateway/config.local.yaml). Ask for `model-x` or `model-y`. The case system's tools are at `http://127.0.0.1:4002/mcp` | A token from the local realm's `intake-agent` client, below, and the Authorizer's allow |
| Langfuse | `http://127.0.0.1:3000`, with `OBSERVE=1` | `LANGFUSE_USER_EMAIL` and `LANGFUSE_USER_PASSWORD` from `.env`. The API takes `LANGFUSE_PUBLIC_KEY` and `LANGFUSE_SECRET_KEY` |
| OTel collector | The Compose network only, OTLP on 4317 and 4318, with `OBSERVE=1`. Configured in [config/otel/](../../config/otel/collector.yaml) | No sign-in |
| Case system | The Compose network only, `http://case-system:8090/mcp`: the Northwind Housing Agency's fictional case system, an MCP server with `search_cases`, `update_case` and `send_case_file` (AURO-117). It holds fictional cases only, in memory, and `send_case_file` sends nothing | No sign-in, by design: only the stack reaches it |

The rest are on the Compose network only, with no address on your laptop. `ollama-pull` runs once at start-up and exits, and `langfuse-worker`, `langfuse-db`, ClickHouse, Redis and MinIO start with `OBSERVE=1`.

## Check

```bash
docker compose --env-file .env -f deploy/compose/compose.yaml ps
curl http://127.0.0.1:8081/realms/auro
make db-reset
KEYCLOAK_INTAKE_AGENT_SECRET=change-me-intake-agent
TOKEN=$(curl -s http://127.0.0.1:8081/realms/auro/protocol/openid-connect/token \
  -d grant_type=client_credentials -d client_id=intake-agent \
  -d client_secret="$KEYCLOAK_INTAKE_AGENT_SECRET" | jq -r .access_token)
curl -s http://127.0.0.1:4000/v1/chat/completions \
  -H "authorization: Bearer $TOKEN" -H 'content-type: application/json' \
  -d '{"model":"model-x","messages":[{"role":"user","content":"Say hello"}]}'
```

Postgres, the Authorizer, the case system, Keycloak and Ollama should show `healthy`, and agentgateway `running`; its image has no shell for a healthcheck. Keycloak should answer with JSON for the `auro` realm.

`make db-reset` loads the Northwind seed: the rules the Authorizer decides with, and the intake agent's identity. Run it once after the first `make up`. Until then every call gets 403 `unavailable`. The Authorizer picks up the first rules within 5 seconds of the reset. A later reset shows within 5 minutes, or at once after `docker compose --env-file .env -f deploy/compose/compose.yaml restart authorizer`. Until it does, the Authorizer still decides with what it read before the reset, which can deny an agent the new seed holds as `unknown_principal`. So after every reset but the first, run that `restart`. Compose restarts the gateway with it, as "Stop the Authorizer" explains.

The secret is the placeholder from `deploy/.env.example`; set yours if you changed it. `TOKEN` is the intake agent's, from the local realm, and lasts five minutes. The chat request goes through agentgateway, which asks the Authorizer, then on to Ollama, and should answer with a non-empty `choices[0].message.content`. Callers ask for a registry key, `model-x` or `model-y`, and on a laptop both reach the model named by `OLLAMA_MODEL`. The Authorizer is asked before the model is resolved. So a name it doesn't know, such as a target's own name, gets 403 `unknown_resource`. A name that can't be a registry key gets 403 `invalid_request`: the local model's own name is one, because its `:` tag isn't allowed in a key. `GET /v1/models` names no model, and gets 403 `invalid_request` too. Without `OBSERVE=1`, agentgateway logs that it can't reach the collector; calls still go through.

The gateway trusts one issuer, the local realm, and names the agent by its token's client, `azp` (AURO-8). Then it asks the Authorizer, and lets the call through only on an allow. It refuses a call before it reaches a model:

- **401.** No token, or one it can't trust: malformed, expired, signed by a key outside the realm's, or from another issuer or for another audience. Get a new `TOKEN` when five minutes have passed.
- **403 with Auro's error body.** The Authorizer denied the call or couldn't decide it. The body is JSON, `{"error": {"message": ..., "type": ..., "code": ...}}`, with the `x-auro-decision` and `x-auro-reason-code` headers. `type` is `auro_denied` for a deny, which also names its `decision_id`, or `auro_unavailable` when nothing was decided. `code` says why: `unknown_principal` for an agent the registry doesn't know, `unknown_resource` for a model it doesn't, `unavailable` before `make db-reset`, or `invalid_request` for a call it can't read, such as a token that names no client.
- **403 with the plain text `authorization failed`.** The Authorizer didn't answer: it's stopped, slow or erroring. The gateway fails closed.
- **413.** A body over 8 MiB, refused before the Authorizer is asked.

After editing `config/agentgateway/config.local.yaml`, run `docker compose --env-file .env -f deploy/compose/compose.yaml restart agentgateway`. `make up` doesn't recreate the gateway for a config change. It watches the file, but an editor that replaces the file, rather than writing in place, leaves it on the old config, with "Failed to reload config" in `make logs`.

Each authenticated call's log line in `make logs` names the caller as `auro.issuer` and `auro.subject`, the token's issuer and client. No line holds a token or its subject.

### See scene 3's route

An agent can declare what a call carries in `x-auro-data-classes`. Northwind's rules move a call that carries personal information from Model X to Model Y, which is hosted in Canada. The gateway takes the header off before the model sees it. On a laptop both models are the local one, so the decision row is where the move shows:

```bash
curl -s http://127.0.0.1:4000/v1/chat/completions \
  -H "authorization: Bearer $TOKEN" -H 'content-type: application/json' -H 'x-auro-data-classes: pii' \
  -d '{"model":"model-x","messages":[{"role":"user","content":"Say hello"}]}' | jq -r '.choices[0].message.content'
docker compose --env-file .env -f deploy/compose/compose.yaml exec -T postgres psql -U postgres -d auro -c \
  "SELECT d.result, asked.key AS asked_for, routed.key AS routed_to FROM decisions.decision d
   LEFT JOIN registry.resource asked ON asked.id = d.resource_id
   LEFT JOIN registry.resource routed ON routed.id = d.routed_to_id ORDER BY d.seq DESC LIMIT 1"
```

The call answers, and the newest row reads `allow | model-x | model-y`. The `psql` user and database are the defaults; use yours if you changed `POSTGRES_USER` or `POSTGRES_DB`.

### Stop the Authorizer

```bash
docker compose --env-file .env -f deploy/compose/compose.yaml stop authorizer
curl -s -w '\n%{http_code}\n' http://127.0.0.1:4000/v1/chat/completions \
  -H "authorization: Bearer $TOKEN" -H 'content-type: application/json' \
  -d '{"model":"model-x","messages":[{"role":"user","content":"Say hello"}]}'
docker compose --env-file .env -f deploy/compose/compose.yaml start authorizer
docker compose --env-file .env -f deploy/compose/compose.yaml restart agentgateway
```

With the Authorizer stopped, the call gets 403 with the plain text `authorization failed`, nothing reaches Ollama, and no decision row is written. `start` brings the Authorizer back, often on a new address. The gateway keeps the old address for about 10 minutes and fails closed until then, so restart it after the Authorizer. Compose does that itself when `make up` recreates the Authorizer or `restart authorizer` runs, because agentgateway's `depends_on` has `restart: true`. It doesn't for `stop` then `start`.

### Call the case system through the gateway

Agents reach the case system's tools on a second listener, `http://127.0.0.1:4002/mcp`, with the same token and the same caller check (AURO-114). The Authorizer filters each tool list and decides each tool call. It needs AURO-117's `case-system` service in `compose.yaml`, and AURO-107's seed, which holds the three tools and their rules. `TOKEN` is the one from [Check](#check). Run these once the Authorizer has the seed's rules, within 5 seconds of `make db-reset`. Until then the list is empty and each call is refused as `unavailable`.

```bash
mcp() {
  curl -s http://127.0.0.1:4002/mcp \
    -H "authorization: Bearer $TOKEN" -H 'content-type: application/json' \
    -H 'accept: application/json, text/event-stream' -H 'mcp-protocol-version: 2025-06-18' "${@:3}" \
    -d "{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"$1\",\"params\":$2}" | sed -n 's/^data: //; /^{/p' | jq -c .
}
mcp initialize '{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"curl","version":"0"}}'
mcp tools/list '{}' | jq -c '[.result.tools[].name]'
mcp tools/call '{"name":"search_cases","arguments":{"query":"A-1042"}}'
mcp tools/call '{"name":"send_case_file","arguments":{"case_id":"A-1042","to":"maya@example.com"}}'
mcp tools/call '{"name":"update_case","arguments":{"case_id":"A-1042","note":"Rent supplement approved"}}'
docker compose --env-file .env -f deploy/compose/compose.yaml exec -T postgres psql -U postgres -d auro -c \
  "SELECT d.result, r.key FROM decisions.decision d JOIN registry.resource r ON r.id = d.resource_id
   ORDER BY d.seq DESC LIMIT 3"
```

The gateway answers each request with one JSON-RPC message: an event stream's `data:` line when the call goes through, and plain JSON when Auro refuses it. `mcp` prints either. There's no session: the gateway sends the case system its own `initialize` before each request.

- **`initialize`** returns the case system's `serverInfo`. Without the `case-system` service, it's an error, `-32603` "failed to send message".
- **`tools/list`** prints `["search_cases","update_case","send_case_file"]`. A list writes no decision row.
- **`search_cases`** is allowed, and returns the case system's result.
- **`send_case_file`** is denied: a tool result with `isError: true` whose text names the rule `case-files-stay-in-the-agency`. The case system never receives it.
- **`update_case`** needs approval: a tool result with `isError: true` that names `case-updates-need-approval` and ends `Approval ID: <id>`.

So the newest rows read `pending | case-system.update-case`, `deny | case-system.send-case-file` and `allow | case-system.search-cases`. No row, and no log line, holds a call's arguments (ADR-022).

To let the held call through, a Finance lead approves it in the console's inbox. Run the registry as [cmd/registry/README.md](../../cmd/registry/README.md) says, open `http://127.0.0.1:8080/approvals`, sign in as `jordan.blake` ([config/keycloak/README.md](../../config/keycloak/README.md)), and approve "Call Update a case". Then retry with the approval's ID, twice:

```bash
APPROVAL=<the ID after "Approval ID:" in update_case's answer>
mcp tools/call '{"name":"update_case","arguments":{"case_id":"A-1042","note":"Rent supplement approved"}}' -H "x-auro-approval-token: $APPROVAL"
mcp tools/call '{"name":"update_case","arguments":{"case_id":"A-1042","note":"Rent supplement approved"}}' -H "x-auro-approval-token: $APPROVAL"
```

The first retry returns the case system's result, and its row is `allow`. An approval lets one call through, so the second is refused, "The approval token isn't valid.", with a `deny` row. The case system never sees the header.

With the Authorizer stopped, as in [Stop the Authorizer](#stop-the-authorizer), the list and the call are both errors, `-32603` "guardrail check failed", and no tool call reaches the case system. The same happens when the Authorizer takes more than 500 ms. A request with no token gets 401, as on the model port.

## See calls in Langfuse

```bash
make up OBSERVE=1
curl -s http://127.0.0.1:4000/v1/chat/completions \
  -H "authorization: Bearer $TOKEN" -H 'content-type: application/json' \
  -d '{"model":"model-x","messages":[{"role":"user","content":"Say hello"}]}'
curl -s -u pk-lf-change-me:sk-lf-change-me \
  'http://127.0.0.1:3000/api/public/v2/observations?fields=core,basic,model,usage'
```

`TOKEN` is the one from [Check](#check); get a new one if five minutes have passed. The keys are the placeholders from `deploy/.env.example`; use yours if you changed them. Within a minute the last command lists an observation for the call, with the model and its input and output token counts. Ask for `fields=core,io,metadata` to check what it carries: never the prompt or the reply (ADR-022). The call's server observation names the caller as `auro.issuer` and `auro.subject`, and carries no `jwt.sub`. Sign in at `http://127.0.0.1:3000` to see the same trace in the `auro-local` project.

To check that traces survive a restart, run `make down`, then `make up OBSERVE=1`, and the last command again. The first `make up OBSERVE=1` downloads about 1 GB of images for Langfuse, ClickHouse, Redis, MinIO and the collector.

## When Ollama won't start or has no model

- **`make up` fails with `address already in use` on 11434.** Ollama is already running on your machine, often the desktop app. Quit it, then run `make up` again.
- **`make up` fails at `ollama-pull`.** The first start needs the internet to download the model. Read `docker compose --env-file .env -f deploy/compose/compose.yaml logs ollama-pull`, then run `make up` again once you're online. After that, `make up` works offline.
- **A chat request answers 403 with `unknown_resource` or `invalid_request`.** The request names something other than `model-x` or `model-y`, and the Authorizer refuses it before the gateway picks a model. A name with a `:` tag, such as an Ollama model's, gets `invalid_request`, because it can't be a registry key.
- **A chat request for `model-x` answers 404 from Ollama.** The model named by `OLLAMA_MODEL` isn't pulled. Set `OLLAMA_MODEL` in `.env` and run `make up`, or pull it by hand with `docker compose --env-file .env -f deploy/compose/compose.yaml exec ollama ollama pull <model>`.

## Check the hosted routes

[config/agentgateway/config.yaml](../../config/agentgateway/config.yaml) is the file DAE runs: `model-x` on OpenAI, `model-y` on Azure OpenAI, and `model-c` on Anthropic (ADR-036). `make up` doesn't run it. To check it with real keys, run the same pinned image on its own, on port 4001, because `make up` holds 4000. Secrets go in your shell for the run, read without echo, and reach the container by name, never through `.env` or the command line.

It checks tokens from the local realm, as `make up`'s gateway does, so `make up` must be running. The gateway joins the Compose network to fetch the realm's keys, with the three values and Keycloak's claim map that `compose.yaml` sets.

```bash
export AZURE_OPENAI_RESOURCE=<resource name> AZURE_TENANT_ID=<tenant ID> AZURE_CLIENT_ID=<app ID>
read -rs OPENAI_API_KEY && export OPENAI_API_KEY
read -rs ANTHROPIC_API_KEY && export ANTHROPIC_API_KEY
read -rs AZURE_CLIENT_SECRET && export AZURE_CLIENT_SECRET
export SESSION_KEY=$(openssl rand -hex 32)
export AGENTGATEWAY_JWT_ISSUER=http://127.0.0.1:8081/realms/auro AGENTGATEWAY_JWT_AUDIENCE=auro-gateway
export AGENTGATEWAY_JWKS_URL=http://keycloak:8080/realms/auro/protocol/openid-connect/certs
export AGENTGATEWAY_AGENT_CLAIM=azp AGENTGATEWAY_PERSON_CLAIM=sub AGENTGATEWAY_DELEGATION_CLAIM=sid
KEYCLOAK_INTAKE_AGENT_SECRET=change-me-intake-agent
CONFIG="$PWD/config/agentgateway/config.yaml"
```

Without an Azure resource, export any value for `AZURE_OPENAI_RESOURCE`, the one Azure variable the file names, or the gateway won't start. `model-y` then answers 500 "backend authentication failed".

Start the gateway on the file `CONFIG` names:

```bash
docker run --rm -d --name agentgateway-hosted -p 127.0.0.1:4001:4000 --network auro_default \
  -v "$CONFIG:/config.yaml:ro" \
  -e OPENAI_API_KEY -e ANTHROPIC_API_KEY -e AZURE_OPENAI_RESOURCE \
  -e AZURE_TENANT_ID -e AZURE_CLIENT_ID -e AZURE_CLIENT_SECRET -e SESSION_KEY \
  -e AGENTGATEWAY_JWT_ISSUER -e AGENTGATEWAY_JWT_AUDIENCE -e AGENTGATEWAY_JWKS_URL \
  -e AGENTGATEWAY_AGENT_CLAIM -e AGENTGATEWAY_PERSON_CLAIM -e AGENTGATEWAY_DELEGATION_CLAIM \
  cr.agentgateway.dev/agentgateway:v1.7.0@sha256:60216aafb03d37f94e952ff3d51d2f630a65b10ecaebdc0a864882f92610c45b -f /config.yaml
```

Then get a token and send three requests to each name:

```bash
TOKEN=$(curl -s http://127.0.0.1:8081/realms/auro/protocol/openid-connect/token \
  -d grant_type=client_credentials -d client_id=intake-agent \
  -d client_secret="$KEYCLOAK_INTAKE_AGENT_SECRET" | jq -r .access_token)
for model in model-x model-y model-c; do
  echo "== $model"
  # Claude refuses a forced tool_choice, so model-c asks for the tool in its prompt.
  if [ "$model" = model-c ]; then
    ask='Use the search_cases tool to find Northwind case NW-1001.'; choice='"auto"'
  else
    ask='Find Northwind case NW-1001'; choice='{"type":"function","function":{"name":"search_cases"}}'
  fi
  curl -s http://127.0.0.1:4001/v1/chat/completions -H "authorization: Bearer $TOKEN" -H 'content-type: application/json' \
    -d '{"model":"'"$model"'","messages":[{"role":"user","content":"Say hello"}]}'; echo
  curl -sN http://127.0.0.1:4001/v1/chat/completions -H "authorization: Bearer $TOKEN" -H 'content-type: application/json' \
    -d '{"model":"'"$model"'","stream":true,"messages":[{"role":"user","content":"Say hello"}]}'
  curl -s http://127.0.0.1:4001/v1/chat/completions -H "authorization: Bearer $TOKEN" -H 'content-type: application/json' \
    -d '{"model":"'"$model"'","messages":[{"role":"user","content":"'"$ask"'"}],"tools":[{"type":"function","function":{"name":"search_cases","description":"Find a Northwind housing case by its ID","parameters":{"type":"object","properties":{"case_id":{"type":"string"}},"required":["case_id"]}}}],"tool_choice":'"$choice"'}'; echo
done
```

The first answers with a non-empty `choices[0].message.content`. The second streams `chat.completion.chunk` events ending in `[DONE]`. The third answers with `search_cases` in `choices[0].message.tool_calls[0].function.name`.

`model-c` is Claude Sonnet 5.5, `claude-sonnet-5-5`. It refuses a forced `tool_choice` and a non-default `temperature` with a 400, which the gateway passes back to the caller (AURO-210's live check). So its tool request leaves `tool_choice` on `auto`, and nothing here sends a `temperature`.

One copy covers what the shipped file doesn't name. Stop the gateway with `docker rm -f agentgateway-hosted`, run the copy's commands, which point `CONFIG` at the copy, then start the gateway, get a token and send the requests again.

- **A test deployment.** A subscription with no `gpt-4o` quota can't host `model-y`'s deployment, so `model-y` asks for the deployment it has instead:

  ```bash
  DEPLOYMENT=<deployment name>
  CONFIG=/tmp/agentgateway-test-deployment.yaml
  sed "s/model: gpt-4o\$/model: $DEPLOYMENT/" config/agentgateway/config.yaml > "$CONFIG"
  ```

When you're done, stop the gateway and clear the values:

```bash
docker rm -f agentgateway-hosted
unset OPENAI_API_KEY ANTHROPIC_API_KEY AZURE_OPENAI_RESOURCE AZURE_TENANT_ID AZURE_CLIENT_ID AZURE_CLIENT_SECRET SESSION_KEY CONFIG DEPLOYMENT
unset AGENTGATEWAY_JWT_ISSUER AGENTGATEWAY_JWT_AUDIENCE AGENTGATEWAY_JWKS_URL KEYCLOAK_INTAKE_AGENT_SECRET TOKEN
unset AGENTGATEWAY_AGENT_CLAIM AGENTGATEWAY_PERSON_CLAIM AGENTGATEWAY_DELEGATION_CLAIM
```

## Check a token from the demo tenant

`compose.yaml` fixes the gateway's issuer and claim map to the local realm's. So a token from the demo tenant goes to a second gateway on the Compose network, running `config.local.yaml` with the tenant's three values and Entra's claim map, `azp`, `oid` and `scp`, on port 4001. It needs `make up`, and the apps in [deploy/entra/README.md](../entra/README.md#making-them-in-the-demo-tenant). Each ID is pasted from Vaultwarden, and each day-long secret from the step that made it, at a prompt that doesn't echo, so none is typed into a command line or kept in your shell's history. The checks print whether a value matches, never the value, and the gateway's log is cut down to each call's status, reason and whether `auro.subject` is the app's ID (AURO-122, decision 9). AURO-122 ran it against the demo tenant on 19 Nov 2026, and every check below passed, except the last block's history count, which needs an interactive shell and wasn't run in one. Run it in a terminal app: in the Claude desktop app's Terminal panel, a paste at its hidden prompts never arrived that day.

```bash
for v in TENANT_ID GATEWAY_APP_ID AGENT_APP_ID AGENT_SECRET; do printf '%s: ' "$v"; read -rs "$v"; echo; done
entra_token() { # the intake agent's token for a scope, or Entra's error code
  printf %s "$AGENT_SECRET" | curl -s "https://login.microsoftonline.com/$TENANT_ID/oauth2/v2.0/token" \
    -d grant_type=client_credentials -d client_id="$AGENT_APP_ID" -d scope="$1" \
    --data-urlencode client_secret@- | jq -r '.access_token // ("refused: AADSTS" + ((.error_codes // [0])[0] | tostring))'
}
payload() { jq -R 'split(".")[1] | gsub("-";"+") | gsub("_";"/") | @base64d | fromjson' <<<"$1"; }
claims() { # a token's claims as matches: $1 the token, $2 the client ID its azp should be
  payload "$1" | jq --arg iss "https://login.microsoftonline.com/$TENANT_ID/v2.0" --arg aud "$GATEWAY_APP_ID" --arg azp "$2" \
    '{iss_is_the_tenants_v2: (.iss == $iss), aud_is_auro_gateway: (.aud == $aud), azp_is_the_app: (.azp == $azp), roles, scp, idtyp, has_oid: has("oid")}'
}
calls() { # the gateway's last $1 calls: status, reason, and whether auro.subject is $2
  docker logs agentgateway-entra 2>&1 | grep 'http\.status=' | tail -n "$1" | awk -v id="$2" '{
    s = "?"; r = "none"
    for (i = 1; i <= NF; i++) { if ($i ~ /^http\.status=/) s = substr($i, 13); if ($i ~ /^reason=/) r = substr($i, 8) }
    m = (index($0, "auro.subject=" id) || index($0, "auro.subject=\"" id "\"")) ? "yes" : "no"
    print "status " s ", reason " r ", auro.subject is the app: " m }'
}
entra_token "api://$GATEWAY_APP_ID/.default" | sed 's/^ey.*/a token/'
```

Before the intake agent has `Gateway.Call`, the last command prints `refused: AADSTS501051`. Once it has the role, it prints `a token`. Then start the gateway, with `OLLAMA_MODEL` set as in `.env`:

```bash
export AGENTGATEWAY_JWT_ISSUER=https://login.microsoftonline.com/$TENANT_ID/v2.0
export AGENTGATEWAY_JWKS_URL=https://login.microsoftonline.com/$TENANT_ID/discovery/v2.0/keys
export AGENTGATEWAY_JWT_AUDIENCE=$GATEWAY_APP_ID
export AGENTGATEWAY_AGENT_CLAIM=azp AGENTGATEWAY_PERSON_CLAIM=oid AGENTGATEWAY_DELEGATION_CLAIM=scp
export SESSION_KEY=$(openssl rand -hex 32) OLLAMA_MODEL=qwen2.5:0.5b
docker run --rm -d --name agentgateway-entra -p 127.0.0.1:4001:4000 --network auro_default \
  -v "$PWD/config/agentgateway/config.local.yaml:/config.yaml:ro" \
  -e OLLAMA_MODEL -e SESSION_KEY -e AGENTGATEWAY_JWT_ISSUER -e AGENTGATEWAY_JWT_AUDIENCE -e AGENTGATEWAY_JWKS_URL \
  -e AGENTGATEWAY_AGENT_CLAIM -e AGENTGATEWAY_PERSON_CLAIM -e AGENTGATEWAY_DELEGATION_CLAIM \
  cr.agentgateway.dev/agentgateway:v1.7.0@sha256:60216aafb03d37f94e952ff3d51d2f630a65b10ecaebdc0a864882f92610c45b -f /config.yaml >/dev/null
```

Send it a token for Auro gateway, then one for Microsoft Graph:

```bash
TOKEN=$(entra_token "api://$GATEWAY_APP_ID/.default")
GRAPH_TOKEN=$(entra_token "https://graph.microsoft.com/.default")
claims "$TOKEN" "$AGENT_APP_ID"; claims "$GRAPH_TOKEN" "$AGENT_APP_ID"
for t in "$TOKEN" "$GRAPH_TOKEN"; do
  curl -s -o /dev/null -w '%{http_code}\n' http://127.0.0.1:4001/v1/chat/completions \
    -H "authorization: Bearer $t" -H 'content-type: application/json' \
    -d '{"model":"model-x","messages":[{"role":"user","content":"Say hello"}]}'
done
calls 2 "$AGENT_APP_ID"
```

The first token's claims are `true` for the issuer, the audience and `azp`, its `roles` hold `Gateway.Call`, and its `idtyp` is `app`. The second is Graph's, so its issuer and audience are `false`. The first call gets past the check: whatever it answers, its line's reason is neither `JwtAuth` nor `Authorization`, and `auro.subject` is the app. `make up`'s Authorizer doesn't know the demo tenant's agents, so it answers 403, with the reason `DirectResponse`. The second answers 401, with the reason `JwtAuth`.

Then a person's token, through the connector app, by the authorization code flow, asking for `offline_access` too, as Copilot Studio's connection does. The browser opens Entra's sign-in, and the URL holds IDs, so it isn't printed:

```bash
for v in CONNECTOR_APP_ID CONNECTOR_SECRET; do printf '%s: ' "$v"; read -rs "$v"; echo; done
VERIFIER=$(openssl rand -hex 32)
CHALLENGE=$(printf %s "$VERIFIER" | openssl dgst -sha256 -binary | openssl base64 -A | tr '+/' '-_' | tr -d '=')
SIGN_IN="https://login.microsoftonline.com/$TENANT_ID/oauth2/v2.0/authorize?client_id=$CONNECTOR_APP_ID&response_type=code&redirect_uri=http%3A%2F%2Flocalhost&scope=api%3A%2F%2F$GATEWAY_APP_ID%2FGateway.CallForUser%20offline_access&code_challenge=$CHALLENGE&code_challenge_method=S256&prompt=select_account"
open "$SIGN_IN" 2>/dev/null || xdg-open "$SIGN_IN" 2>/dev/null || wslview "$SIGN_IN"
```

Use a private window, so Maya's Entra session and the `?code=` address stay out of your everyday browser: if `open` used a normal window, copy its address into a private one. Choose "Use another account" if it's signed in as someone else. Someone who isn't assigned to Auro gateway gets Entra's `AADSTS50105` refusal there. Signed in as Maya, the browser goes to `http://localhost/?code=...`, which nothing serves, so the page fails to load. Copy the `code` value from the address bar, paste it at the prompt, then send her token:

```bash
printf 'code: '; read -rs CODE; echo
RESPONSE=$(printf %s "$CONNECTOR_SECRET" | curl -s "https://login.microsoftonline.com/$TENANT_ID/oauth2/v2.0/token" \
  -d grant_type=authorization_code -d client_id="$CONNECTOR_APP_ID" --data-urlencode redirect_uri=http://localhost \
  --data-urlencode scope="api://$GATEWAY_APP_ID/Gateway.CallForUser offline_access" --data-urlencode code="$CODE" \
  -d code_verifier="$VERIFIER" --data-urlencode client_secret@-)
MAYA_TOKEN=$(jq -r '.access_token // ("refused: AADSTS" + ((.error_codes // [0])[0] | tostring))' <<<"$RESPONSE")
jq '{has_refresh_token: has("refresh_token")}' <<<"$RESPONSE"
claims "$MAYA_TOKEN" "$CONNECTOR_APP_ID"
curl -s -o /dev/null -w '%{http_code}\n' http://127.0.0.1:4001/v1/chat/completions \
  -H "authorization: Bearer $MAYA_TOKEN" -H 'content-type: application/json' \
  -d '{"model":"model-x","messages":[{"role":"user","content":"Say hello"}]}'
calls 1 "$CONNECTOR_APP_ID"
mkdir -p ~/.config/auro && (umask 077 && payload "$MAYA_TOKEN" | jq -r '.oid // empty' > ~/.config/auro/maya-oid)
[ -s ~/.config/auro/maya-oid ] && docker logs agentgateway-entra 2>&1 | grep -cFf ~/.config/auro/maya-oid
rm -f ~/.config/auro/maya-oid
```

The response has a refresh token, because the connector app has `offline_access`. Maya's token's claims are `true` for the issuer, the audience and `azp`, its `scp` holds `Gateway.CallForUser`, its `roles` hold `Gateway.Call`, it has an `oid`, and its `idtyp`, if it has one, isn't `app`. Her call gets past the check, and answers 403 from the Authorizer as the intake agent's did: its line's reason is neither `JwtAuth` nor `Authorization`, and `auro.subject` is the connector app. The last count is `0`, because no line holds her object ID.

When you're done, stop the gateway, clear the values, and check that no ID reached your shell's history, which prints `0`. Then delete the walkthrough's credentials, as step 8 of [deploy/entra/README.md](../entra/README.md#making-them-in-the-demo-tenant) says:

```bash
docker rm -f agentgateway-entra >/dev/null
unset TENANT_ID GATEWAY_APP_ID AGENT_APP_ID AGENT_SECRET TOKEN GRAPH_TOKEN SESSION_KEY OLLAMA_MODEL
unset CONNECTOR_APP_ID CONNECTOR_SECRET VERIFIER CHALLENGE SIGN_IN CODE RESPONSE MAYA_TOKEN
unset AGENTGATEWAY_JWT_ISSUER AGENTGATEWAY_JWKS_URL AGENTGATEWAY_JWT_AUDIENCE
unset AGENTGATEWAY_AGENT_CLAIM AGENTGATEWAY_PERSON_CLAIM AGENTGATEWAY_DELEGATION_CLAIM
unset -f entra_token payload claims calls
fc -ln 1 | grep -cE '[0-9a-f]{8}-([0-9a-f]{4}-){3}[0-9a-f]{12}'
```

## Stop

| Command | Does |
|---|---|
| `make logs` | Follow the logs. Add `OBSERVE=1` for Langfuse's too |
| `make down` | Stop every service, Langfuse included, and keep the data |
| `make down VOLUMES=1` | Stop every service and drop the data: the database, the models and Langfuse's traces |
