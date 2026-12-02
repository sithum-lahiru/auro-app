# Teams bot

Approvals in Teams. The registry posts an approval card to the bot, the bot sends it to the approver's one-to-one chat, and it reports their press back to the registry. The plan is AURO-29's, in `openspec/`, and the rules are in [python/CLAUDE.md](../CLAUDE.md).

Both Coolify files run it. [Deployment](../../docs/DEPLOYMENT.md#the-teams-bot) has the values and the steps for DAE and UAT.

## Two listeners

| Listener | Port | For | Routes |
|---|---|---|---|
| Public | `PORT`, 3978 | Teams, through the proxy | `GET /healthz`, `POST /api/messages` |
| Private | `INTERNAL_PORT`, 8080 | The registry. Never published | `GET /healthz`, `POST /api/notify`, `POST /api/notify-requester`, `POST /api/update-card` |

`/api/notify`, `/api/notify-requester` and `/api/update-card` are only on the private listener, so they can't be reached from the internet. `/api/notify` sends an approver their card. `/api/notify-requester` tells the person an approval acted for that it was decided, and to ask the agent again if it was approved, because Auro keeps no arguments to replay the call (AURO-163). Both take the registry's notify token, try each identity the person holds in the bot's tenant, and answer with a `CardDelivery`.

`/api/update-card` takes the same token. Once an approval closes, however it was decided, the registry sends it for each card it delivered, and the bot replaces that card with the outcome and no buttons (AURO-193). It answers with a `CardDelivery`, `delivered` false when Teams can no longer change the card, as when the bot deleted it. The bot remembers no update, since a repeat puts back the same card.

## What it trusts

A press on a card reaches the registry only after all of these, in order:

1. **The issuer.** The public app answers 401 to a token whose issuer isn't the Bot Framework's, before the SDK sees it.
2. **The token.** The SDK checks the signature, the audience, the expiry, and that the token's `serviceurl` claim equals the activity's `serviceUrl`.
3. **The activity.** The bot checks the channel is `msteams`, the tenant is `ENTRA_TENANT_ID`, and `from.aadObjectId` is there.
4. **The action.** The verb is `approve` or `deny`, and the data holds a notification id.

Who pressed comes from the activity Teams sent, never from the card's data. The bot reports that person to the registry, and the registry decides whether they're the approver.

## Settings

The bot does nothing until it's configured. With none of its own five values set, it serves `/healthz` on both ports and answers 404 to everything else, whatever `ENTRA_TENANT_ID` holds. With any of the five set, all six are needed, and one that's missing or malformed stops the bot at start-up with an error that names the setting and never its value. An empty value counts as unset.

| Value | Meaning |
|---|---|
| `ENTRA_TENANT_ID` | The client's tenant. Any non-empty string, but it must be exactly the tenant id the seed used, in the same case, because issuers are compared as strings |
| `TEAMS_BOT_CLIENT_ID` | The bot's Entra app |
| `TEAMS_BOT_CLIENT_SECRET` | That app's credential. A secret |
| `AURO_TEAMS_BOT_NOTIFY_TOKEN_SHA256` | The SHA-256, in hex, of the token the registry sends. The bot never holds the token |
| `AURO_INTERNAL_API_URL` | The registry's internal listener, such as `http://registry:8081` |
| `AURO_TEAMS_BOT_TOKEN` | The token the bot sends the registry. A secret |
| `PORT`, `INTERNAL_PORT`, `HOST` | Where it listens: 3978, 8080 and `127.0.0.1` by default. The image sets `HOST=0.0.0.0` |

To make a notify token and its hash for a laptop:

```bash
python3 -c 'import hashlib, secrets; t = secrets.token_urlsafe(32); print(t, hashlib.sha256(t.encode()).hexdigest())'
```

## Run

Run this from the repo root with mise active ([Getting started](../../README.md#getting-started)).

```bash
uv --directory python run --package auro-teams-bot auro-teams-bot
```

Then, in another terminal:

```bash
curl -s localhost:3978/healthz
curl -s localhost:8080/healthz
```

Expect `{"status":"ok","service":"teams-bot","version":"0.0.0"}` from both. Stop it with Ctrl-C, which stops both listeners. If either port is taken, the bot exits and serves neither.

## Test

```bash
uv --directory python run --all-packages pytest teams-bot/tests
```

`make check-python` runs everything CI runs for Python. The locked acceptance tests are in `tests/acceptance/auro-29-teams-bot/`:

```bash
uv --directory python run --all-packages pytest -c pyproject.toml -m acceptance ../tests/acceptance/auro-29-teams-bot
```

## The Teams app

The app an admin uploads is a zip of [teams-app/manifest.json](teams-app/manifest.json) and its two icons. The manifest holds placeholders, so no tenant's ID is in the repo. Build it with the three values in the environment:

```bash
TEAMS_APP_ID=<the app's ID> TEAMS_BOT_CLIENT_ID=<the Entra app's client ID> TEAMS_APP_SITE_URL=<the console's https URL> make teams-app
```

It writes `bin/teams-app.zip`, which git ignores.

- **The app ID** is a GUID you make once per tenant with `uuidgen`, and keep. Teams treats a package with another ID as another app.
- **To change the app** once it's uploaded, raise `version` in the manifest. Teams refuses an update with the same version.
- **Upload.** In Teams, as a Teams Administrator with a Teams licence: Apps, Manage your apps, Upload an app, Upload an app to your org's app catalog. It can take hours to show for other people. The Teams admin centre's Manage apps page has the same upload under Actions.
- **Install.** An approver needs the app before a card can reach them. They add it themselves from Apps, Built for your org, or an app setup policy in the Teams admin centre installs it for them, which can take up to a day.

The bot only sends cards and takes presses on them. It doesn't read or answer messages, so Teams shows "You cannot send messages to this bot".

## Image

```bash
make image-teams-bot
docker run --rm -p 3978:3978 registry.typeb-lab.online/auro-teams-bot:dev
```
