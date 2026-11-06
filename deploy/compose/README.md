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
| agentgateway | `http://127.0.0.1:4000/v1/chat/completions`, configured in [config/agentgateway/](../../config/agentgateway/config.yaml) | No sign-in yet. D-001 adds the Authorizer |
| Langfuse | `http://127.0.0.1:3000`, with `OBSERVE=1` | `LANGFUSE_USER_EMAIL` and `LANGFUSE_USER_PASSWORD` from `.env`. The API takes `LANGFUSE_PUBLIC_KEY` and `LANGFUSE_SECRET_KEY` |
| OTel collector | The Compose network only, OTLP on 4317 and 4318, with `OBSERVE=1`. Configured in [config/otel/](../../config/otel/collector.yaml) | No sign-in |

The rest are on the Compose network only, with no address on your laptop. `ollama-pull` runs once at start-up and exits, and `langfuse-worker`, `langfuse-db`, ClickHouse, Redis and MinIO start with `OBSERVE=1`.

## Check

```bash
docker compose --env-file .env -f deploy/compose/compose.yaml ps
curl http://127.0.0.1:8081/realms/auro
curl -s http://127.0.0.1:4000/v1/chat/completions \
  -H 'content-type: application/json' \
  -d '{"model":"qwen2.5:0.5b","messages":[{"role":"user","content":"Say hello"}]}'
```

Postgres, Keycloak and Ollama should show `healthy`, and agentgateway `running`; its image has no shell for a healthcheck. Keycloak should answer with JSON for the `auro` realm. The chat request goes through agentgateway to Ollama and should answer with a non-empty `choices[0].message.content`. Use the model from `OLLAMA_MODEL` in `.env`. Without `OBSERVE=1`, agentgateway logs that it can't reach the collector; calls still go through.

## See calls in Langfuse

```bash
make up OBSERVE=1
curl -s http://127.0.0.1:4000/v1/chat/completions \
  -H 'content-type: application/json' \
  -d '{"model":"qwen2.5:0.5b","messages":[{"role":"user","content":"Say hello"}]}'
curl -s -u pk-lf-change-me:sk-lf-change-me \
  'http://127.0.0.1:3000/api/public/v2/observations?fields=core,basic,model,usage'
```

The keys are the placeholders from `deploy/.env.example`; use yours if you changed them. Within a minute the last command lists an observation for the call, with the model and its input and output token counts. Ask for `fields=core,io,metadata` to check what it carries: never the prompt or the reply (ADR-022). Sign in at `http://127.0.0.1:3000` to see the same trace in the `auro-local` project.

To check that traces survive a restart, run `make down`, then `make up OBSERVE=1`, and the last command again. The first `make up OBSERVE=1` downloads about 1 GB of images for Langfuse, ClickHouse, Redis, MinIO and the collector.

## When Ollama won't start or has no model

- **`make up` fails with `address already in use` on 11434.** Ollama is already running on your machine, often the desktop app. Quit it, then run `make up` again.
- **`make up` fails at `ollama-pull`.** The first start needs the internet to download the model. Read `docker compose --env-file .env -f deploy/compose/compose.yaml logs ollama-pull`, then run `make up` again once you're online. After that, `make up` works offline.
- **A chat request answers 404.** The request names a model that isn't pulled. Set `OLLAMA_MODEL` in `.env` and run `make up`, or pull it by hand with `docker compose --env-file .env -f deploy/compose/compose.yaml exec ollama ollama pull <model>`.

## Stop

| Command | Does |
|---|---|
| `make logs` | Follow the logs. Add `OBSERVE=1` for Langfuse's too |
| `make down` | Stop every service, Langfuse included, and keep the data |
| `make down VOLUMES=1` | Stop every service and drop the data: the database, the models and Langfuse's traces |
