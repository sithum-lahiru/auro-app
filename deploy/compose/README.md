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
| agentgateway | `http://127.0.0.1:4000/v1/chat/completions`, configured in [config/agentgateway/config.local.yaml](../../config/agentgateway/config.local.yaml). Ask for `model-x` or `model-y` | No sign-in yet. AURO-8 adds sign-in and the Authorizer |
| Langfuse | `http://127.0.0.1:3000`, with `OBSERVE=1` | `LANGFUSE_USER_EMAIL` and `LANGFUSE_USER_PASSWORD` from `.env`. The API takes `LANGFUSE_PUBLIC_KEY` and `LANGFUSE_SECRET_KEY` |
| OTel collector | The Compose network only, OTLP on 4317 and 4318, with `OBSERVE=1`. Configured in [config/otel/](../../config/otel/collector.yaml) | No sign-in |

The rest are on the Compose network only, with no address on your laptop. `ollama-pull` runs once at start-up and exits, and `langfuse-worker`, `langfuse-db`, ClickHouse, Redis and MinIO start with `OBSERVE=1`.

## Check

```bash
docker compose --env-file .env -f deploy/compose/compose.yaml ps
curl http://127.0.0.1:8081/realms/auro
curl -s http://127.0.0.1:4000/v1/chat/completions \
  -H 'content-type: application/json' \
  -d '{"model":"model-x","messages":[{"role":"user","content":"Say hello"}]}'
```

Postgres, Keycloak and Ollama should show `healthy`, and agentgateway `running`; its image has no shell for a healthcheck. Keycloak should answer with JSON for the `auro` realm. The chat request goes through agentgateway to Ollama and should answer with a non-empty `choices[0].message.content`. Callers ask for a registry key, `model-x` or `model-y`, and on a laptop both reach the model named by `OLLAMA_MODEL`. Any other name gets 404 with `model_not_found`, the local model's own name included. Without `OBSERVE=1`, agentgateway logs that it can't reach the collector; calls still go through.

## See calls in Langfuse

```bash
make up OBSERVE=1
curl -s http://127.0.0.1:4000/v1/chat/completions \
  -H 'content-type: application/json' \
  -d '{"model":"model-x","messages":[{"role":"user","content":"Say hello"}]}'
curl -s -u pk-lf-change-me:sk-lf-change-me \
  'http://127.0.0.1:3000/api/public/v2/observations?fields=core,basic,model,usage'
```

The keys are the placeholders from `deploy/.env.example`; use yours if you changed them. Within a minute the last command lists an observation for the call, with the model and its input and output token counts. Ask for `fields=core,io,metadata` to check what it carries: never the prompt or the reply (ADR-022). Sign in at `http://127.0.0.1:3000` to see the same trace in the `auro-local` project.

To check that traces survive a restart, run `make down`, then `make up OBSERVE=1`, and the last command again. The first `make up OBSERVE=1` downloads about 1 GB of images for Langfuse, ClickHouse, Redis, MinIO and the collector.

## When Ollama won't start or has no model

- **`make up` fails with `address already in use` on 11434.** Ollama is already running on your machine, often the desktop app. Quit it, then run `make up` again.
- **`make up` fails at `ollama-pull`.** The first start needs the internet to download the model. Read `docker compose --env-file .env -f deploy/compose/compose.yaml logs ollama-pull`, then run `make up` again once you're online. After that, `make up` works offline.
- **A chat request answers 404 with `model_not_found`.** The request names something other than `model-x` or `model-y`.
- **A chat request for `model-x` answers 404 from Ollama.** The model named by `OLLAMA_MODEL` isn't pulled. Set `OLLAMA_MODEL` in `.env` and run `make up`, or pull it by hand with `docker compose --env-file .env -f deploy/compose/compose.yaml exec ollama ollama pull <model>`.

## Check the hosted routes

