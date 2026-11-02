# Connect

Vendor compliance API adapters, Microsoft 365 Copilot first. Connect reads a vendor's export and audit APIs after the fact and records what it finds. Today it only serves `/healthz`. The rules are in [python/CLAUDE.md](../CLAUDE.md).

## Run

Run this from the repo root with mise active ([Getting started](../../README.md#getting-started)).

```bash
uv --directory python run --package auro-connect auro-connect
```

| Check | Expect |
|---|---|
| `curl http://127.0.0.1:8000/healthz` | `{"status":"ok","service":"connect","version":"0.0.0"}` |
| Open `http://127.0.0.1:8000/docs` | FastAPI's API docs |

`HOST` and `PORT` set the address, and the default is `127.0.0.1:8000`. Connect, Evidence and Redact all default to 8000, so give each its own `PORT` to run them together, such as `PORT=8001`. A second service on the same port exits with code 3.

## Test

```bash
uv --directory python run --all-packages pytest connect/tests
```

`make check-python` runs everything CI runs for Python.

## Image

```bash
make image-connect
docker run --rm -p 127.0.0.1:8000:8000 registry.typeb-lab.online/auro-connect:dev
```
