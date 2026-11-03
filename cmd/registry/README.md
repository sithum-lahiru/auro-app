# Registry

The Auro API, sign-in, approvals and the console it serves (ADR-002, ADR-015). Today it serves `/healthz` and the embedded console. The rest arrives with its tickets.

## Run

Run these from the repo root with mise active ([Getting started](../../README.md#getting-started)). The console builds first because the binary embeds it.

```bash
yarn install --immutable
make build-console build-go
./bin/registry
```

| Check | Expect |
|---|---|
| `curl http://127.0.0.1:8080/healthz` | `{"service":"registry","status":"ok","version":"..."}` |
| Open `http://127.0.0.1:8080/` | The "Nothing to show yet" page |

`ADDR` sets the address, and the default is `127.0.0.1:8080`. The console's dev server expects the registry there.

`go run ./cmd/registry` skips the build, but `/` answers 404 until `internal/console/dist` holds a console build.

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

The health check's tests are here, and the console handler's are in `internal/console`.

## Image

```bash
make image-registry
docker run --rm -p 127.0.0.1:8080:8080 registry.typeb-lab.online/auro-registry:dev
```

The image has no shell, so Compose checks it with `/registry -healthcheck`. That calls `/healthz` on the `ADDR` port through `127.0.0.1`, and exits 0 only on a 200.
