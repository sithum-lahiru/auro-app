# Connect

Vendor compliance API adapters, Microsoft 365 Copilot first. Connect reads a tenant's label catalogue, its Copilot interaction export and its Purview audit, each on its own schedule, and sends what it finds to the Auro API, which records and decides it (AURO-76). It sends ids, labels and counts, never a prompt, a file name or a URL. The rules are in [python/CLAUDE.md](../CLAUDE.md).

## Run

Run this from the repo root with mise active ([Getting started](../../README.md#getting-started)).

```bash
uv --directory python run --package auro-connect auro-connect
```

| Check | Expect |
|---|---|
| `curl http://127.0.0.1:8000/healthz` | `{"status":"ok","service":"connect","version":"0.0.0"}` |
| Open `http://127.0.0.1:8000/docs` | FastAPI's API docs |

Without `CONNECT_CONFIG`, Connect serves `/healthz` and reads nothing. `HOST` and `PORT` set the address, and the default is `127.0.0.1:8000`. Connect, Evidence and Redact all default to 8000, so give each its own `PORT` to run them together, such as `PORT=8001`. A second service on the same port exits with code 3.

## Read the demo tenant from a laptop

This needs the registry on `127.0.0.1:8080` with its two Connect values ([registry](../../cmd/registry/README.md#configuration)), an Authorizer for it to call, and Connect's certificate ([Entra apps](../../deploy/entra/README.md#auro-connect)).

1. Make Connect's token and its ref key, one run of this each. Both are secrets, and the ref key is set once: changing it breaks the match with older rows.

   ```bash
   openssl rand -base64 32 | tr '+/' '-_' | tr -d '='
   ```

2. Give the registry the token's SHA-256 as `AURO_CONNECT_TOKEN_SHA256`. Paste the token at the silent prompt:

   ```bash
   read -s AURO_API_TOKEN && printf %s "$AURO_API_TOKEN" | openssl dgst -sha256 -r | cut -d' ' -f1
   ```

3. Copy [connect.example.toml](../../config/connect/connect.example.toml) to a file outside the repo, because its sites name a real tenant, and set each `site`.
4. Run Connect with the values below.

   ```bash
   PORT=8001 AURO_API_URL=http://127.0.0.1:8080 CONNECT_CONFIG=<the file> uv --directory python run --package auro-connect auro-connect
   ```

| Env | Holds |
|---|---|
| `CONNECT_CONFIG` | The config file. Connect stops at start-up, naming the setting, if anything in it is missing, unknown or malformed |
| `AURO_API_URL` | The registry's origin. It must be `https://`, except on `127.0.0.1` and `localhost`, since the token goes with every call |
| `AURO_API_TOKEN` | Connect's token. The registry holds only its SHA-256 |
| `ENTRA_TENANT_ID`, `CONNECT_CLIENT_ID`, `CONNECT_CERT_PATH`, `CONNECT_REF_KEY` | Named by the example config: the tenant, Connect's app, its certificate's PEM file with the private key, and the key that refs are hashed with |
| `CONNECT_CERTIFICATE` | The certificate and its private key as PEM text, where it's a secret variable and not a file, as on DAE. The config then has `pem = "${CONNECT_CERTIFICATE}"` in place of `path`, and `pem` takes nothing but one `${NAME}` |

Every source runs once at start-up, then on its schedule. The first export and audit runs read 7 days back.

### Start the audit early

A new `Audit.General` subscription can take 12 hours to give its first content. Connect starts it in its first audit run. To start it before the registry is up, run this once with the same values:

```bash
uv --directory python run --package auro-connect python -c '
import asyncio
from auro_connect.config import load_from_env
from auro_connect.microsoft.audit import ensure_subscription
from auro_connect.microsoft.credential import credential
from auro_connect.microsoft.graph import Management

async def main() -> None:
    config = load_from_env()
    signed_in = credential(config)
    management = Management(signed_in, config.tenant_id)
    try:
        await ensure_subscription(management)
    finally:
        await management.aclose()
        await signed_in.close()

asyncio.run(main())'
```

## Is a source stopped?

Each run writes one JSON line, with counts, ids and a code and nothing else:

```json
{"time": "2026-11-13T09:00:04.512+00:00", "event": "connect.run", "kind": "audit", "run_id": "5eed0000-0000-4000-8000-00000000c001", "outcome": "ok", "read": 12, "sent": 9, "dropped": 0, "ref_conflicts": 0, "unmapped": 3, "unresolved": 0, "users_skipped": 0, "duration_ms": 4012}
```

| Outcome | Means |
|---|---|
| `ok` | The run succeeded, and the source's cursor moved |
| `run_in_progress` | Another run of the source is open, so this tick was skipped. Auro calls a run abandoned after an hour |
| `microsoft_…` | Microsoft refused, throttled or didn't answer. The next tick reads the same span again |
| `authorizer_unavailable` | Auro couldn't reach its Authorizer. The next tick retries |
| `rejected_batch` | Auro refused a batch, which only a bug causes. The source stops here until it's fixed, and a `connect.rejected_batch` line names the interaction's index and the field |
| `auro_…` | Auro refused Connect's token, or didn't answer |
| `connect_error`, `connect_stopped` | A bug in Connect, with its class on a `connect.error` line, or a run open when Connect shut down |

A failed run keeps its cursor, so a failure that repeats stops the source. `unresolved` counts interactions held back because a file couldn't be looked up, and any count is worth a look: it can be a Word prompt with no row. `users_skipped` counts users whose Copilot history Graph refused in an export run, whose prompts then reach Auro only through the audit. `dropped` counts items over an interaction's cap of 32, and in a labels run, labels left out of the catalogue for an empty, oversized or repeated id. This lists all three:

```bash
jq -cR 'fromjson? | select(.event == "connect.run" and (.outcome != "ok" or .unresolved > 0 or .users_skipped > 0))' <Connect's log>
```

This query, in the Postgres terminal, also catches a Connect that has stopped and logs nothing. It lists each source whose last success is older than twice its schedule, with its latest error. Change the two windows if the config's schedules change.

```sql
SELECT s.vendor, s.kind, s.account_ref, s.cursor_updated_at,
       (SELECT r.error FROM connect.sync_run r
         WHERE r.source_id = s.id ORDER BY r.started_at DESC LIMIT 1) AS last_error
FROM connect.source s
WHERE s.enabled
  AND NOT EXISTS (SELECT 1 FROM connect.sync_run r
                   WHERE r.source_id = s.id AND r.status = 'succeeded'
                     AND r.finished_at > now() - CASE s.kind
                                                    WHEN 'labels' THEN interval '2 hours'
                                                    ELSE interval '30 minutes' END);
```

## A flagged row nobody typed

Copilot in Word can log a prompt that nobody typed, most likely from its automatic summary when a file opens. Microsoft records it as the person's prompt, and neither the audit nor the export marks it as automatic. So using Copilot with a labelled file open can add a flagged row, even when nothing was typed. Connect keeps the row, because it can't reliably tell these prompts from typed ones (AURO-331).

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
