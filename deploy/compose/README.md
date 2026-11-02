# Local stack

Postgres 16 and Keycloak on Docker Compose (ADR-006). A-005 adds agentgateway, OpenFGA, Langfuse, OTel and Ollama to the same file.

## Run

Run these from the repo root with mise active ([Getting started](../../README.md#getting-started)). `make up` waits until every service is healthy.

```bash
cp deploy/.env.example .env
make up
```

| Service | Address | Sign in with |
|---|---|---|
| Postgres | `127.0.0.1:5432`, database `auro` | `POSTGRES_USER` and `POSTGRES_PASSWORD` from `.env` |
| Keycloak | `http://127.0.0.1:8081` | See [config/keycloak/README.md](../../config/keycloak/README.md) |

## Check

```bash
docker compose --env-file .env -f deploy/compose/compose.yaml ps
curl http://127.0.0.1:8081/realms/auro
```

Both services should show `healthy`, and Keycloak should answer with JSON for the `auro` realm.

## Stop

| Command | Does |
|---|---|
| `make logs` | Follow the logs |
| `make down` | Stop the stack and keep the database |
| `make down VOLUMES=1` | Stop the stack and drop the database |
