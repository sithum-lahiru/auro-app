# Design: AURO-29 the Teams bot

## Context

What's on `develop` on 17 Nov:

- **The stub.** `python/teams-bot` has no dependency and no port. `main` logs one line and exits. Its image is built and pushed, and DAE and UAT don't run it.
- **The docs' placeholders.** `docs/DEPLOYMENT.md` names UAT's bot address, `auro-northwind-bot.typeb-lab.online`, and leaves port 3978, `/api/messages` and the Azure Bot's names for this ticket to confirm.

What's on `AURO-28/mthahzan/Approvals`, and not yet on `develop`:

- **The contract.** `api/typespec/approvals.tsp` holds `ApprovalCard`, `CardDelivery`, `CardResponse`, `IdentityRef` and the `ApprovalNotifications` interface, and `auro_models` has them.
- **The bot's endpoint**, in its design.md: the registry posts an `ApprovalCard` to `{AURO_TEAMS_BOT_URL}/api/notify` with a bearer token, waits 10 seconds for a 200 `CardDelivery`, and retries anything else.
- **Built, in sub PRs not yet all in that branch (17 Nov):** deciding, the four operations and the notifier (its groups 3 to 5, ticked on `AURO-28/mthahzan/Approvals-TeamsBot`).

```
registry (AURO-28)                      Teams bot (this change)                    Teams

notifier, every 3 s
  POST /api/notify ───────────────────► private port 8080
  Bearer notify token                     check the token's hash
  ApprovalCard                            pick the Entra identity in recipient
                                          open the one-to-one chat ──────────────► Bot Connector
                                          send the card ─────────────────────────► Jordan's chat
  200 CardDelivery ◄───────────────────   refs: conversation, activity

                                                                                   Jordan presses Approve
                                        public port 3978
                                          POST /api/messages ◄──────────────────── invoke, signed
                                          check issuer, audience, keys,
                                            serviceUrl and tenant
internal listener
  POST /api/v1/approval-notifications/ ◄─ Bearer the bot's token
       {notificationId}/approve           CardResponse: the object id it verified,
  200 ApprovalSummary ─────────────────►    the invoke's id, the conversation's id
                                          answer the invoke with the outcome card ► replaces the card
```

## Interfaces

### The API

No TypeSpec or `.proto` changes. The bot builds to AURO-28's `approvals.tsp` as it stands on that branch, and imports its models from `auro_models`. For reference, unchanged:

```tsp
model CardResponse {
  approver: IdentityRef;
  @minLength(1) @maxLength(256) answerRef: string;
  @minLength(1) @maxLength(256) conversationRef: string;
  @maxLength(500) note?: string;
}

model CardDelivery {
  delivered: boolean;
  refs: Record<string>;
}
```

### The bot's endpoints

| Listener | Route | Caller | Answers |
|---|---|---|---|
| Private, `INTERNAL_PORT`, 8080 | `POST /api/notify` | The registry, with the notify token | 200 `CardDelivery`. 401 without the token. 400 for a body that isn't an `ApprovalCard`. 502 when Teams fails in a way worth retrying |
| Private | `GET /healthz` | The container's health check | 200, the shared health shape |
| Public, `PORT`, 3978 | `POST /api/messages` | Teams, through the Bot Connector | What `microsoft-teams-apps` answers: 401 for a token it refuses, otherwise the invoke's response |
| Public | `GET /healthz` | The proxy | 200 |
| Public | Anything else, `/api/notify` included | | 404 |

Port 3978 and `/api/messages` are `microsoft-teams-apps`'s defaults, confirmed for `docs/DEPLOYMENT.md`.

### Sending a card

`POST /api/notify`, in this order:

1. **The token.** Compare the SHA-256 of the bearer token with `AURO_TEAMS_BOT_NOTIFY_TOKEN_SHA256`, in constant time. Otherwise 401.
2. **The body.** Parse it as `auro_models`' `ApprovalCard`. Otherwise 400.
3. **A repeat.** If this `notificationId` was answered 200 before, answer the same `CardDelivery` again and send nothing (decision 4).
4. **The recipient.** Take the identity in `recipient` whose `issuer` is `https://login.microsoftonline.com/{ENTRA_TENANT_ID}/v2.0`. Its `subject` is the approver's object id. With none: 200 `{"delivered": false, "refs": {}}`.
5. **The chat.** Open the one-to-one conversation between the bot and that object id, in the tenant. If Teams says the app isn't installed for that person, or the person doesn't exist: 200 `{"delivered": false, "refs": {}}`.
6. **The card.** Send it to that conversation. Then 200 `{"delivered": true, "refs": {"conversation": "<conversation id>", "activity": "<activity id>"}}`.

