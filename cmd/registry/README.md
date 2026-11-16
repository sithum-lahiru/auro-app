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
| `AURO_ISSUERS_FILE` | The issuer file, `config/identity/issuers.yaml` on a laptop. The image sets `/etc/auro/issuers.yaml`, and also carries `/etc/auro/issuers.entra.yaml` for [signing in from an Azure VM](#sign-in-from-an-azure-vm) |
| `DATABASE_URL` | Postgres as `auro_registry_login`, which `make db-reset` creates |
| `ADDR` | The address to listen on. The default is `127.0.0.1:8080`, and the image sets `:8080` |
| `KEYCLOAK_PUBLIC_URL`, `KEYCLOAK_AURO_CLIENT_SECRET` | Named by the issuer file, for its URL and client secret |
| `ENTRA_TENANT_ID`, `ENTRA_CONSOLE_CLIENT_ID`, `AURO_CONSOLE_IDENTITY_CLIENT_ID` | Named by `issuers.entra.yaml`: the tenant, the console app's client ID, and the client ID of the VM identity its federated credential trusts. None is secret, but each is a client's, so they live in the deployment, never in the repo |
| `AURO_CONNECT_TOKEN_SHA256` | Optional. The SHA-256 of Connect's token, as 64 hex characters ([Connect](../../python/connect/README.md#read-the-demo-tenant-from-a-laptop) says how to make both). With it set, the registry needs its database at start-up, to make the `connect` principal. Unset, Connect's operations answer 401 |
| `AURO_AUTHORIZER_ADDR` | Optional. The Authorizer's host and port, for deciding Connect's interactions. Unset, every interactions batch answers 503, while runs and labels still work |

`make run-registry` doesn't pass the last two on from `.env`. They reach the registry from the shell, as in `AURO_CONNECT_TOKEN_SHA256=<hash> AURO_AUTHORIZER_ADDR=<host:port> make run-registry`.

To sign in through the console's dev server instead, run `make run-registry AURO_PUBLIC_URL=http://127.0.0.1:5173`, or set it in `.env`, and open the [console](../../console/README.md) on 5173.

### Cutting Connect off

Retire Connect's principal, the `app` with key `connect`, in the Postgres terminal:

```sql
UPDATE registry.principal SET status = 'retired', retired_at = now(), updated_at = now() WHERE key = 'connect';
```

Connect's next call answers 401 `no-session` and writes nothing, with no restart. Then unset `AURO_CONNECT_TOKEN_SHA256` before the registry next restarts: with the hash set and the principal retired, it refuses to start. Auro never reactivates a retired principal.

## Sign in with Entra

This is ADR-012's laptop test against the demo tenant. It needs the tenant's Auro console app, with `http://127.0.0.1:8080/auth/callback` as a redirect URI and a short-lived client secret, deleted afterwards (ADR-013).

1. Copy the `entra` block from [issuers.example.yaml](../../config/identity/issuers.example.yaml) into a file outside the repo, because it names a real tenant. Set `login: entra`, the tenant and client IDs, and `credential: { kind: secret, env: ENTRA_AURO_CLIENT_SECRET }`.
2. `make run-registry` passes on only the Keycloak values, so run the binary directly. Take `DATABASE_URL` from `.env`, and paste the secret at the silent prompt so it stays out of shell history:

   ```bash
   read -s ENTRA_AURO_CLIENT_SECRET && export ENTRA_AURO_CLIENT_SECRET
   AURO_ISSUERS_FILE=<the file> AURO_PUBLIC_URL=http://127.0.0.1:8080 DATABASE_URL=<from .env> go run ./cmd/registry
   ```

3. Opening `http://127.0.0.1:8080/` goes to Microsoft's sign-in, and the console shows the person's name and app role.

## Sign in from an Azure VM

A deployed console signs in with no secret (ADR-013). `issuers.entra.yaml` gives the console app's credential as `{ kind: assertion, source: azure_vm, env: AURO_CONSOLE_IDENTITY_CLIENT_ID }`. At each `/auth/callback`, the registry asks the VM's metadata service, at `169.254.169.254`, for that identity's token for `api://AzureADTokenExchange`, and sends it as the code exchange's `client_assertion`. Entra checks it against the console app's federated credential.

It needs:

- a user-assigned managed identity, assigned to the VM;
- a federated credential on the console app that trusts that identity, as [deploy/entra](../../deploy/entra/README.md) gives it;
- `AURO_ISSUERS_FILE=/etc/auro/issuers.entra.yaml` and the three values above.

The registry starts without reaching the metadata service, and asks it once per sign-in. The metadata client ignores proxy variables and follows no redirects. When it fails, sign-in shows the failure page, and the registry logs `identity.assertion_failed` at warn, with `source` and the metadata service's `status` when it answered. Entra's refusals, such as `AADSTS70021` for a credential that trusts another identity, show as `exchange_failed`. Off Azure, as on a laptop, that address gives no such token, so every sign-in fails this way.

## Migrate

`registry -migrate` runs the pending database migrations and exits. It reads only `AURO_MIGRATE_DATABASE_URL`, a login that holds `auro_migrate`, and it runs before anything else reads configuration. The image has no shell, so this is how the one-shot `migrate` service runs migrations on DAE.

On a laptop, use the make targets, which read `.env`:

```bash
make db-migrate   # pending migrations only
make db-reset     # recreate the database, bootstrap, logins, migrate, seed
```

To link Northwind's people and labels to the demo tenant for Connect (AURO-76), set these in `.env` before `make db-reset`. They're optional: unset, the seed adds no Microsoft identity or label mapping. `scripts/db-reset.sh` passes them to the seed by name, so no value is printed.

| Value | Holds |
|---|---|
| `AURO_SEED_MICROSOFT_TENANT` | The demo tenant's id |
| `AURO_SEED_MICROSOFT_LABELS` | `<label id>=<data class>` pairs, separated by commas, with Personal Information's id `=pii` |
| `AURO_SEED_MICROSOFT_PEOPLE` | `<person key>=<object id>` pairs, such as `maya.chen=<object id>` |

## Test

```bash
make check-go
```

The configuration and health check tests are here. The routes' tests are in `internal/api`, sign-in's in `internal/auth`, and the console handler's in `internal/console`. AURO-71's locked acceptance tests build this binary and run it against their own database and issuer:

```bash
go test -tags acceptance ./tests/acceptance/auro-71-console-login/
go test -tags acceptance ./tests/acceptance/auro-119-console-assertion/...
```

AURO-119's cover the assertion: the issuer file through this binary, and the code exchange and the metadata request at package level, against fakes.

`make e2e-sign-in` runs the browser walkthrough on the local Keycloak, as the [console](../../console/README.md) describes.

## Image

```bash
make image-registry
```

The image carries copies of `config/identity/issuers.yaml` at `/etc/auro/issuers.yaml`, the default, and of `issuers.entra.yaml` at `/etc/auro/issuers.entra.yaml`. It needs the rest of the values above to serve, as `deploy/compose/coolify.yaml` gives them. The image has no shell, so Compose checks it with `/registry -healthcheck`. That calls `/healthz` on the `ADDR` port through `127.0.0.1`, and exits 0 only on a 200.
