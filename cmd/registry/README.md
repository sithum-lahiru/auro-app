# Registry

The Auro API, sign-in, approvals and the console it serves (ADR-002, ADR-015). It signs people in to the console (AURO-71), serves the API and `/healthz`, and runs [approvals](#approvals): deciding them in the console and from the Teams bot, and the notifier that expires them and sends cards (AURO-28).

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
| `AURO_INTERNAL_ADDR` | Optional. The internal listener, such as `127.0.0.1:8082` on a laptop, where Keycloak has 8081, or `:8081` on DAE. It serves only the Teams bot's answers, and nothing publishes it. If it can't listen, say because the port is taken, the registry stops, public listener and all. Unset, there's no internal listener, so the bot can't answer a card |
| `AURO_TEAMS_BOT_URL` | Optional. The bot's base URL on the private network, such as `http://teams-bot:8080`, with no credentials in it. The notifier sends each card to it plus `/api/notify`, each requester's notice to it plus `/api/notify-requester` (AURO-163), and each card's update to it plus `/api/update-card` (AURO-193). Unset, no card or notice is sent and no notification row is written: approvals still expire, and wait in the console. `Decide` still writes a notice row for an approval that acted for a person, and it stays unsent |
| `AURO_TEAMS_BOT_NOTIFY_TOKEN` | Needed with the bot's URL: the registry won't start with the URL and no token. Without the URL it's ignored. The token the registry sends with each card, notice and card update, as a bearer token |
| `AURO_TEAMS_BOT_TOKEN_SHA256` | Optional. The SHA-256, as 64 hex characters, of the token the bot sends with its answers. With it set, the registry needs its database at start-up, to make the `teams-bot` principal. Unset, both of the bot's operations answer 401. To cut the bot off, unset it and restart every replica: retiring the `teams-bot` principal doesn't stop a running registry from taking the token |

`make run-registry` doesn't pass the optional values on from `.env`. They reach the registry from the shell, as in `AURO_CONNECT_TOKEN_SHA256=<hash> AURO_AUTHORIZER_ADDR=<host:port> make run-registry`.

To sign in through the console's dev server instead, run `make run-registry AURO_PUBLIC_URL=http://127.0.0.1:5173`, or set it in `.env`, and open the [console](../../console/README.md) on 5173.

### Cutting Connect off

Retire Connect's principal, the `app` with key `connect`, in the Postgres terminal:

```sql
UPDATE registry.principal SET status = 'retired', retired_at = now(), updated_at = now() WHERE key = 'connect';
```

Connect's next call answers 401 `no-session` and writes nothing, with no restart. Then unset `AURO_CONNECT_TOKEN_SHA256` before the registry next restarts: with the hash set and the principal retired, it refuses to start. Auro never reactivates a retired principal.

## Approvals

The Authorizer opens an approval, with its pool, in the pending decision's own transaction (ADR-032, AURO-30). The registry decides it, expires it and tells the approvers.

- **The console** approves and denies at `POST /api/v1/approvals/{id}/approve` and `/deny`, for `admin` and `approver`, and only for an active person in the approval's pool. Approving issues the token the retry uses, valid for 15 minutes.
- **The Teams bot** answers a card at `POST /api/v1/approval-notifications/{id}/approve` and `/deny`, with its own token, only on the internal listener. It counts only for the person the card went to. On the public listener, these paths are 404.
- **The notifier** always runs. Every 3 seconds, the one replica holding its database lock expires the pending approvals that are past due. With the bot's URL set, it then sends each approver of an open approval one card. A failed send waits 3 seconds, then twice as long each time, up to 5 minutes, until the approval closes. A card the bot can't deliver isn't retried, because the console inbox is the fallback. The card pass starts no send after 20 seconds, except its first, and leaves the rest due for the next tick, oldest first, with no backoff. So a hung bot holds the cards for at most 30 seconds, 20 plus one send's 10, and a tick with no notice due ends within about 45. Cards get longer than the updates' 3 seconds because a card asks for a decision, and an update only changes how a card looks (AURO-254). Once an approval that acted for a person is decided, it also tells that person, so they know to ask again: one notice, sent with the same backoff for as long as asking again still works, 15 minutes from the decision. If the backoff would put a notice's next try after 14 minutes, that try is held at 14 minutes, once, so the message still gives the person a minute (AURO-184). A notice is skipped once the person's retry has used the token (AURO-163). The notice pass has no deadline: it only ever holds notices from the last 15 minutes, and stopping it early could only push a notice past its window (AURO-254). Last in each tick, it updates each delivered card whose approval closed elsewhere (AURO-193). That pass starts no update after 3 seconds, except its first, and leaves the rest for the next tick, so a slow bot can't hold up expiry, cards and notices (AURO-218). A send that panics waits and is retried as a failed one does. A panic anywhere else in the cards, the notices or the updates ends only that pass, and the passes after it still run (AURO-184).

With none of the four values set, the registry serves the console's two operations, and approvals expire and wait in the inbox.

### What it logs

Each line holds ids, counts and kinds, never a note, an identity, a token, a card or a notice.

| Line | When |
|---|---|
| `approvals.decided` | Every approve and deny, with `channel` `console` or `teams` |
| `approvals.expired` | A tick that expired at least one approval |
| `approvals.notified` | The bot answered 200, with whether it `delivered` the card |
| `approvals.notify_failed` | A failed send, with the bot's `status` or an `error_kind`, and `retry_in` |
| `approvals.cards_deferred` | The card pass reached its 20 seconds before it reached every card, with the `count` of cards it didn't reach, including any still backing off. On every tick, the bot is slow to send cards, and its `notify_failed` lines, with `error_kind` `timeout` or `status` 502, say why |
| `approvals.told` | The bot answered 200 to a notice, with the `notice_id`, the `approval_id` and whether it `delivered` it |
| `approvals.tell_failed` | A failed notice, with the bot's `status` or an `error_kind`, and `retry_in`, the time to its next try. For a notice's last try, that's the time to 14 minutes after the decision |
| `approvals.card_updated` | The bot answered 200 to a card's update, once its approval closed, with the `notification_id`, the `approval_id` and whether it `delivered` it. `delivered` false means Teams wouldn't change that card |
| `approvals.update_failed` | A failed update, with the bot's `status` or an `error_kind`, and `retry_in`. `status` 404 means the bot is older than the registry, `unreachable` or `timeout` that the bot is down, and 502 that Teams is failing. Each card is retried for an hour after its approval closed, then left as it is |
| `approvals.updates_deferred` | The update pass reached its 3 seconds before it reached every update, with the `count` of updates it didn't reach, including any still backing off. On every tick, the bot is slow to change cards |
| `approvals.tick_failed` | A tick that couldn't run, or recovered from a panic. A pass that panicked adds `pass`: `cards`, `notices` or `updates` |
| `approvals.notifier_lock` | This replica took the lock, `held` true, or lost it |
| `approvals.notifier_stalled` | Once a minute while the last tick attempt is over 60 seconds old |

**A failing notifier.** `approvals.tick_failed` with `error_kind` `lock` on every tick means the database can't be reached: each tick checks the lock's connection first, and stops there. With `expire` on every tick, a step is waiting past its 10 seconds, as when a lock holds `approvals.approval`: expiry, cards and notices all wait until it clears. With `claim`, expiry has already run, and the cards wait, as when a lock holds `approvals.notification`. The notices still go out, because they don't read that table. `notices` on every tick means `DueNotices` can't read: an error in its query, such as a missing grant, or a table lock on one of the tables it reads, such as `approvals.requester_notice`. A row lock doesn't stop a read. `told` on every tick means a lock on a `requester_notice` row, which the update waits on. The bot was given the notice, so the next tick posts it again, and the bot answers a notice id it has already sent without sending it again, unless it has restarted since. The next tick after the lock clears goes through. `channel` would mean the bot client reports no channel. Today's client always reports `teams`, so that would be a bug in the code, and no notice is sent while it lasts. The cards' updates come last in each tick (AURO-193). `updates` on every tick means `DueUpdates` can't read, as `notices` does for its tables, and a lock on `approvals.notification` stops the updates as it does the cards. `update_sent` means a lock on one `notification` row: the bot was given the update, so the next tick posts it again, and the bot changes the card again to the same outcome. `panic` with a `pass` means a bug outside any one send. That pass stops for the tick, and the passes after it still run. On `notify_failed`, `tell_failed` or `update_failed`, `panic` means the bot client panicked on that one card, notice or update. It's retried like any failed send, and the ones after it still go out (AURO-184). A tick writes all three tables, so find a lock from the waiting side, while a tick waits:

```sql
SELECT pid, pg_blocking_pids(pid), wait_event_type, left(query, 60)
FROM pg_stat_activity WHERE wait_event_type = 'Lock';
```

**A stalled notifier.** `approvals.notifier_stalled` means no tick has finished for over a minute. The card and update passes stop at their deadlines, so a slow bot shows instead as `approvals.cards_deferred` and `approvals.updates_deferred` on every tick, and the `notify_failed` and `update_failed` lines say why (AURO-254). A tick runs past a minute only when it has notices to send to a slow bot, or when the notifier has stopped. If the bot answers in time, restart the registry. Another replica takes the lock within one tick.

`/healthz` stays 200 through both: DAE's health check would take the whole registry out of the proxy over cards or notices that stopped.

**Cutting the bot off.** For a leaked bot token, change `AURO_TEAMS_BOT_TOKEN_SHA256`, give the bot its new token, and restart: answers with the old token get 401. For a bot you no longer trust, also unset `AURO_TEAMS_BOT_URL` and `AURO_TEAMS_BOT_NOTIFY_TOKEN`, so no more cards or notices, with their display names, go to it. Either way, approvers can still decide in the console.

### Try it on a laptop

With the stack up and the database reset, as in [Run](#run):

1. Open an approval as the Authorizer would, with the SQL `Open` runs, in `docker compose -f deploy/compose/compose.yaml exec postgres psql -U postgres -d auro`:

   ```sql
   SET ROLE auro_authorizer;
   SELECT gen_random_uuid() AS id \gset
   INSERT INTO approvals.approval (id, status, requested_at, expires_at, actor_id, action, resource_id, rule_id,
                                   policy_id, apply_id, context, pending_decision_id, created_at, updated_at)
   SELECT :'id', 'pending', now(), now() + interval '24 hours', agent.id, 'write', res.id, rule.id, pol.id, ap.id,
          jsonb_build_object('reason', 'Writes to the case system need a Finance lead''s approval.'),
          gen_random_uuid(), now(), now()
   FROM registry.principal agent, registry.resource res, registry.rule rule, registry.policy pol, registry.apply ap
   WHERE agent.key = 'intake-agent' AND res.key = 'case-system' AND rule.key = 'case-writes-need-approval'
     AND pol.key = 'privacy-act-starter' AND ap.status = 'applied'
   ORDER BY ap.started_at DESC LIMIT 1;
   INSERT INTO approvals.approver (approval_id, principal_id, added_at)
   SELECT DISTINCT :'id'::uuid, p.id, now()
   FROM registry."group" g JOIN registry.group_member m ON m.group_id = g.id JOIN registry.principal p ON p.id = m.principal_id
   WHERE g.key = 'finance-leads' AND g.status = 'active' AND p.type = 'person' AND p.status = 'active';
   RESET ROLE;
   \echo :id
   ```

2. Sign in at `http://127.0.0.1:8080/` as `jordan.blake`, copy the `auro_session` cookie from the browser, and approve:

   ```bash
   curl -i -X POST -H 'Content-Type: application/json' -H 'Sec-Fetch-Site: same-origin' \
     -b 'auro_session=<cookie>' -d '{}' http://127.0.0.1:8080/api/v1/approvals/<id>/approve
   ```

   It answers 200 with the approval, `approved`. A second call answers 409 `already-decided`, and `maya.chen` gets 403 `not-an-approver`.

3. Check the token row, issued for 15 minutes: `SELECT issued_at, expires_at, used_at FROM approvals.token WHERE approval_id = :'id';`.
4. Open another approval, start a stub bot, and run the registry with the bot's values:

   ```bash
   python3 -c 'import http.server as h
   class B(h.BaseHTTPRequestHandler):
       def do_POST(s):
           print(s.rfile.read(int(s.headers["Content-Length"])).decode(), flush=True)
           s.send_response(200); s.end_headers(); s.wfile.write(b"{\"delivered\": true, \"refs\": {}}")
   h.HTTPServer(("127.0.0.1", 9099), B).serve_forever()'
   ```

   ```bash
   AURO_TEAMS_BOT_URL=http://127.0.0.1:9099 AURO_TEAMS_BOT_NOTIFY_TOKEN=northwind-notify make run-registry
   ```

   The stub prints one card within 3 seconds, and the registry logs `approvals.notified`. Stop the stub, open another approval, and the registry logs `approvals.notify_failed`, retrying 3, 6 and 12 seconds apart.
5. Hold the notifier up: in `psql`, run `BEGIN; LOCK TABLE approvals.approval IN ACCESS EXCLUSIVE MODE;` and leave it open. Within about 15 seconds the registry logs `approvals.tick_failed` with `error_kind` `expire`, and again on every tick, while `curl -i http://127.0.0.1:8080/healthz` still answers 200. The query under [What it logs](#what-it-logs), run from a second `psql` while a tick waits, names your session as the blocker. `ROLLBACK;` and the next tick goes through.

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
