# Console

A Vite React app, built to static files and embedded in the registry binary (ADR-015, ADR-016, ADR-017). Today it has one page, "Nothing to show yet". The rules are in [CLAUDE.md](CLAUDE.md).

## Run

Run these from the repo root with mise active ([Getting started](../README.md#getting-started)).

```bash
yarn install --immutable
yarn workspace auro-console dev
```

Open `http://localhost:5173/`. The dev server proxies `/api` to the registry on `127.0.0.1:8080`, so start the [registry](../cmd/registry/README.md) too once a page calls the API. No page does yet.

## Test

| Command | Runs |
|---|---|
| `yarn workspace auro-console run test` | Vitest |
| `yarn workspace auro-console run typecheck` | `tsc --noEmit` |
| `make e2e` | Playwright against the dev server, local only. It installs Chromium the first time |
| `make check-console` | Everything CI runs for the console |

## Build

```bash
make build-console
```

The build lands in `internal/console/dist`, which the registry embeds. There's no console image: it ships inside the registry's.