[config/agentgateway/config.yaml](../../config/agentgateway/config.yaml) is the file DAE runs: `model-x` on OpenAI, `model-y` on Azure OpenAI, and Anthropic declared beside them. `make up` doesn't run it. To check it with real keys, run the same pinned image on its own, on port 4001, because `make up` holds 4000. Secrets go in your shell for the run, read without echo, and reach the container by name, never through `.env` or the command line.

```bash
export AZURE_OPENAI_RESOURCE=<resource name> AZURE_TENANT_ID=<tenant ID> AZURE_CLIENT_ID=<app ID>
read -rs OPENAI_API_KEY && export OPENAI_API_KEY
read -rs ANTHROPIC_API_KEY && export ANTHROPIC_API_KEY
read -rs AZURE_CLIENT_SECRET && export AZURE_CLIENT_SECRET
export SESSION_KEY=$(openssl rand -hex 32)
CONFIG="$PWD/config/agentgateway/config.yaml"
```

Without an Azure resource, export any value for `AZURE_OPENAI_RESOURCE`, the one Azure variable the file names, or the gateway won't start. `model-y` then answers 500 "backend authentication failed".

Start the gateway on the file `CONFIG` names:

```bash
docker run --rm -d --name agentgateway-hosted -p 127.0.0.1:4001:4000 \
  -v "$CONFIG:/config.yaml:ro" \
  -e OPENAI_API_KEY -e ANTHROPIC_API_KEY -e AZURE_OPENAI_RESOURCE \
  -e AZURE_TENANT_ID -e AZURE_CLIENT_ID -e AZURE_CLIENT_SECRET -e SESSION_KEY \
  cr.agentgateway.dev/agentgateway:v1.7.0@sha256:60216aafb03d37f94e952ff3d51d2f630a65b10ecaebdc0a864882f92610c45b -f /config.yaml
```

Then send three requests to each name:

```bash
for model in model-x model-y; do
  echo "== $model"
  curl -s http://127.0.0.1:4001/v1/chat/completions -H 'content-type: application/json' \
    -d '{"model":"'"$model"'","messages":[{"role":"user","content":"Say hello"}]}'; echo
  curl -sN http://127.0.0.1:4001/v1/chat/completions -H 'content-type: application/json' \
    -d '{"model":"'"$model"'","stream":true,"messages":[{"role":"user","content":"Say hello"}]}'
  curl -s http://127.0.0.1:4001/v1/chat/completions -H 'content-type: application/json' \
    -d '{"model":"'"$model"'","messages":[{"role":"user","content":"Find Northwind case NW-1001"}],"tools":[{"type":"function","function":{"name":"search_cases","description":"Find a Northwind housing case by its ID","parameters":{"type":"object","properties":{"case_id":{"type":"string"}},"required":["case_id"]}}}],"tool_choice":{"type":"function","function":{"name":"search_cases"}}}'; echo
done
```

The first answers with a non-empty `choices[0].message.content`. The second streams `chat.completion.chunk` events ending in `[DONE]`. The third answers with `search_cases` in `choices[0].message.tool_calls[0].function.name`.

Two copies cover what the shipped file doesn't name. For each, stop the gateway with `docker rm -f agentgateway-hosted`, run the copy's commands, which point `CONFIG` at the copy, then start the gateway and send the requests again.

- **Anthropic.** `model-x` points at the `anthropic` provider and its model. That's two lines:

  ```bash
  CONFIG=/tmp/agentgateway-anthropic.yaml
  sed -e 's/reference: openai/reference: anthropic/' -e 's/model: gpt-4o-2024-11-20/model: claude-sonnet-4-5-20250929/' config/agentgateway/config.yaml > "$CONFIG"
  ```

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
```

## Stop

| Command | Does |
|---|---|
| `make logs` | Follow the logs. Add `OBSERVE=1` for Langfuse's too |
| `make down` | Stop every service, Langfuse included, and keep the data |
| `make down VOLUMES=1` | Stop every service and drop the data: the database, the models and Langfuse's traces |
