# Teams bot

Approvals in Teams. It's a stub until the Teams work lands: it has no port yet, so it logs one line and exits. The rules are in [python/CLAUDE.md](../CLAUDE.md).

## Run

Run this from the repo root with mise active ([Getting started](../../README.md#getting-started)).

```bash
uv --directory python run --package auro-teams-bot auro-teams-bot
```

Expect `{"msg": "nothing to serve yet", "status": "ok", "service": "teams-bot", "version": "0.0.0"}`, then exit code 0.

## Test

```bash
uv --directory python run --all-packages pytest teams-bot/tests
```

`make check-python` runs everything CI runs for Python.

## Image

```bash
make image-teams-bot
docker run --rm registry.typeb-lab.online/auro-teams-bot:dev
```