Steps 5 and 6 share an 8-second budget, inside the registry's 10. A timeout, throttling or a 5xx from Teams answers 502 with a Problem body that names no detail, and the registry retries.

### The card

Adaptive Card 1.5, built from the `ApprovalCard` and nothing else:

```json
{
  "type": "AdaptiveCard",
  "version": "1.5",
  "body": [
    { "type": "TextBlock", "text": "Approval needed", "weight": "Bolder", "size": "Medium" },
    { "type": "TextBlock", "text": "<reason>", "wrap": true },
    { "type": "FactSet", "facts": [
      { "title": "Agent", "value": "<actor.displayName>" },
      { "title": "For", "value": "<onBehalfOf.displayName>" },
      { "title": "Action", "value": "<action>" },
      { "title": "Resource", "value": "<resource.displayName>" },
      { "title": "Rule", "value": "<rule.description, or rule.key>" },
      { "title": "Expires", "value": "<expiresAt, as a Teams date and time>" }
    ] }
  ],
  "actions": [
    { "type": "Action.Execute", "title": "Approve", "verb": "approve", "data": { "notificationId": "<notificationId>" } },
    { "type": "Action.Execute", "title": "Deny", "verb": "deny", "data": { "notificationId": "<notificationId>" } },
    { "type": "Action.OpenUrl", "title": "Open in Auro", "url": "<inboxUrl>" }
  ]
}
```

A fact whose value is absent is left out. Every value is set as plain text, never as Markdown. The Northwind card reads: agent `Applicant helper`, for `Maya Chen`, action `write`, resource `Case system`, rule `case-writes-need-approval`.

The card's data carries the notification id and nothing else. Who is answering never comes from the card.

### Taking an answer

For an `adaptiveCard/action` invoke on `/api/messages`:

