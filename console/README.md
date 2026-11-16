# Console

A Vite React app, built to static files and embedded in the registry binary (ADR-015, ADR-016, ADR-017). It loads only for a signed-in person, in a frame with their name, roles, Sign out and links to the screens their roles can read. `/` sends an approver with no other role to Approvals, and everyone else to Decisions. The rules are in [CLAUDE.md](CLAUDE.md).

## Run

Run these from the repo root with mise active ([Getting started](../README.md#getting-started)).

```bash
yarn install --immutable
yarn workspace auro-console dev
```

Open `http://127.0.0.1:5173/`, not `localhost`, because cookies are scoped to the host. The dev server proxies `/api` and `/auth/` to the registry on `127.0.0.1:8080`, so start the [registry](../cmd/registry/README.md) first, with `make run-registry AURO_PUBLIC_URL=http://127.0.0.1:5173`, so sign-in comes back to 5173. The Go server handles sign-in and holds the session; the console only asks `/api/v1/me` who you are.

## Test

| Command | Runs |
|---|---|
| `yarn workspace auro-console run test` | Vitest |
| `yarn workspace auro-console run typecheck` | `tsc --noEmit` |
| `make e2e` | Playwright smoke tests against the dev server, with `/api/v1/me` stubbed, local only. It installs Chromium the first time |
| `make e2e-sign-in` | The sign-in walkthrough on the local Keycloak, against `ORIGIN`: `http://127.0.0.1:8080` by default, or `http://127.0.0.1:5173` with the dev server. The registry's `AURO_PUBLIC_URL` must match, so restart it between the two |
| `make check-console` | Everything CI runs for the console |

## Build

```bash
make build-console
```

The build lands in `internal/console/dist`, which the registry embeds. There's no console image: it ships inside the registry's.
