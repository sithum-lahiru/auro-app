# Registry

The Auro API, sign-in, approvals and the console it serves (ADR-002, ADR-015). Today it signs people in to the console (AURO-71) and serves `/api/v1/me` and `/healthz`. Approvals arrive with their ticket.

## Run

Run these from the repo root with mise active ([Getting started](../../README.md#getting-started)), with the local stack up and its database built. The console builds first because the binary embeds it.

```bash
make up
make db-reset
yarn install --immutable
make build-console
make run-registry
```

| Check | Expect |
|---|---|
| `curl http://127.0.0.1:8080/healthz` | `{"service":"registry","status":"ok","version":"..."}` |
| Open `http://127.0.0.1:8080/` | Keycloak's sign-in page. Sign in as `maya.chen` with `northwind-dev`, and the console shows "Maya Chen" and `admin` |

`make run-registry` runs `go run ./cmd/registry` with the values below, read from `.env`. Without a console build in `internal/console/dist`, `/` answers 404 once you've signed in.

## Configuration

The registry reads these only when serving, and stops at start-up, naming the value, if one is missing or wrong. `-version`, `-migrate` and `-healthcheck` need none of them.

| Env | Holds |
|---|---|
| `AURO_PUBLIC_URL` | The console's origin, such as `http://127.0.0.1:8080`. The redirect URI is built from it, never from the request. `http://` is allowed only on `127.0.0.1` and `localhost`, and `https://` makes every cookie Secure and `__Host-` |
| `AURO_ISSUERS_FILE` | The issuer file, `config/identity/issuers.yaml` on a laptop. The image sets `/etc/auro/issuers.yaml` |
| `DATABASE_URL` | Postgres as `auro_registry_login`, which `make db-reset` creates |
| `ADDR` | The address to listen on. The default is `127.0.0.1:8080`, and the image sets `:8080` |
| `KEYCLOAK_PUBLIC_URL`, `KEYCLOAK_AURO_CLIENT_SECRET` | Named by the issuer file, for its URL and client secret |

To sign in through the console's dev server instead, run `make run-registry AURO_PUBLIC_URL=http://127.0.0.1:5173`, or set it in `.env`, and open the [console](../../console/README.md) on 5173.

## Sign in with Entra

This is ADR-012's laptop test against the demo tenant. It needs the tenant's Auro console app, with `http://127.0.0.1:8080/auth/callback` as a redirect URI and a short-lived client secret, deleted afterwards (ADR-013).

1. Copy the `entra` block from [issuers.example.yaml](../../config/identity/issuers.example.yaml) into a file outside the repo, because it names a real tenant. Set `login: entra`, the tenant and client IDs, and `credential: { kind: secret, env: ENTRA_AURO_CLIENT_SECRET }`.
2. `make run-registry` passes on only the Keycloak values, so run the binary directly. Take `DATABASE_URL` from `.env`, and paste the secret at the silent prompt so it stays out of shell history:

   ```bash
   read -s ENTRA_AURO_CLIENT_SECRET && export ENTRA_AURO_CLIENT_SECRET
   AURO_ISSUERS_FILE=<the file> AURO_PUBLIC_URL=http://127.0.0.1:8080 DATABASE_URL=<from .env> go run ./cmd/registry
   ```

3. Opening `http://127.0.0.1:8080/` goes to Microsoft's sign-in, and the console shows the person's name and app role.

## Migrate

`registry -migrate` runs the pending database migrations and exits. It reads only `AURO_MIGRATE_DATABASE_URL`, a login that holds `auro_migrate`, and it runs before anything else reads configuration. The image has no shell, so this is how the one-shot `migrate` service runs migrations on DAE.

On a laptop, use the make targets, which read `.env`:

```bash
make db-migrate   # pending migrations only
make db-reset     # recreate the database, bootstrap, logins, migrate, seed
```

## Test

```bash
make check-go
```

The configuration and health check tests are here. The routes' tests are in `internal/api`, sign-in's in `internal/auth`, and the console handler's in `internal/console`. AURO-71's locked acceptance tests build this binary and run it against their own database and issuer:

```bash
go test -tags acceptance ./tests/acceptance/auro-71-console-login/
```

`make e2e-sign-in` runs the browser walkthrough on the local Keycloak, as the [console](../../console/README.md) describes.

## Image

```bash
make image-registry
```

The image carries a copy of `config/identity/issuers.yaml` at `/etc/auro/issuers.yaml`, and needs the rest of the values above to serve, as `deploy/compose/coolify.yaml` gives them. The image has no shell, so Compose checks it with `/registry -healthcheck`. That calls `/healthz` on the `ADDR` port through `127.0.0.1`, and exits 0 only on a 200.