1. **The issuer, before the SDK.** The public app answers 401 to any bearer token whose `iss` isn't exactly the cloud's `token_issuer`, which is the Bot Framework's. `teams.py` adds this as a small middleware on `/api/messages`, beside the SDK's route. It takes the token from `request.headers`, as the SDK's adapter does, so the gate and the SDK can never check different tokens when a request carries two `Authorization` headers. It reads the claim from the token's payload with the standard library, unverified, which is safe because it can only refuse: the SDK still verifies everything that gets through. Without it, `microsoft-teams-apps` 2.2.1 sends a token issued by Entra down a second path, for Agent 365, that checks any tenant's keys and no `serviceUrl`. Auro doesn't use Agent 365 (Thahsan, #355, 18 Nov).
2. **The token.** `microsoft-teams-apps` checks the signing keys, the issuer, the audience (the bot's client id), `exp` and `iat`, and that the token's `serviceurl` claim equals the activity's `serviceUrl`. Otherwise 401, and the handler doesn't run. A handler can't see the token, so the bot can't make the `serviceUrl` check itself, and doesn't need to.
3. **The rest of ADR-025's checks**, by the bot in `checks.py`, because the SDK doesn't make them (task 0.3):
   - the channel is `msteams`
   - the conversation's tenant is `ENTRA_TENANT_ID`
   - `from.aadObjectId` is present

   A failure answers the invoke with an error, calls nothing, and logs `teams_bot.invoke_refused` with which check failed.
4. **The action.** The verb is `approve` or `deny`, and `data.notificationId` parses as a UUID. Otherwise the same refusal.
5. **The registry.** Post to `{AURO_INTERNAL_API_URL}/api/v1/approval-notifications/{notificationId}/{verb}` with `Authorization: Bearer {AURO_TEAMS_BOT_TOKEN}`, a 5-second timeout, and:

   ```json
   {
     "approver": { "issuer": "https://login.microsoftonline.com/<tenant>/v2.0", "subject": "<from.aadObjectId>" },
     "answerRef": "<the invoke activity's id>",
     "conversationRef": "<the conversation's id>"
   }
   ```
5. **The outcome.** Answer the invoke:

| The registry answers | The person sees |
|---|---|
| 200 `ApprovalSummary` | The card replaced: "Approved" or "Denied", by whom and when, from the summary, with no buttons |
| 403 `not-an-approver` | A message: this approval wasn't sent to you. The card stays |
| 409 `already-decided` | The card replaced: already decided, with a link to the inbox |
| 409 `expired` | The card replaced: expired |
| Anything else, or no answer in 5 seconds | A message: your answer wasn't recorded, try again or use the inbox. The card stays |

Pressing twice is safe: the second press gets 409 `already-decided` from the registry.

### Configuration

| Value | Meaning | When unset |
|---|---|---|
| `ENTRA_TENANT_ID` | The client's tenant. Invokes from any other are refused, and it names the issuer the bot looks for in `recipient`. The bot and the registry's `ApproverFor` both compare issuers as strings, so it must be exactly the tenant id the seed used (`auro.seed_microsoft_tenant`, or UAT's `AURO_SEED_MICROSOFT_TENANT`): the same GUID in the same case. A difference shows only as a card that's never delivered | See below |
| `TEAMS_BOT_CLIENT_ID` | The bot's Entra app, which is the audience of Teams' tokens | |
| `TEAMS_BOT_CLIENT_SECRET` | That app's credential, for calls to the Bot Connector (decision 6) | |
| `AURO_TEAMS_BOT_NOTIFY_TOKEN_SHA256` | The SHA-256, in hex, of the token the registry sends | |
| `AURO_INTERNAL_API_URL` | The registry's internal listener, such as `http://registry:8081` | |
| `AURO_TEAMS_BOT_TOKEN` | The token the bot sends the registry | |
| `PORT`, `INTERNAL_PORT`, `HOST` | The two listeners | 3978, 8080 and `127.0.0.1`. The image sets `HOST=0.0.0.0`, as Connect's does |

`ENTRA_TENANT_ID` is any non-empty string. The bot doesn't check that it's a GUID, because issuers are compared as strings, and the locked tests use `northwind-tenant`.

The five values after `ENTRA_TENANT_ID` are the bot's own. With none of them set, the bot serves `/healthz` on both ports and nothing else, as Connect does without `CONNECT_CONFIG`, whatever `ENTRA_TENANT_ID` holds. UAT's compose file always sets `ENTRA_TENANT_ID`, for the registry, so it can't be what says the bot is configured. With any of the five set, all six are needed: one missing or malformed stops the bot at start-up with an error that names the setting and never its value.

The registry's names, from AURO-28: `AURO_TEAMS_BOT_URL` is `http://teams-bot:8080`, `AURO_TEAMS_BOT_NOTIFY_TOKEN` is the token whose hash the bot holds, and `AURO_TEAMS_BOT_TOKEN_SHA256` is the hash of `AURO_TEAMS_BOT_TOKEN`.

### The package

```
python/teams-bot/src/auro_teams_bot/
  app.py        main, build, the two listeners, /healthz
  settings.py   the values above, read strictly
  chat.py       Chat, Sent, NotReachable and TeamsUnavailable, with no SDK import
  notify.py     POST /api/notify and its order
  card.py       ApprovalCard to an Adaptive Card, and the outcome cards
  teams.py      the only module that imports microsoft_teams: the App, the real Chat, the invoke handler
  checks.py     the invoke checks the SDK doesn't make
  registry.py   the client for the internal listener
python/teams-bot/teams-app/
  manifest.json color.png outline.png
```

**Settings.** `Settings.from_env(mapping)` in `settings.py` reads a mapping such as `os.environ`, and never the environment itself.

- With none of the bot's five values set, it returns `None`, whatever `ENTRA_TENANT_ID`, `PORT`, `INTERNAL_PORT` and `HOST` hold.
- With any of the five set and all six valid, it returns a `Settings`.
- Otherwise it raises `SettingsError`, a `ValueError` whose `setting` attribute and message name the first setting that's missing or malformed, and never a value.

Where the bot listens is read apart from that, because the unconfigured bot still serves `/healthz`: `Listen.from_env(mapping)` returns `host`, `port` and `internal_port`, with the defaults in "Configuration", and raises `SettingsError` for a port that isn't one. `build` takes no address, since it binds nothing.

**Teams, behind a protocol.** `notify.py` and the invoke handler reach Teams through `chat.py`, which imports no SDK, so a test fakes Teams without the network:

```python
@dataclass(frozen=True)
class Sent:
    conversation_id: str   # CardDelivery.refs["conversation"]
    activity_id: str       # CardDelivery.refs["activity"]

@dataclass(frozen=True)
class NotReachable:
    reason: Literal["not-installed", "no-such-person"]

class TeamsUnavailable(Exception):
    """A timeout, throttling or a 5xx from Teams."""

class Chat(Protocol):
    async def send_card(self, object_id: str, card: dict[str, object]) -> Sent | NotReachable: ...
```

`send_card` returns `NotReachable` for a person Teams can't reach, and raises `TeamsUnavailable` when Teams fails, which `notify.py` answers with 502. The 8-second budget is `notify.py`'s, not `send_card`'s, and running out of it answers 502 as well, so a `Chat` that hangs is covered. A fake raises `TeamsUnavailable`, or stalls, for "Teams fails". `teams.py` holds the real `Chat`, the only one that imports `microsoft_teams`.

**The builder.** `app.py` has one way to make the bot, which `main` and the tests both use:

```python
@dataclass(frozen=True)
class Listeners:
    public: FastAPI    # /healthz and POST /api/messages
    private: FastAPI   # /healthz and POST /api/notify

def build(settings: Settings | None, *, chat: Chat | None = None, cloud: CloudEnvironment | None = None) -> Listeners: ...
```

- `settings=None` builds the unconfigured bot: `/healthz` on both, and 404 for everything else.
- `chat=None` means `teams.py`'s real `Chat`. A test passes a fake.
- `cloud=None` means the SDK's `PUBLIC`. `build` passes `cloud` through, and `teams.py` gives the SDK `cloud or PUBLIC` when it makes the `App`. So `CLOUD` in a deployment's environment never picks the cloud, as the bot passes `dangerously_allow_unauthenticated_requests=False` itself. Only a test passes another (decision 7). `app.py` names `CloudEnvironment` for type checking only, so at run time `teams.py` is still the only module that imports the SDK.
- `build` is synchronous and makes no network call. The public app registers the SDK's `POST /api/messages` in its lifespan, through `App.initialize()`, which makes none either. The bot's token for Teams is fetched on the first send, and the signing keys on the first invoke. Tried against `microsoft-teams-apps` 2.2.1 on 18 Nov with every outside connection refused.
- So a test enters the lifespan, as `with TestClient(listeners.public) as client:` does. Without it `/api/messages` answers 404.
- The real `Chat` waits for that same set-up before its first send, so the order the two apps start in doesn't matter.
- `main` reads `Settings.from_env(os.environ)` and `Listen.from_env(os.environ)`, calls `build`, and serves both apps in one process.

### The Teams app

`teams-app/manifest.json` declares one bot, personal scope only, notification only, with `${TEAMS_BOT_CLIENT_ID}` as its bot id and `${TEAMS_APP_ID}` as its own. `make teams-app` fills both from the environment and writes `teams-app.zip` outside the repo's tracked files. No tenant's ids are committed. The README gives the upload and install steps.

## Decisions

### 1. Build on AURO-28's branch until its final PR lands

**Choice:** `AURO-29/piyal/TeamsBot` merges `AURO-28/mthahzan/Approvals` once, for `auro_models`, then merges `develop` daily as usual. No sub PR that imports the models merges before that.

**Why:** AURO-28's decision 7 keeps the contract on its feature branch and has this ticket generate the models from it. Its final PR is due Fri 20 Nov, which leaves two working days, Mon 23 and Tue 24 Nov, before the gate on Wed 25 Nov if this change waited for it.

**Rejected:** copying the three models into the bot. `python/CLAUDE.md` forbids redeclaring a shared model.

**What it costs:** this feature branch carries AURO-28's commits, so its final PR can't open until AURO-28's has merged to `develop`. If AURO-28 changes the three models after the merge, this change merges again and follows.

### 2. Two listeners

**Choice:** `/api/messages` on 3978, published. `/api/notify` on 8080, never published.

**Why:** the bot's public name routes the whole port. With one port, anyone on the internet could reach `/api/notify`, and a leaked notify token would let them send any approver a card that looks like Auro's. AURO-28 made the same choice for the registry's side (its decision 5), and its example URL for the bot is already port 8080.

**Rejected:** one port with a path rule in Coolify's proxy. It depends on proxy config that isn't in the repo.

### 3. The registry binds the answer, and the bot only reports who pressed

**Choice:** the bot sends the registry the object id from the verified invoke and the card's notification id. The registry decides whether that person is the card's approver (`ApproverFor`).

**Why:** cards can be forwarded (ADR-025, TM-TB-2). The bot keeps no record of who a card went to, so it couldn't check, and the registry already has the row. One place decides.

### 4. A repeated notification is remembered in memory

**Choice:** the bot keeps each 200 answer by `notificationId` until the card's `expiresAt`, in the process.

**Why:** AURO-28 asks the bot to answer a repeat with its first answer, because the registry can send twice if it stops between the bot's 200 and recording it. The bot has no database and may not touch the registry's.

**What it costs:** a bot restart inside that window sends a second card. Both cards carry the same notification id, and the registry decides once, so the second press gets `already-decided`.

**Rejected:** a table for the bot, or a file on a volume. Both add state for a case that costs one duplicate card.

### 5. No conversation store

**Choice:** the bot opens the one-to-one chat by object id on every send, and keeps no map of people to conversations.

**Why:** opening a chat that exists returns the same conversation. A store would have to survive restarts and resets.

**Checked on 18 Nov:** `microsoft-teams-apps` opens a one-to-one chat from an Entra object id for a person who has the app installed but has never written to the bot. Task 0.3 tried it on the demo tenant, and `deviations.md` has the answers.

### 6. A client secret for Demo 1

**Choice:** the bot's Entra app is single-tenant with a client secret, held as a Coolify secret with a short expiry. Accepted by the reviewer (Thahsan, #327, 17 Nov): ADR-013's row for the Teams bot allows it. Moving UAT to a managed identity is a follow-up after the demo (Risks).

**Why:** ADR-013 allows single-tenant or a user-assigned managed identity. DAE isn't in Azure, so it has no managed identity, and the bot has to be tested there before UAT.

**Rejected for now:** a user-assigned managed identity on UAT's VM. It would mean two credential paths, one of them testable only on UAT.

### 7. Locked tests in Python, against the app in process

**Choice:** accepted by the reviewer (Thahsan, #327, 17 Nov), and made exact on 18 Nov after `/tests-from-plan` stopped for want of it. The locked tests are pytest files under `tests/acceptance/auro-29-teams-bot/`, marked `acceptance`. They call `build` ("The package") with a fake `Chat` and a test `cloud`, drive the two FastAPI apps in process, stand a registry stub on `127.0.0.1` that the bot reaches through `AURO_INTERNAL_API_URL`, and send invokes signed by a test key.

**Why:** every locked test so far is Go, driving a Go binary. Driving the bot as a process from Go would need settings that point token validation at a test key set, and a setting like that is a way to switch the checks off in a deployment.

**CI:** the `locked-tests` job already runs `pytest -m acceptance` on `tests/acceptance/<change>/` when the folder holds `.py` files, so no CI change is needed.

**The condition:** the test key set goes in through `build`'s `cloud` argument in tests only, never through a setting a deployment could carry. `Settings` has no field for it, and `main` never passes one.

**The test key set.** `cloud` is a `CloudEnvironment` from `microsoft_teams.api.auth.cloud_environment`, made with `with_overrides(PUBLIC, openid_metadata_url=..., token_issuer=..., login_endpoint=...)`. The SDK's validator swaps the `/openidconfiguration` ending of that URL for `/keys` and fetches the keys with `urllib`, so a test serves its key set at that address on `127.0.0.1`, signs with the matching private key, and uses its `token_issuer` as the token's issuer. `login_endpoint` is the test server too, `http://127.0.0.1:<port>`, and the same key set is served at `/{tenant}/discovery/v2.0/keys`, where the SDK's Agent 365 path looks. `token_issuer` must not start with `login_endpoint`, or the SDK sends every Bot Framework token down that path. A signed invoke is an RS256 token whose header names a `kid` the key set holds, with the bot's client id as `aud`, `iat`, `exp`, and a `serviceurl` claim equal to the activity's `serviceUrl`. Tried against `microsoft-teams-apps` 2.2.1 on 18 Nov with every outside connection refused: such an invoke reaches the `on_card_action` handler, and a wrong audience, a wrong issuer, a `serviceurl` that differs and an expired token each answer 401.

**The token only the gate refuses.** "A forged invoke" ends with a token the SDK's Agent 365 path would accept: signed by the test key, with `iss` `{login_endpoint}/northwind-tenant/v2.0`, `tid` `northwind-tenant`, the bot's client id as `aud`, and `azp` the Agent 365 platform's app, `AGENT_365_PLATFORM_APP_ID` in `microsoft_teams.apps.auth.token_validator`. The activity's tenant is `northwind-tenant`, so the bot's own tenant check would pass it too. Only the issuer gate refuses it. Tried on 18 Nov with no gate: the SDK answers 200 and the handler runs, so the locked test fails when the gate is missing, and makes no call to Microsoft either way (Thahsan, #355, 18 Nov).

**The registry stub.** A small HTTP server on `127.0.0.1` that records what the bot posts to `/api/v1/approval-notifications/{id}/approve` and `/deny`, and answers what the scenario needs. No transport is passed into the bot, so `registry.py` is tested as it runs.

**No new dependency.** The tests sign with PyJWT and `cryptography`, which the workspace already has through the SDK's `pyjwt[crypto]`. They use FastAPI's `TestClient`, which the workspace's dev pins already cover.

**Was "Depends on":** task 0.3, which found on 17 Nov that the validator takes a key set through a public option.

## Data changes

None. No table, migration, seed row or backfill.

## Test strategy

**Terms the scenarios use.**

- "The bot" is `python/teams-bot`'s app, configured for the tenant `northwind-tenant`, with a fake Teams behind it that records what it's asked to send.
- "Jordan's card" is an `ApprovalCard` with a new `notificationId`, `recipient` holding Jordan Blake's identity under `https://login.microsoftonline.com/northwind-tenant/v2.0` with subject `jordan-oid`, actor `Applicant helper`, on behalf of `Maya Chen`, action `write`, resource `Case system`, rule `case-writes-need-approval`, reason `Writes to the case system need a Finance lead's approval.`, and `inboxUrl` `https://auro.northwind.test/approvals`.
- "A signed invoke" is an `adaptiveCard/action` activity with a bearer token the bot's validator accepts.

Scenarios marked "(unit test)" are the implementer's tests, and those marked "(walkthrough)" are run by hand. Neither is locked.

**Locked (Thahsan, `/tests-from-plan`).** Every scenario in `specs/teams-bot/spec.md` and in the `deploy-flow` delta not marked "(unit test)" or "(walkthrough)", as decision 7 has it for the bot's. The `deploy-flow` scenarios run `docker compose config`, as AURO-62's do. `scripts/check-locked-tests.sh` hashes any file, so it needs no change. Whether `make check` runs pytest on that folder is the reviewer's call.

**Unit (implementer).** Settings parsing, each card for each `ApprovalCard` shape, the repeat memory's expiry, each row of the outcome table, and a log capture for the canaries.

**Walkthrough (the demo tenant, on DAE, then on UAT).** There's no emulator or tunnel for a single-tenant bot (ADR-025), so the Teams round trip is checked by hand. DAE deploys only from `develop` (`scripts/ci/deploy-meta.sh`), so this runs on DAE after the final PR has merged:

1. The Entra app, the Azure Bot and the Teams app exist, and Jordan has the app.
2. Open an approval for Jordan, as AURO-28's walkthrough does. His card arrives within a few seconds.
3. Jordan presses Approve. The card changes to the outcome, the approval is `approved`, and the notification's `response` holds the two refs.
4. A second approval: forward the card to Priya, whose identity the one-off step also added, so she reaches the registry as a known person who isn't the approver. She presses Approve and sees that it wasn't sent to her, and the approval stays `pending`.
5. A third: approve it in the console first, then press the card. It shows already decided.
6. Stop the bot, open an approval, start the bot. The card arrives on the registry's retry.

**Rehearsal check (UAT, by Wed 25 Nov, the gate):** AURO-28's, unchanged: after one pending call, Jordan's card arrives.

**Not here:** scene 4 end to end, which is AURO-30's and AURO-114's.

## Non-functional requirements

- **Performance:** a card is sent within 8 seconds or the send fails. An invoke is answered within 5 seconds plus the checks. There is one approver in the demo, and no target for throughput.
- **Security:**
  - Every invoke is checked: issuer, audience, signing keys, `serviceUrl`, channel and tenant.
  - The approver's identity comes only from the verified invoke.
  - The notify token is compared by hash, in constant time, and only on the private port.
  - The bot's Entra app has no Graph permission, so a stolen bot credential reads nothing (ADR-013, TM-TB-7).
  - No secret is in the repo, the image or a log.
- **Accessibility:** the card uses Adaptive Card elements only, with text for every fact and button, so Teams' own screen reader and keyboard support apply. No colour carries meaning.
- **Privacy:** a card shows display names, the action, the resource and the rule's line, in a one-to-one chat with the approver. No arguments, findings or refs (ADR-022). The bot stores nothing, and logs ids and outcomes only.

## Rollout and rollback

Nothing deploys automatically. With no values set, the bot serves `/healthz` only, and the registry sends nothing until `AURO_TEAMS_BOT_URL` is set, so merging this alone changes nothing.

1. Before the code: the Entra app, the Azure Bot and the Teams app's upload to the demo tenant, none of which needs a deploy. The Azure Bot is `auro-teams-bot`, in its own resource group, `auro-bot-rg`, on the Auro UAT subscription. `deploy/tofu/uat/` doesn't know about either, so a `tofu destroy` of UAT leaves the bot alone, and nothing but `docs/DEPLOYMENT.md` records it (Thahsan, 17 Nov).
2. The final PR merges to `develop`, after AURO-28's. DAE deploys only from `develop`, so the bot can't run there earlier.
3. DAE, deployed from `develop`: set the bot's values, assign its public name to port 3978, and set the Azure Bot's messaging endpoint to it. DAE was seeded before the demo tenant existed, and a second run of the seed fails on its fixed ids, so setting the seed's values can't give Jordan his Entra identity. `docs/DEPLOYMENT.md` gains a one-off step, "Adding the approvers' Microsoft identities to the running DAE", which inserts it. Then run the walkthrough. A fault found here is fixed by a further PR to `develop` under this ticket. These are post-merge checks on AURO-29's Plane ticket (Thahsan, #327, 17 Nov).
4. UAT deploys from a frozen branch and not from `develop` (`docs/DEPLOYMENT.md`), so Thahsan cuts a frozen branch that holds this change and AURO-28, and `auro-uat` is re-pointed to it and deployed. This step and the next belong to AURO-123's runbook, which already carries the Wed 25 Nov gate, as AURO-62 handed UAT over (Thahsan, #327, 17 Nov).
5. By Tue 24 Nov: set the bot's values on UAT and move the Azure Bot's messaging endpoint there, as `docs/DEPLOYMENT.md` lists. The Entra app, the Azure Bot and the Teams app stay the same.

Rolling back is unsetting `AURO_TEAMS_BOT_URL` on the registry, which stops cards, and approvals wait in the console inbox. A revert removes the service.

## Observability

One JSON line each, at INFO:

| Event | Fields | When |
|---|---|---|
| `teams_bot.notify` | `notification_id`, `delivered`, `repeat` | A 200 from `/api/notify` |
| `teams_bot.notify_failed` | `notification_id`, `error_kind` | A 502 |
| `teams_bot.notify_refused` | `reason` (`token` or `body`) | A 401 or 400 |
| `teams_bot.answer` | `notification_id`, `verb`, `answer_ref`, `conversation_ref`, `status`, `type` | The registry answered an invoke's post |
| `teams_bot.answer_failed` | `notification_id`, `verb`, `error_kind` | The registry didn't answer |
| `teams_bot.invoke_refused` | `check` | A check in "Taking an answer" failed |

`answer_ref` and `conversation_ref` join the bot's line to the registry's notification row, as AURO-28's risks ask. No line holds an object id, a name, a token or a card.

**Within an hour:** a bot that's down shows as the registry's `approvals.notify_failed`. A bot that Teams can't reach shows as no `teams_bot.answer` after a card. A wrong credential shows as `teams_bot.notify_failed` on every send.

## Risks

- **The tenant.** Low since 17 Nov, when Piyal got access to the demo tenant with a subscription for the Azure Bot. It was High while the tenant wasn't handed over. Nothing has been made there yet, so task 0.4 is the check. Thahsan's gate (17 Nov): Jordan approves in Teams if the card works on UAT by Wed 25 Nov, and in the console inbox otherwise.
- **The Teams app's upload.** High. It takes hours to appear, and the approver needs it installed before a card can reach them. Thahsan asked on 17 Nov for the Azure Bot and the upload early, so both come before the code (tasks 0.4 and 0.6), and Piyal installs the app for Jordan by Fri 20 Nov.
- **The time left.** High. The Applicant helper comes first until Fri 20 Nov, and this change's final PR waits for AURO-28's, due the same day. That leaves Mon 23 and Tue 24 Nov for the final PR, DAE's deploy and walkthrough, a frozen branch and UAT's deploy, in that order, because DAE takes only `develop`. So the four sub PRs, their locked tests and reviews have to be done on the feature branch by Fri 20 Nov, with no check against Teams until the final PR has merged. Anything that can start earlier does: tasks 0.3 to 0.6, and groups 1 to 4 once the plan and its tests are in. If the card isn't working on UAT on Wed 25 Nov, Jordan approves in the console, and this change lands after Demo 1.
- **The frozen branch.** Medium. UAT only runs what a frozen branch holds, and Thahsan cuts it. A final PR that merges after the last cut before Wed 25 Nov misses the gate even if the code works on DAE.
- **AURO-28 slips or changes the contract.** Medium. This change builds on its branch (decision 1) and follows it.
- **Opening a chat by object id.** Medium. Unchecked (decision 5).
- **What the SDK verifies.** Medium. ADR-025 names four checks, and nobody has confirmed which of them `microsoft-teams-apps` makes itself. Task 0.3 does, before any handler is written.
- **One bot for DAE and UAT.** Medium. There is one Entra app and one Azure Bot, and an Azure Bot has one messaging endpoint (Piyal, 17 Nov). So cards work on DAE until the move, by Tue 24 Nov, and on UAT after it, never on both, and nothing can be fixed against DAE once the endpoint has moved without moving it back. DAE still needs a public name for the bot until then (task 0.5).
- **The notify token.** Low. Whoever holds it and can reach port 8080 can send cards. They can't decide anything.
- **The bot's token.** Medium. AURO-28 lists it: with it and the internal listener, someone can answer any card as its approver.
- **A duplicate card after a restart.** Low (decision 4). Accepted for Demo 1 (Thahsan, #327, 17 Nov).
- **The client secret.** Low. It is a Coolify secret with a short expiry. Follow-up after the demo: move UAT's bot to a user-assigned managed identity (decision 6).

## Stop and amend, specific to this plan

- AURO-28 changes `ApprovalCard`, `CardDelivery`, `CardResponse`, the bot's endpoint or the two operations.
- Task 0.3 finds that a chat can't be opened by object id, so the bot needs a store.
- Task 0.3 finds that the SDK can't be made to check a signing key the tests control, and the reviewer wants locked tests for the invoke path anyway.
- The private port can't be kept off the public proxy on DAE or UAT.
- The bot needs a Graph permission.

## Alternatives considered

- **The bot polls the registry for cards:** rejected by AURO-28.
- **Power Automate, or a Go bot:** rejected by ADR-025 and ADR-005.
- **`Action.Submit`:** rejected. `Action.Execute` lets the answer replace the card, and ADR-025 names it.
- **Checking the approver in the bot:** rejected (decision 3).

## I'm not sure about

Piyal's section. Prompts offered on 17 Nov, from what the draft couldn't settle. Piyal answered 1 and 2, and put 3 to 7 to the reviewer in the plan PR, who answered them the same day:

1. Answered on 17 Nov: the demo tenant holds the Azure Bot, in its own subscription.
2. Answered on 17 Nov: one Entra app and one Azure Bot, whose messaging endpoint moves from DAE to UAT. Thahsan's gate, the card working on UAT by Wed 25 Nov, puts the move at Tue 24 Nov.
3. Answered by Thahsan on 17 Nov, on #327: a client secret is acceptable for Demo 1, as a Coolify secret with a short expiry, with a managed identity on UAT as a follow-up (decision 6).
4. Answered by Thahsan on 17 Nov: locked tests in Python are acceptable, marked `acceptance`, with the test key set given through the app in tests only (decision 7).
5. Answered by Thahsan on 17 Nov: a duplicate card after a restart is acceptable for Demo 1 (decision 4).
6. Answered by Thahsan on 17 Nov: no. `note` stays empty from Teams, and notes go in through the console.
7. Answered by Thahsan on 17 Nov: Piyal installs the app for Jordan by Fri 20 Nov, with task 0.6's upload.
