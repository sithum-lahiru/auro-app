# Design: AURO-76 Connect reads Microsoft 365 Copilot activity

How Connect reads the demo tenant, what it sends the registry, and what the registry does with it. The scene 1 swimlane in `docs/data-model.md` is the picture. This file fixes the shapes.

## Interfaces

### Contract: `api/typespec/connect.tsp`

A new file, imported by `main.tsp`. It follows ADR-030, apart from the batch writes noted under "Decisions". No field carries content: no prompt, response, file name, email subject or file text.

```tsp
import "@typespec/http";
import "./vocab.tsp";
import "./common.tsp";
import "./http.tsp";

using Http;
using AuroHttp;

namespace Auro;

/** Which feed a run reads: connect.source.kind, without inventory. */
enum ConnectSourceKind { labels, interaction_export, audit }

enum ConnectRunStatus { running, succeeded, failed }

/** connect.interaction.status */
enum ConnectInteractionStatus { provisional, confirmed, unmatched, unverified }

/** Opens a run. The source is created on first use, keyed by vendor, kind and account. */
model ConnectRunCreate {
  /** The adapter key, such as `microsoft`. */
  @pattern("^[a-z][a-z0-9-]{0,63}$")
  vendor: string;

  kind: ConnectSourceKind;

  /** The vendor account, such as a tenant id. */
  @minLength(1)
  @maxLength(256)
  accountRef: string;
}

model ConnectRun {
  id: uuid;
  sourceId: uuid;
  kind: ConnectSourceKind;
  status: ConnectRunStatus;

  /** Where the source's last successful run got to. Absent on its first run. Opaque to the registry. */
  cursor?: string;

  startedAt: utcDateTime;
  finishedAt?: utcDateTime;
}

model ConnectLabel {
  /** The vendor's stable id. Never matched on the name. */
  @minLength(1)
  @maxLength(256)
  externalId: string;

  @maxLength(256)
  name?: string;

  priority?: int32;

  @maxLength(256)
  parentExternalId?: string;
}

/**
 * The account's whole label catalogue. A known label missing from it is retired.
 * Never empty: an empty answer from the vendor is far likelier a fault than an
 * account with no labels, and would retire the whole catalogue.
 */
model ConnectLabelBatch {
  @minItems(1)
  @maxItems(1000)
  labels: ConnectLabel[];
}

model ConnectLabelResult {
  upserted: int32;
  retired: int32;
}

/** A principal as the vendor names it: an issuer URI and the vendor's id (ADR-012). */
model ConnectActor {
  type: PrincipalType;

  @minLength(1)
  @maxLength(512)
  issuer: string;

  @minLength(1)
  @maxLength(512)
  subject: string;
}

/** Something the vendor's AI read. */
model ConnectItem {
  /** A stable reference Connect derives, such as a keyed hash of the file's SharePoint id, or of its URL without one. Never a name. */
  @minLength(1)
  @maxLength(128)
  ref: string;

  /** The resource it belongs to, when Connect's config maps it. */
  @pattern("^[a-z0-9][a-z0-9._-]{0,127}$")
  resourceKey?: string;

  /** The label id the vendor's audit says it carried when it was read. A file carries at most one sensitivity label. Audit runs only. */
  @minLength(1)
  @maxLength(256)
  labelAtRead?: string;

  /** The label id Connect saw when it looked the file up itself: every export item, and an audit item for a file the audit lists only in `Contexts`. */
  @minLength(1)
  @maxLength(256)
  labelAtCheck?: string;
}

model ConnectInteraction {
  /** The vendor's conversation id. */
  @minLength(1)
  @maxLength(256)
  threadRef: string;

  /** The vendor's id for the person's prompt. */
  @minLength(1)
  @maxLength(256)
  messageRef: string;

  occurredAt: utcDateTime;

  /** The vendor agent that acted, such as Microsoft 365 Copilot. */
  agent: ConnectActor;

  /** The person it acted for. */
  person?: ConnectActor;

  @maxItems(32)
  items: ConnectItem[];

  /**
   * The vendor's app the person used, such as `word` or `chat`, as Connect's own
   * fixed table names it. Never the vendor's raw value. Copied to the decision's
   * `refs.app_class`.
   */
  @pattern("^[a-z][a-z0-9_]{0,63}$")
  appClass?: string;
}

model ConnectInteractionBatch {
  @minItems(1)
  @maxItems(100)
  interactions: ConnectInteraction[];
}

model ConnectInteractionResult {
  threadRef: string;
  messageRef: string;
  interactionId: uuid;
  status: ConnectInteractionStatus;

  /** The decision this batch wrote or found for the interaction. */
  decisionId: uuid;
}

model ConnectInteractionBatchResult {
  results: ConnectInteractionResult[];
}

model ConnectRunSucceed {
  /** Where the next run starts. Absent leaves the source's cursor as it was. */
  @maxLength(1024)
  cursorAfter?: string;

  @minValue(0)
  recordsRead: int32;
}

model ConnectRunFail {
  /** A stable code, such as microsoft_throttled. Never a message from the vendor. */
  @pattern("^[a-z][a-z0-9_]{0,63}$")
  code: string;

  @minValue(0)
  recordsRead?: int32;
}

/**
 * Connect's runs. Only Connect's service token is accepted here, and that
 * token is accepted nowhere else.
 */
@tag("Connect")
@useAuth(BearerAuth)
@route("connect-runs")
interface ConnectRuns {
  /** Opens a run. 409 `run-in-progress` while another run of the same source is running. */
  @post
  create(@body body: ConnectRunCreate): {
    @statusCode _: 201;
    @body body: ConnectRun;
  } | ProblemResponse;

  /** Replaces the account's label catalogue. Labels runs only, while running. */
  @route("{id}/labels")
  @put
  putLabels(@path id: uuid, @body body: ConnectLabelBatch): ConnectLabelResult | ProblemResponse;

  /** Records interactions and has each one decided. Export and audit runs only, while running. */
  @route("{id}/interactions")
  @put
  putInteractions(@path id: uuid, @body body: ConnectInteractionBatch): ConnectInteractionBatchResult | ProblemResponse;

  /** Closes a run as succeeded and moves the source's cursor. */
  @route("{id}/succeed")
  @post
  succeed(@path id: uuid, @body body: ConnectRunSucceed): ConnectRun | ProblemResponse;

  /** Closes a run as failed. The source's cursor stays where it was. */
  @route("{id}/fail")
  @post
  fail(@path id: uuid, @body body: ConnectRunFail): ConnectRun | ProblemResponse;
}
```

The operations' own Problem types:

| Status | `type` | When |
|---|---|---|
| 401 | `no-session` | No bearer token, a wrong one, or a Connect token on any other operation. One type, so a caller learns nothing about which |
| 403 | `no-role` | A console session on a Connect operation |
| 409 | `run-in-progress` | `create` while the source has a running run |
| 409 | `run-not-running` | Any write to a run that has finished |
| 409 | `wrong-kind` | Labels on an export or audit run, or interactions on a labels run |
| 400 | `invalid-request` | Also an interactions batch that the contract allows but `Decide` wouldn't. See "Interactions" below |
| 500 | `internal` | `Decide` refused a request the registry had already checked |
| 503 | `unavailable` | The database or the Authorizer is down. See "Interactions" below |

**Every valid batch gives a valid `Decide` request.** The contract's limits sit inside AURO-89's `Validate` rules:
- an interaction has at most 32 items with at most two labels each, a `labelAtRead` and a `labelAtCheck`, so at most 64 distinct labels, which is `Validate`'s limit. Only an audit item for a `Contexts` file can carry both, so in practice it's far fewer, but a third label on an item would break this;
- `refs` is fixed at `thread`, `message` and `app_class`, against 16, and each value fits its pattern and 256;
- `findings` holds no ids, so it stays far under 4 KiB;
- issuers, subjects, label parts and resource keys share `Validate`'s lengths and patterns, and label ids can't be empty, as `Validate` wants of every label part.

Connect keeps its side of this in `mapping.py`, so that what Microsoft sends never reaches the registry in a shape the contract refuses. A refused batch stops the source (see "Interactions" below), so each case is handled before sending, with a unit test each:
- **`appClass`** goes through a fixed table: `IPM.SkypeTeams.Message.Copilot.Word` and the audit's `AppHost` `Word` become `word`, `BizChat` becomes `chat`, `WebChat` becomes `web_chat`, and likewise for Excel, PowerPoint, Teams, Outlook, OneNote, Loop and CoworkChat. The audit's `Office`, which the demo tenant gave for Copilot Chat, becomes `chat` too, and `SharePoint` becomes `sharepoint` (amended 14 November 2026). A value the table doesn't know is left out, never sent raw.
- **Items** are de-duplicated by `ref`, and labels are compared field by field. When two share a ref, a labelled one wins over an unlabelled one. Two with different labels in the same field aren't merged: the second's ref is keyed over its id or URL and its label id, so both labels reach `Decide`, and the run's log line counts a ref conflict. A `labelAtRead` and a `labelAtCheck` on one ref are different fields, so they always share one item, as when the audit lists a file in both `AccessedResources` and `Contexts`. If a ref conflict has already keyed a second item, the `labelAtCheck` goes on the item that kept the plain ref. If the entry's `SiteUrl` and the drive item's `webUrl` match different sites, the shared item takes the longer match, as items are sent longest matched site first. Either way no label is lost, so a duplicate can't turn a flag into an allow. If more than 32 remain, labelled items are kept first, then items with a `resourceKey`, then the rest in the order Microsoft gave them. The run's log line counts the items dropped. The items kept are then sent longest matched site first: an item on a named site such as `applicant-files` comes before one on a catch-all, and items with no `resourceKey` come last, otherwise in the order Microsoft gave them. So the resource, the first item with a `resourceKey`, is a named data source whenever the prompt read one.
- **An empty label id** from Microsoft becomes no label.

`Validate` also wants `on_behalf_of` to be a `person` and the actor not to be one, which TypeSpec can't say. So the registry builds each interaction's request and runs AURO-89's `Validate` on the whole batch before it writes anything. Any failure answers 400 `invalid-request` naming the item's index and the field, never the value, and nothing is written.

The checked request leaves `interaction_id` and `supersedes_id` empty, since neither exists until the first transaction and the matching rules run. That's safe: `Validate` only requires that they appear on observations, never that they're set. The request sent later is the checked one with those two filled in, so it can't fail `Validate` where the check passed.

### The service token

- Connect holds a random token: 32 bytes, base64url, made with `openssl rand`. It sends it as `Authorization: Bearer`.
- The registry holds only its SHA-256, in hex, in `AURO_CONNECT_TOKEN_SHA256`. It compares hashes in constant time, and the token is never logged.
- A matching token resolves to the principal of type `app` with key `connect`. `vocab.principal_type` has no `system`, and adding one would need a migration. The `api.request` line carries that principal's id.
- **Every deployment gets that principal, not only Northwind's.** When `AURO_CONNECT_TOKEN_SHA256` is set, the registry creates it at start-up if it's missing: `INSERT … ON CONFLICT (key) DO NOTHING`, as `app`, `source = seeded`, `status = active`, named `Auro Connect`. No seed, migration or manual step is needed.
- When `AURO_CONNECT_TOKEN_SHA256` is unset, the registry still serves, creates nothing, and every Connect operation answers 401. A laptop without Connect needs nothing new.
- The registry refuses to start, and says which, in two cases (the AURO-71 rule):
  - the hash is set but isn't 64 hex characters;
  - a `connect` principal exists but isn't an active `app`.

  It never reactivates a principal someone retired.
- **Retiring the principal cuts Connect off on its next request,** without a restart. Every Connect operation opens a transaction before it writes, so its first transaction starts by reading the `connect` principal through a new `registry.ConnectActive(ctx, tx, id)`, which joins the caller's transaction as ADR-028 asks of a function that reads another area's table. If it's no longer an active `app`, the operation answers 401 `no-session`, the same as a refused token, and writes nothing. The bearer check stays a hash compare with no database read, so the gate itself never waits on Postgres. To cut Connect off for good, retire the principal and then unset `AURO_CONNECT_TOKEN_SHA256` before the next restart, since the registry refuses to start with the hash set and the principal retired. `cmd/registry/README.md` says so.
- Bearer requests carry no cookie, so the cross-origin check for writes doesn't apply to them. A request with both a cookie and a bearer token is judged on the bearer token alone.

**Connect's token in the role table (amended 16 November 2026).** AURO-64 reaches `develop` before this change, so this change builds what AURO-64's `design.md` hands over under the same heading (agreed on #149, and handed over by #290).
- AURO-64's `requireRole` refuses every operation `roleTable` doesn't list with 403 `no-role`. `requireConnect` sends a request with Connect's token to the same `api` handler, so without an entry every Connect call is refused. Git merges `server.go` cleanly, so only the tests show it.
- A role can't fix it: `allows` reads roles from the session, and a token request has none. `anySession` checks nothing, so only the mux would keep sessions out.
- So `access` in `internal/api/roles.go` gains a third kind, `connectToken bool`. `allows` passes it only when the context carries Connect's marker, and never on a session.
- **The marker passes nothing else.** AURO-64's `allows` returns true for an `anySession` entry before it reads anything, so today only the mux, with `refuseBearer` on `/api/v1/me`, keeps the token off `GetMe`. So `allows` checks the marker first: a request that carries it passes a `connectToken` entry and no other, whether that entry names roles or is `anySession`. The table then holds without the mux. Such a refusal is titled "Auro Connect can't use this operation.", since `GetMe`'s entry has no title of its own. Thahsan raised this on #287.
- `requireConnect` sets the marker in its `default:` branch, after the token matches, through `withConnect(ctx)`, under its own unexported context key. It isn't `requestInfo.principalID`, because a session sets that too.
- The five operations, `ConnectRunsCreate`, `ConnectRunsPutLabels`, `ConnectRunsPutInteractions`, `ConnectRunsSucceed` and `ConnectRunsFail`, go in the table as `connectToken` entries, each with `connectOnly`'s title, "Only Auro Connect can use this operation."
- `TestEveryOperationHasARole` accepts the kind, and fails an entry that sets more than one.
- Nothing a caller sees changes. This change's locked tests already hold the three outside behaviours: Connect's token opens a run (`runs_test.go`), an `admin` session on a Connect operation gets 403 `no-role`, and Connect's token elsewhere gets 401 (`token_test.go`). With AURO-64 merged in and no entry, the first fails. So the new requirement's scenarios are unit tests, and `tests.lock` doesn't change. One of AURO-64's three scenarios isn't locked here: the token with a session's cookie on a console operation. It's a unit test through `NewHandler`.
- It can't be built until AURO-64 is on `develop` and merged into this branch, since `roles.go` is AURO-64's.

### Runs: one at a time per source

`connect.sync_run` has no index that allows only one running run per source, and this change adds no migration. The lock on the source row does that job instead. `create` is one transaction:
1. Upsert `connect.source` by `(vendor, kind, account_ref)` with `INSERT … ON CONFLICT … DO UPDATE`. That locks the source row until commit, whether it was new or not.
2. Close an abandoned run: a run of this source still `running` after 1 hour, when Connect died mid-run, becomes `failed` with `error = abandoned`. Without this, one crash would stop the source for good.
3. If a run of this source is still `running`, answer 409 `run-in-progress`.
4. Otherwise insert the run, with `cursor_before` set to the source's cursor.

Two `create` calls for one source queue on the lock. The second one sees the first one's run and answers 409.

`succeed` and `fail` lock the run row with `SELECT … FOR UPDATE` before checking that it's `running`. A run closed as abandoned therefore can't be closed again.

### Interactions: what the registry does with a batch

The Authorizer writes each decision on its own database connection, and `decisions.decision.interaction_id` references `connect.interaction`. It also inserts an unknown actor before it decides (AURO-89), under the same `UNIQUE (issuer, subject)` the registry inserts under. So everything a `Decide` request names must be committed before the request is sent. Otherwise the decision fails its foreign key, and a new person's insert waits on the registry's uncommitted row until the deadline. Each interaction therefore takes two short transactions, in batch order.

**The first transaction records the interaction, and commits.**
1. **Resolve the run.** The run gives the vendor, the account and the kind.
2. **Resolve the agent and the person** by `(issuer, subject)` in `registry.principal_identity`. An unknown one becomes an observed principal and identity, as sign-in does today. Since the Authorizer may insert the same one at the same moment, the registry inserts the principal and the identity under a savepoint, the identity with `ON CONFLICT (issuer, subject) DO NOTHING`. If the identity wasn't inserted, it rolls back to the savepoint, so no principal is left without an identity, and reads the existing row. Whichever insert lands first wins, and both use its principal.
3. **Upsert `connect.interaction`** by `(vendor, account_ref, thread_ref, message_ref)`, as the tables below say. A new row is written whole. On a row that already existed, only the items are merged here; its status, match and decision ids change in the second transaction, with the decision. Items merge by ref: a new ref is added, and a ref already there gains the incoming `label_at_read`, and the incoming `label_at_check`, when it has one, in place of the stored one. An incoming item with no `label_at_check`, such as an audit's `AccessedResources` entry, leaves the stored one, so confirming an export's row keeps what Auro saw. That's the last lookup written, which is usually the latest made. An export run and an audit run that overlap can write an older lookup last, so after a relabel the row can show the earlier label. Each decision keeps the labels its own request carried.

**The second transaction decides, and commits.**
4. **Lock the rows** with `SELECT … FOR NO KEY UPDATE`, in id order: the interaction's row, and under audit rule 3 the provisional row too. The export and the audit are separate sources with separate run locks, so without this both could decide one interaction at once. It's `FOR NO KEY UPDATE`, not `FOR UPDATE`, because the Authorizer's foreign-key check takes a key-share lock on the row, which `FOR UPDATE` would block until the deadline.
5. **Apply the tables again** to the rows as they are under the lock. If the interaction no longer needs a decision, because the other source decided it in between, commit without calling `Decide`.
6. **Call `Decide`** where the tables say so, then store the decision id in `provisional_decision_id` or `confirmed_decision_id`, with the row changes the tables give.

An export interaction:

| Row before | Row after | Decided |
|---|---|---|
| None | `provisional`, `match_method = none`, items with `label_at_check` | Yes, as the provisional decision |
| `provisional` with neither decision, left by an export whose `Decide` failed | Items merged | Yes, as the provisional decision |
| Any other | Items merged, nothing else changes | No |

So an export never decides a row the audit wrote, or one that already has a decision. An export that arrives after its audit, likely on Connect's first start when every loop reads history at once, records nothing new.

An audit interaction takes the first rule that fits, in this order:

| # | Row before | Row after | Decided |
|---|---|---|---|
| 1 | A row by keys that has a `confirmed_decision_id` | Unchanged | No |
| 2 | The export's row by keys, still `provisional` | `confirmed`, `match_method = ids`, `confirmed_at`, items merged as step 3 says | Yes, with `supersedes_id` set to its provisional decision when it has one |
| 3 | The audit has a person, and one row is the closest in time to `occurredAt` among those within 2 minutes that are `provisional`, for the same person, with a provisional decision and no confirmed one | A row for the audit's own keys, `unverified`, `match_method = user_time`. The provisional row also becomes `unverified` with `match_method = user_time` | Yes, superseding the provisional row's decision. Both rows store it as `confirmed_decision_id`. Its `interaction_id` is the audit row's |
| 4 | Anything else, including two candidates equally close, and an audit with no person | A row for the audit's keys, `unmatched`, `match_method = none` | Yes, as its only decision, stored as `confirmed_decision_id` |

Two prompts within 2 minutes in one chat is the usual case, and rule 3 is the path every audit interaction takes if the ids don't join. Taking the closest, and refusing to guess on a tie, keeps one audit from superseding the other prompt's decision.

Under rules 3 and 4 the audit's own row is committed in the first transaction with no decision, so `interaction_id` names a committed row. The rows that existed before change only in the second transaction, with the decision. So if `Decide` fails, the next run finds the audit's row by keys with no confirmed decision and the provisional row unchanged: rule 1 doesn't fit, the rules run again, and the audit's row keeps its id.

A re-sent interaction is harmless. The keys find the row, and an interaction that already has its decision isn't decided again, so a rerun from an old cursor writes nothing new. That holds after a `user_time` match too, because the audit's keys now have their own row and rule 1 finds it.

When `Decide` doesn't answer OK, the registry stops the batch. Interactions before it in the batch keep their rows and decisions. The failed one keeps its row with no decision, so a later run decides it. What it answers depends on the gRPC code:

| Code | Answer | Meaning |
|---|---|---|
| `UNAVAILABLE`, `DEADLINE_EXCEEDED`, `RESOURCE_EXHAUSTED` | 503 `unavailable` | Passing. Connect fails the run with `authorizer_unavailable`, and the next tick retries |
| Any other, such as `INVALID_ARGUMENT` | 500 `internal`, with the code logged | The registry and the Authorizer disagree about the contract. That's a bug, and retrying won't fix it |

Connect fails the run with `rejected_batch` on a 400 or a 500, and logs the batch's index and the field. The cursor doesn't move, so the source stops until the bug is fixed. This is deliberate: a stopped source is visible, while skipping the interaction would lose it without anyone knowing. A valid batch can't get either answer, so only a bug reaches this path.

### `Decide` (AURO-89), as the registry calls it

| Field | Value |
|---|---|
| `entry_point`, `kind`, `identification` | `connect`, `observation`, `observed` |
| `actor` | The interaction's agent: `vendor_agent`, its issuer and subject |
| `on_behalf_of` | The interaction's person, when present: `person`, its issuer and subject |
| `action` | `read` |
| `resource` | `data_source` with the `resourceKey` of the first item that has one, which the item order makes the most specific site the prompt read. Unset when none has, though Connect doesn't send such an interaction (see below) |
| `labels` | The run's vendor and account, plus each distinct label id, at most 64. Export runs use `label_at_check`. Audit runs use each item's `label_at_read`, and its `label_at_check` as well when it has one, which only a `Contexts` file does, so neither field can drop a label |
| `refs` | `thread` and `message`, plus `app_class` when the interaction has `appClass` |
| `findings` | `{"provisional": true, "items": <count>}` for export, with `false` for audit. No ids: the labels are already in `labels`, and the item refs stay on the interaction row |
| `interaction_id` | The interaction's id |
| `supersedes_id` | Audit only, per the table above |

The Authorizer maps label ids to data classes (ADR-031, from AURO-89). Connect and the registry never decide that a label means `pii`. A label with no mapping denies with `unknown_label`, so an observation that carries one shows as flagged. That fails closed on purpose: a label someone adds in Microsoft is flagged until it's mapped. An item with no label sends no label.

**Every SharePoint or OneDrive file has a resource.** `Validate` allows an observation with no resource, but AURO-89 decides it as `unknown_resource`, a deny shown as flagged. Sending those would flag every Copilot chat that read no file, which is noise that buries scene 1 and says nothing true about the person. Dropping every file outside the two named sites would lose the read scene 1 is about, such as a Personal Information copy of an applicant file in Maya's OneDrive. So Connect's config ends with two catch-all sites, the tenant's SharePoint root and its OneDrive host, mapped to two seeded data sources that declare no data classes. Every SharePoint or OneDrive file then reaches the registry with a registered resource, and the Authorizer decides it on the data classes it builds from the file's labels. A Personal Information file anywhere in the tenant is flagged by `no-pii-reads-by-vendor-agents`, and an unlabelled one is allowed by D-002's permit, unless its data source is declared `pii`, as `applicant-files` is.

**What isn't sent.** What's left is a prompt that read no file, or only something that isn't a SharePoint or OneDrive file, such as an email or a web search. None of it has a URL Auro can tie to a resource. A labelled email read alongside a file still sends its label (see "The audit source"); one read alone is in "I'm not sure about". `mapping.py` drops an interaction with no item that has a `resourceKey`, and the run's log line counts it as `unmapped`. Nothing about it reaches the registry. Recording it belongs with a decision AURO-89 can give an observation with no resource, which is later work, and is in "I'm not sure about". The registry still accepts such an interaction, so the contract doesn't change, and decides it as above.

D-002's Northwind pack needs three things, agreed with its author, Sabe, before it's written:
- `no-pii-reads-by-vendor-agents` flags when either the request's data classes or the resource's declared ones hold `pii`. AURO-89 keeps the two apart: `context.data_classes` is the request's classes plus the label mapping, and the declared ones stay on the resource entity. The request's classes cover the catch-alls, which declare none. The declared ones cover an unlabelled file on a data source declared `pii`, such as `applicant-files` (`demo/northwind/seed.sql`). The seed's placeholder reads only `resource.data_classes`, which would never flag a catch-all.
- A case in `demo/northwind/cases.yaml`, AURO-89's case file: a vendor agent reads `applicant-files` with no data classes, and `no-pii-reads-by-vendor-agents` denies it. The walkthrough can't show this, since its applicant file is labelled.
- The permit behind the walkthrough's allowed row is written on data classes and actions, not resource keys, so it covers `policy-library` and the catch-alls without naming them. Rules never name a vendor (ADR-009), and a key such as `northwind-onedrive` names a vendor's product.

**The people.** AURO-89 denies a request whose person isn't registered (declared or seeded, and active) with `unknown_principal`. Connect names people by their Entra object id, so each Northwind person needs an Entra identity on their seeded principal, or every observation is flagged as an unknown person instead of by its rule. The seed gives them one from a setting (see "Data changes"). This also links a person's console sign-in through Entra to their seeded principal, as ADR-012 expects.

The registry dials `AURO_AUTHORIZER_ADDR` over plain gRPC inside the deployment, with a 2-second deadline per call. Unset means every interactions batch answers 503, while labels and runs still work.

The client lives in its own small package, `internal/authorizerclient`, beside `internal/policy`. It holds the dial, the deadline and the mapping from gRPC codes to the two answers above, because HK-001 dials the same service with the same rules. `internal/connect` declares the one-method interface it needs, so its own tests use `policytest.Fake`.

### Connect (Python)

```
python/connect/src/auro_connect/
  app.py            # FastAPI: /healthz as today, and the loop's lifespan
  config.py         # the config file, strict
  loop.py           # one asyncio task per source, on its schedule
  api.py            # the Auro API client, on python/models, with the bearer token
  microsoft/
    credential.py   # azure-identity: certificate, or workload identity on AKS
    labels.py       # the label catalogue
    export.py       # the interaction export, plus label_at_check
    audit.py        # Management Activity API, CopilotInteraction records
    mapping.py      # vendor records to ConnectInteraction; content is dropped here
```

**The config file.** `CONNECT_CONFIG` names it, and the repo ships `config/connect/connect.example.yaml`, with Northwind values only:

```yaml
vendor: microsoft
tenant_id: ${ENTRA_TENANT_ID}
client_id: ${CONNECT_CLIENT_ID}
credential: { kind: certificate, path: ${CONNECT_CERT_PATH} }   # or { kind: workload_identity }
ref_key: ${CONNECT_REF_KEY}   # 32 random bytes, base64url, one per deployment
schedules: { labels: 60m, interaction_export: 5m, audit: 15m }
resources:   # the longest match wins, on whole path segments
  - site: https://northwind.sharepoint.com/sites/NorthwindApplicantFiles
    key: applicant-files
  - site: https://northwind.sharepoint.com/sites/NorthwindPolicyLibrary
    key: policy-library
  - site: https://northwind.sharepoint.com/       # every other SharePoint site
    key: northwind-sharepoint
  - site: https://northwind-my.sharepoint.com/    # every OneDrive
    key: northwind-onedrive
```

**One run.** `POST /connect-runs` opens the run, then:
1. read Microsoft since the cursor;
2. send the result in batches of up to 100;
3. close with `succeed` and the new cursor, or with `fail` and a code.

A 409 `run-in-progress` skips that tick.

**The labels source.** `GET /security/dataSecurityAndGovernance/sensitivityLabels`, the whole catalogue, every run. A label's `sensitivity` value becomes `priority`. There's no cursor.

**The export source.**
- For each licensed user, `getAllEnterpriseInteractions` with `createdDateTime` after the cursor minus 5 minutes and before the run's start time, since Graph wants both bounds on that filter. The unique keys absorb the overlap. With no cursor, on a source's first run, it reads from 7 days ago, the same reach as the audit.
- One interaction per `userPrompt`. Its `aiResponse` is joined by `requestId`, and their files are merged into one item list, then de-duplicated and capped as "Every valid batch" says.
- For each SharePoint or OneDrive file, the share id gives the drive item, with its `sharepointIds` and `webUrl`, and `extractSensitivityLabels` gives `label_at_check`. A file whose lookup answers 403 or 404 holds back its interaction, counted `unresolved`, as the audit does (see "An entry Connect can't resolve"). The `/shares` check on 12 Nov showed a site file's `Doc.aspx` link answering 403 under `Files.Read.All`, so if the export gives that form, the route in "A site file's `Doc.aspx` link" covers the export too. Only files with a URL become items. Anything else the interaction names, such as an email, doesn't, since the export can't see an email's label without a mail permission. The audit sends a labelled email's label (see below), so an export row that read one stays allowed until the audit supersedes it, which is what the audit is for.
- An item's `ref` is HMAC-SHA-256, keyed with `ref_key`, in hex, of the file's SharePoint item id when there is one, and of its normalised URL otherwise. The item id is `listItemUniqueId`, a GUID, lowercased without braces. The export takes it from the drive item's `sharepointIds`, asked for with `$select`. A `Doc.aspx` link gives it in its `sourcedoc` parameter, which holds the same GUID. The audit takes it from `ListItemUniqueId` when that's a GUID. The id comes first because a drive item's `webUrl` for an Office file is often a `_layouts/15/Doc.aspx?sourcedoc=…` link rather than a path, while the audit's `SiteUrl` is usually the path, so the URL alone would give one file two refs. The normalised URL, for a file with no id, drops the query and fragment, percent-decodes the path, then lowercases the whole, since the audit's `SiteUrl` can add `?web=1` and encode the path differently. A plain hash would let anyone holding a ref confirm a guessed URL, and Northwind's file names follow a pattern such as `NW-2026-0042`. The export and the audit use the same key and the same rule, so one file gives one ref from either source, and its items merge. Microsoft's sample audit record shows a `ListItemUniqueId` that isn't a GUID, so whether the audit side merges is unverified until the walkthrough. Changing the key breaks the match with older rows, so it's set once per deployment and kept with the certificate.
- `resourceKey` comes from the longest `site` in the config that matches the file's normalised URL: the drive item's `webUrl` in the export, and `SiteUrl` for an `AccessedResources` entry in the audit. The scheme and host must be equal, and the site's path, normalised the same way, must be a prefix of the file's path in whole segments. A path that starts with a sharing link's two segments, such as `/:w:/r`, drops them before matching, so a link gets its file's site. So `/sites/NorthwindPolicyLibraryOld` falls to the SharePoint catch-all, not `policy-library`. A URL on neither host gets no `resourceKey`. The audit uses the same rule.
- The cursor is the newest `createdDateTime` seen.

**Copilot Chat's files come from the audit alone (amended 14 November 2026).** Thahsan's decision of 13 Nov, after the demo-tenant checks of 13 and 14 Nov.

- **What the tenant showed.** The export lists none of the files a Copilot Chat prompt read: `attachments`, `contexts` and `links` name no file, and the only trace is a file's URL inside an adaptive card's text, for a OneDrive file and never for a site file. Copilot in Word still lists its open document in `contexts`. The audit's record for the same Chat prompt lists both the site file and the OneDrive copy in `AccessedResources`, each with its label and `ListItemUniqueId`.
- **The decision.** The export doesn't parse an adaptive card. A card is content, which the parser never reads (see "Content"), its list is incomplete, and it never has the site file. So a Chat prompt's export record has no item and is `unmapped`, as any prompt that read no file is.
- **What that means.** A Chat prompt has no provisional row. Its row first appears when the audit has its record, under rule 4 of "Interactions", when no provisional row of the same person is within 2 minutes: `unmatched`, with the audit's decision as its only one. That's 60 to 90 minutes after the prompt or more. A Word prompt keeps its provisional row from the export's `contexts`, and the audit confirms it as before.
- **A Chat record can take a Word prompt's row.** With no export row of its own, a Chat audit record never fits rule 2, so it reaches rule 3. If the same person asked Copilot in Word within 2 minutes, that prompt's provisional row is rule 3's candidate. The Chat record's decision then supersedes the Word row's, and both rows end `unverified`. When Word's own audit record arrives, rule 1 leaves it undecided, since its row has a confirmed decision. If Word's record is processed first, rule 2 confirms its row and the Chat record falls to rule 4, which is right. The order isn't known. **This can turn a flag into an allow:** a Word prompt on a labelled file is flagged from the export, a Chat prompt on an unlabelled file follows within 2 minutes, and the Chat record's allow supersedes the flag. Both rows are marked `unverified`, never `confirmed`, but the console shows the latest row of the chain, the allow. That breaks the rule this design keeps elsewhere (see "An entry Connect can't resolve"). This amendment doesn't change rule 3, since that changes the registry and its locked tests. The walkthrough leaves 5 minutes between the Word prompt and any Chat prompt, which protects the walkthrough and nothing else. Thahsan decided on 14 Nov to leave rule 3 as it is for Demo 1 (see "I'm not sure about").
- **Nothing in the registry or the contract changes.** Rules 3 and 4 already cover an audit interaction with no export row, and the locked tests already cover both.
- **The app table gains two of the audit's values.** The tenant's Chat records have `AppHost` `Office`, which becomes `chat`, and one has `SharePoint`, which becomes `sharepoint`. The table serves both sources, so the export's `IPM.SkypeTeams.Message.Copilot.SharePoint`, which the tenant also gave, becomes `sharepoint` too. Without them those rows arrive with no `appClass`.
- **Checked on 14 Nov.** A 24-hour audit read gave 15 `CopilotInteraction` records. The Chat prompt naming the site file had an entry for it with a label and a `ListItemUniqueId`, and `UserKey` was the person's Entra object id in all 15. The Word records, 11 of them, had `AccessedResources` empty and the open document in `Contexts`, as planned.
- **Rollback.** Remove `mapping.py`'s two new rows. Chat rows then arrive with no `appClass`, and nothing else changes. Reverting the whole `-ChatFiles` sub PR does that too, but it also carries the follow-up to #244 and #245, so the licence would again match by name, a refused user would again fail the run, and a lone prompt would again be sent at once.

**The audit source.**
- It starts the `Audit.General` subscription if it isn't running. This is idempotent: the source lists subscriptions first.
- It reads the content blobs from the cursor to now, in windows of at most 24 hours, never earlier than 7 days ago, following `NextPageUri`. The windows are the API's `startTime` and `endTime`, which filter on when a blob became available (`contentCreated`) and are designed not to overlap.
- It keeps only records whose `Operation` is `CopilotInteraction`.
- One interaction per message in `Messages` with `isPrompt`, keyed by `ThreadId` and that message's `Id`. `AccessedResources` gives the items: each entry's `SiteUrl`, hashed as above, and its `SensitivityLabelId`. An entry whose `SiteUrl` is on neither SharePoint host in the config is an item only when it has a label. Copilot Chat lists links it showed, such as a people search on `www.office.com`, as unlabelled `HyperLink` entries, and those aren't items. A `HyperLink` entry for a `Doc.aspx` link has the file's `sourcedoc`, so it gets the file's ref and merges with the file's labelled entry. An entry with no `SiteUrl`, such as an email, which carries only an id, is an item only when it has a label. It then has no `resourceKey`, and its `ref` is keyed over its `Id` with a prefix that keeps it apart from a file's ref. Its label reaches `Decide` whenever the interaction is sent, so a Personal Information email read alongside an ordinary file isn't recorded as allowed. Without a label, it isn't an item. Microsoft's schema table and its own sample records spell keys differently, such as `ListItemUniqueId` and `listItemUniqueId`, or `ID` and `Id`, so the audit reads every key without regard to case. Web search isn't in `AccessedResources` at all: it shows as `BingWebSearch` in `AISystemPlugin`. The record's top-level `SensitivityLabelId` isn't read, since each item carries its own. `AppHost` gives `appClass` through the same table.
- **`Contexts` gives the open document.** Copilot in Word lists the document it's open in only in `Contexts`, as one or more URLs with no label and no item id, and leaves `AccessedResources` empty. The demo tenant showed both a `Doc.aspx` link and a plain path URL for one file, so hashing the URLs would give one file two refs. So the audit resolves each `Contexts` URL on a SharePoint host in the config the way the export resolves a file: the share id gives the drive item with its `sharepointIds` and `webUrl`, and `extractSensitivityLabels` gives its label. The item's ref comes from `listItemUniqueId`, so both URLs give one ref, the same one the export and `AccessedResources` give. Its label is sent as `labelAtCheck`, not `labelAtRead`, because Microsoft's audit never reported it: it's Auro's own lookup when Connect read the audit, which can be up to 7 days after the prompt, as `label_at_check` is for the export. So a row always shows which labels Microsoft reported and which Auro looked up. When a `Contexts` file shares a ref with an `AccessedResources` entry, the one item carries both, as "Every valid batch" says. Its `resourceKey` comes from the site map, matched against the drive item's `webUrl` as the export does, never against a `Contexts` URL. A link such as `/:w:/r/sites/…` doesn't start its path with the site, so matching on the `Contexts` URLs could put one file's two URLs on different sites. A `Contexts` entry on another host is ignored. The URL goes only to Graph's share lookup, inside the audit source, as a file's share id does in the export, and never reaches a log line or the registry (see "Observability"). **The `/shares` check on 12 Nov hit the stop-and-amend:** under `Files.Read.All`, a site file's `Doc.aspx` link answers 403 `accessDenied` three ways (as given, with only `sourcedoc`, and with `Prefer: redeemSharingLinkIfNecessary`), while a plain path and a OneDrive `Doc.aspx` link resolve. Word lists a site file only as `Doc.aspx` links. The drive-item routes that skip `/shares`, `/sites/{host}:/{site path}:/drive/items/{sourcedoc}` and `/drives/{library}/items/{sourcedoc}` for each library the site lists, answered 400 and 404. So, as planned, every Word prompt on a site file is held back. "A site file's `Doc.aspx` link", below, settles the route. Group 9 was built first, holding these prompts back, and group 9b adds the route.
- **An entry Connect can't resolve holds back the whole interaction.** If a `Contexts` file answers 404 or 403, such as a file deleted since, the interaction isn't sent, and the run's log line counts it as `unresolved`. Otherwise the audit could supersede the export's flagged row with a decision that lacks the open document's label, and turn a flag into an allow. When the export listed the open document, its provisional row stands instead, flagged. When it didn't, the prompt leaves no row at all, and the only trace is the `unresolved` count on the run's log line, which "How we'd know within an hour" watches. That's the cost of never turning a flag into an allow: a Word prompt on a file deleted or moved before its audit record arrives, which can take up to 24 hours, isn't recorded. The `/shares` check found exactly that case: a site file's `Doc.aspx` link answers 403, so until group 9b adds the route below, every Word prompt on a site file is held back the same way. A throttled or failing Graph call fails the run with a `microsoft_` code, as any other Microsoft error does, so the cursor stays and the next tick retries.
- A Word record whose `Contexts` and `AccessedResources` are both empty, which the demo tenant also showed, has no item and is `unmapped`, as any prompt that read no file is.
- The cursor is the end of the last window read in full, on `contentCreated`. Never a record's `CreationTime`, which can be earlier than the blob before it.
- A new subscription can take up to 12 hours to produce its first content, so `Audit.General` is started on the demo tenant well before the walkthrough.

**A site file's `Doc.aspx` link (amended 13 November 2026).** This is the route the 12 Nov check sent to an amendment. It covers the audit's `Contexts` lookup and the export's, since both call the same function.

- **Which URLs.** A URL on a configured SharePoint or OneDrive host whose path ends in `/_layouts/15/Doc.aspx`, with a `sourcedoc` that is a GUID. Every other URL goes through `/shares`, as today. A OneDrive `Doc.aspx` link takes the new route too, though `/shares` resolves those today: `/shares` isn't documented for `Files.Read.All`, so it could stop without notice, and the documented route first is the hedge. With the fallback it costs only calls. Thahsan settled this on 13 Nov.
- **The route.** `sourcedoc` is the file's SharePoint item id, and Microsoft documents that Get driveItem takes it: its `item-id` "can also be the unique ID of a SharePoint list item". So Connect tries this before `/shares`:
  1. The site is the URL's path before `/_layouts/15/`, less a sharing link's two leading segments. `GET /sites/{hostname}:/{site path}` gives its id.
  2. `GET /sites/{site id}/drives` lists its document libraries.
  3. `GET /drives/{drive id}/items/{sourcedoc}`, with the same `$select` as today, for each library until one answers 200. A library that answers 400, 403, 404 or 423 is passed over for the next.
  4. `extractSensitivityLabels` on that drive item, as today.

  If the check below shows Graph lists a site's libraries by its path, `GET /sites/{hostname}:/{site path}:/drives`, that one call replaces steps 1 and 2, and it's what the specs' "site lookup" then means.
- **A check on the answer.** The drive item's `sharepointIds.listItemUniqueId` must equal `sourcedoc`. If it doesn't, that library is passed over too, so one that reads the id some other way can't hand back the wrong file's label.
- **It only adds, never takes away.** Anything short of a checked drive item sends the link to `/shares`, exactly as today: a link with no site path, as on a host's root site, a site lookup that answers 400, 403 or 404, a site with no library that holds the item, or one that returns another file. So the new route can resolve a link `/shares` refuses, and can never hold back one `/shares` resolves. A deployment that can't use it, for want of a permission or on a site it's refused, behaves as it does now. What's held back is still decided by `/shares`, as "An entry Connect can't resolve" says. Throttling or a failing call fails the run, on either route.
- **A new permission only if the check shows it's needed.** Microsoft documents `Sites.Read.All` as the least for getting a site by its path, and `Files.Read.All`, which Connect has, for steps 2 to 4. But the 12 Nov check already listed a site's libraries under `Files.Read.All` alone, so the site may be reachable without it. `Sites.Read.All` is an application permission, granted by admin consent, and reads sites and lists as well as files. The check also tries listing the libraries by the site's path, which needs no site id, so no step 1 and no new permission. Only if the site is refused both ways under `Files.Read.All` is `Sites.Read.All` consented, and `deploy/entra/README.md` gains the row. Thahsan agreed on 13 Nov that it's acceptable then: one read permission for one call. Either way Connect holds no write permission.
- **Calls.** A run keeps each site's id and its libraries, so the first `Doc.aspx` link on a site costs two calls more than a later one. It keeps a refused site lookup too, so a site Connect can't look up, as every OneDrive personal site might be, costs one refused call a run, and its later links go straight to `/shares`. Each file then costs one call per library tried, and the label call. A link the new route misses costs those calls and then the `/shares` call as well.
- **Nothing else changes.** No contract, registry or seed change, and no migration. The item's ref, its `resourceKey` from the drive item's `webUrl`, and `labelAtCheck` are as they are for any resolved file.
- **Rollback.** Revert the `-Route` sub PR, and remove the consent for `Sites.Read.All` if it was given. Every `Doc.aspx` link then goes straight to `/shares` again. Rows the new route let through stay, as any recorded interaction does.
- **Checked first, on the demo tenant.** On 12 Nov, under `Files.Read.All` alone, two routes that skip `/shares` were tried, the site addressed by its path with the item under it, and `/drives/{library}/items/{sourcedoc}` for each library the site lists. They answered 400 and 404. Why isn't known: Microsoft documents `Files.Read.All` for the second, so it may be the form of the id, or the service and its docs may differ. So before building, the four steps are run for the applicant file's `Doc.aspx` link and for a OneDrive one, in this order:
  1. as Connect is today, with the id both with and without braces;
  2. still as Connect is today, with `GET /sites/{hostname}:/{site path}:/drives` in place of steps 1 and 2 of the route. The 12 Nov attempt by path answered 400 or 404, not 403, so nothing yet shows Graph refusing a site addressed by its path;
  3. only if the site is refused both ways, again with `Sites.Read.All` consented.

  If step 3 of the route still answers 404 for a file that exists, the route is dropped: Word prompts on site files stay held back for Demo 1, and the route gets its own ticket.
- **The check's result, 14 Nov.** As Connect is today, the route resolved both links, so `Sites.Read.All` isn't consented. The site answered by its path, and its libraries listed both by its id and by its path. The item answered by its `sourcedoc` without braces, with `listItemUniqueId` equal, and with braces answered 400, which explains 12 Nov. `extractSensitivityLabels` gave each file's label. The OneDrive site listed two libraries and the first answered 404, so a 404 from one library is expected. Both links had a sharing prefix and `/shares` resolved them too, so a link `/shares` refuses wasn't in this run.

**Who is who.**

| Actor | Issuer | Subject |
|---|---|---|
| The person | `https://login.microsoftonline.com/{tenant}/v2.0`, the string the console's Entra issuer uses | Their Entra object id. The seed links it to the seeded person, so the console, Connect and the Authorizer meet on one registered principal (ADR-012) |
| Microsoft 365 Copilot | `urn:auro:microsoft:copilot` | `microsoft-365-copilot`. The app, such as Word or chat, goes in `appClass` |

**Content.**
- `mapping.py` builds `ConnectInteraction` from a parsed record that has no text fields.
- Bodies, file names, email subjects and URLs never leave the parsing function. An audit entry's `Name` is a file's name or an email's subject, so it's dropped whatever the entry is.
- No log line carries a record, only counts and ids.
- The export request uses `$select` to leave `body` out if Graph allows it (see "I'm not sure about").

## Data changes

No migration. The registry creates the `connect` principal at start-up when the token's hash is set, as "The service token" says. On rollback it stays, and can be retired.

The Northwind seed gains these, each in `demo/northwind/seed.sql`, and `make db-reset` rebuilds it:

| Row | Value | Rollback |
|---|---|---|
| `registry.principal_identity` | `m365-copilot`'s identity: issuer `urn:auro:microsoft:copilot`, subject `microsoft-365-copilot`, kind `vendor`, source `seeded`. It's a vendor's identity, but the seed declares it, so it isn't `observed` | Remove the row |
| `registry.principal_identity` | An Entra identity for each seeded person named in `auro.seed_microsoft_people`: the person's principal, issuer `https://login.microsoftonline.com/<tenant>/v2.0` from `auro.seed_microsoft_tenant`, the object id as subject, kind `oidc`, source `seeded`. Skipped when either setting is unset | Remove the rows |
| `registry.label_mapping` | One row per label the demo tenant publishes: vendor `microsoft`, the account from `auro.seed_microsoft_tenant`, and each label id and data class from `auro.seed_microsoft_labels`. Skipped when either setting is unset | Remove the rows |
| `registry.resource` | `northwind-m365`, a `system` with no declared data classes, and three `data_source` rows in it, since D-002's loader refuses a data source that belongs to no system:<br>- `policy-library`, with `{internal}`, for the walkthrough's unlabelled file;<br>- `northwind-sharepoint` and `northwind-onedrive`, the catch-alls, with none, so a file's labels decide.<br>All source `seeded`, owned by Jordan Blake. Not tied to any setting, so a laptop without the tenant values has them too | Remove the rows |

`auro.seed_microsoft_labels` is a list of `<label id>=<data class>` pairs, separated by commas. On the demo tenant, Personal Information maps to `pii`, and every other published label maps to `internal` or `public`, so only the applicant file is flagged. An unknown data class fails the seed, through the cast to `vocab.data_class`.

`auro.seed_microsoft_people` is a list of `<person key>=<object id>` pairs in the same form, such as `maya.chen=<object id>`. A key that names no seeded person fails the seed, and so does an object id that already has an identity, since the seed runs once on a fresh database. Without it, every observation from the demo tenant is denied as `unknown_principal`.

The seed reads the three settings with `current_setting(…, true)`, as it reads `auro.seed_issuer`, and treats an empty one as unset. How they're set depends on where the seed runs, so no tenant value or object id is in the repo:

| Where | How |
|---|---|
| Laptop | `scripts/db-reset.sh` drops and recreates the database, which would lose any `ALTER DATABASE … SET`, and then runs the seed itself. So it reads `AURO_SEED_MICROSOFT_TENANT`, `AURO_SEED_MICROSOFT_LABELS` and `AURO_SEED_MICROSOFT_PEOPLE` from `.env`, optional, the way it reads the login passwords, and puts a session `SET` for each before the seed, with psql's `\getenv` and `:'name'` quoting so no value is on the command line or printed. `deploy/.env.example` lists them, commented out |
| DAE | `docs/DEPLOYMENT.md` step 10 seeds a fresh database in `psql` after a session `SET auro.seed_issuer`. It gains the three `SET`s beside it. DAE's database is already seeded, and the seed can't run twice, so nothing is added to it now: DAE can't decide Connect's interactions until D-001 runs the Authorizer there, and while DAE is disposable it's rebuilt and reseeded by the documented drop-and-reseed |
| Locked tests | `ALTER DATABASE … SET` before seeding, as AURO-67's and AURO-71's tests set `auro.seed_issuer` |

So `make db-reset` without the three values seeds no Microsoft identity or mapping, as today. There's no backfill: Connect writes only what it reads from now on.

## Test strategy

**Locked tests** (`/tests-from-plan`, written from `specs/`, in Go under `tests/acceptance/auro-76-copilot-activity/`):
- They build the registry binary and run it against their own database.
- A fake Authorizer serves `Decide` over gRPC, records every request, and answers from a script.
- **The fake checks what the real Authorizer's database would.** Before it answers, it opens its own connection to the test database and looks up the request's `interaction_id` in `connect.interaction` and, when the request has `on_behalf_of`, that identity in `registry.principal_identity`, with a short statement timeout. If either isn't committed, it answers `FAILED_PRECONDITION`, so a registry that calls `Decide` inside its own open transaction fails the suite, not the walkthrough.
- They cover:
  - the token rules;
  - opening and closing runs, and the cursor;
  - the label catalogue, retirement, and an empty catalogue refused;
  - every row in the interactions tables above, and rerunning each;
  - an export arriving after its audit;
  - two candidates for rule 3, and a tie;
  - a batch refused before anything is written;
  - the `Decide` request's fields;
  - the 503 path;
  - reruns.
- They can't show what the real Authorizer decides, such as `unknown_principal` for a person the seed doesn't link. The walkthrough covers that.

**Implementer's tests:**
- Go table tests for the matching rules, and sqlc queries against `dbtest`.
- Python unit tests with fictional Northwind fixtures shaped like Graph and Management API responses, served through `httpx.MockTransport`. One test captures every log record and checks that no fixture's body text, file name, email subject or URL appears, nor any URL's Graph share id, which is the URL in base64url. It runs over the normal path and over a `Contexts` lookup that Graph answers with 404 and with 429, where error handling is likeliest to log a request. Others cover the `appClass` table, de-duplicating and capping items, sending the longest matched site first, a labelled email kept as an item, audit keys in either spelling, a shared ref keeping its label, `Doc.aspx` links, an empty label id, one file giving one ref from both sources, entries with no URL, matching sites on whole segments, a OneDrive file reaching its catch-all with its label, dropping an interaction with no mapped item, the keyed refs, the export's first-run reach with both bounds, unlabelled links on other hosts left out, a `Contexts` file's two URLs resolving to one item sent with `labelAtCheck`, a file in both `AccessedResources` and `Contexts` giving one item with both labels, a `Contexts` link whose path doesn't start with its site taking its `resourceKey` from the drive item's `webUrl`, and an unresolved `Contexts` file holding back its interaction.

**A human walkthrough on the demo tenant,** on a laptop once D-001 and D-002 land. It's AURO-124's since the amendment of 15 Nov, and a rehearsal ran on the test tenant that day. The audit can't reach back past 7 days, so the interactions are made fresh on the day, not taken from 6 Nov.
1. **At least 12 hours before,** on the demo tenant:
   - Connect's certificate is on its Entra app.
   - A `NorthwindPolicyLibrary` SharePoint site holds an unlabelled fictional file, and Connect's config maps the site to `policy-library`, with the two catch-alls after it.
   - Maya's OneDrive holds a fictional copy of the applicant file, labelled Personal Information, for the catch-all.
   - **The Word check, done on 10 Nov.** Copilot in Word listed the open applicant file only in `Contexts`, with no label, and once with `Contexts` empty too. Copilot Chat, on 11 Nov, listed it in `AccessedResources` with its label. The audit source reads `Contexts` because of it.
   - **The `/shares` check, done on 12 Nov.** Under Connect's certificate and `Files.Read.All`, a site file's `Doc.aspx` link answered 403 `accessDenied`, and so did the variants tried. Its plain path and a OneDrive `Doc.aspx` link resolved. That's the stop-and-amend, and "A site file's `Doc.aspx` link" settles the route, which group 9b builds.
   - The `Audit.General` subscription is started, so it's producing content by the day. Connect starts it only inside an audit run, which needs the registry up, so it's started by hand with one `subscriptions/start` call to the Management Activity API under Connect's certificate, or by running the stack once early. `python/connect/README.md` gives the call.
2. Put the three `AURO_SEED_MICROSOFT_*` values in `.env` and run `make db-reset`. Amended 16 November 2026: there's no pack to apply. The seed loads Northwind's rules since AURO-19, so `make db-reset` gives the Authorizer its ruleset; with none loaded it answers `unavailable` to every request (AURO-89). Then run the registry, a local Authorizer and Connect.
3. As Maya, in Microsoft 365 Copilot Chat, ask about `NW-2026-0042 Applicant intake.docx` in the applicant files site, labelled Personal Information, naming the file rather than opening it in Word. That puts it in the audit's `AccessedResources` with its label (see "Risks"). No row arrives until the audit has its record, as "Copilot Chat's files" says. Then it arrives as an `unmatched` row, flagged with the reason naming `no-pii-reads-by-vendor-agents`, not `unknown_principal` or `unknown_label`. Steps 4 and 5 use Copilot Chat the same way, and their rows arrive with the audit too.
4. As Maya, ask Copilot about the labelled copy in her OneDrive. It arrives with resource `northwind-onedrive`, flagged with the reason naming `no-pii-reads-by-vendor-agents`. If it's allowed instead, D-002's rule isn't reading the request's data classes, and that goes to D-002.
5. As Maya, ask Copilot about an unlabelled fictional file in the policy library site. It arrives as an allowed row. That needs D-002's Northwind pack to permit a vendor agent's read for a registered person when the request's data classes hold no `pii`, written on data classes rather than resource keys (ADR-009); if it doesn't, the row is denied by default, and that goes to D-002.
6. At least 5 minutes after step 5, so no Chat record takes this row (see "Copilot Chat's files"). Rule 3's window is 2 minutes, and the two times come from different records, the audit's `CreationTime` and the export's `createdDateTime`, so the gap leaves room for them to differ. Then, as Maya, open the labelled copy of the applicant file in her OneDrive in Word, and ask Copilot about it. A OneDrive `Doc.aspx` link resolves under `Files.Read.All`, where the site copy's answers 403 (see "The audit source"), so the site copy waits for group 9b's route, and is tried the same way if 9b has landed by then. It arrives as a provisional row, flagged by the same rule, from the export's `contexts`.
7. When the audit has the four records, the three Chat rows of steps 3 to 5 appear, each with the audit's decision as its only one, and the Word row is confirmed with a superseding row. The Word one carries the OneDrive copy's label, looked up through `Contexts`. Plan the wait on what 14 Nov showed, not on Microsoft's 60 to 90 minutes: Word's records came about 100 minutes after the prompts, and Chat's are known only as under 12 hours. So Chat rows missing at 90 minutes aren't a failure. Note when each record arrives, which measures Chat's lag for the demo script.
8. The result, including whether the join was by ids, whether each file's export and audit items merged into one, and whether the export listed Word's open document, goes in `deviations.md` and in `docs/data-model.md`'s open points.

## Non-functional requirements

| Area | Requirement |
|---|---|
| Performance | A batch of 100 interactions completes within 5 s against the fake Authorizer on a laptop. Connect honours Microsoft's `Retry-After` and backs off on 429 and 503 |
| Security | The token is hashed at rest and compared in constant time. The token works only on Connect's operations. Connect's Entra app has read permissions only (`deploy/entra/README.md`), with a certificate or workload identity, never a secret. `AURO_API_URL` must be `https://` except on loopback |
| Privacy | ADR-022: no prompt, response, file name, email subject, file URL or file text in the registry, the decision log or any log. Item refs are keyed hashes, so a ref can't confirm a guessed URL without `ref_key`. Entra object ids are stored as identities, as `docs/data-model.md` allows, and reach the seed only through a database setting |
| Accessibility | N/A, no UI |

## Rollout and rollback

- **Off until configured.** Connect does nothing without its config file. The registry's Connect operations answer 401 without `AURO_CONNECT_TOKEN_SHA256`. No flag is needed.
- **Rollback** is reverting the change and stopping Connect. Rows already written stay:
  - observed principals and labels are retired, never deleted;
  - interactions stay;
  - decision rows can't be removed (ADR-021).

  On the demo that's acceptable, and every row is fictional or the tenant's own.

### Where it runs

`deploy/compose/compose.yaml` runs no registry or Connect: AURO-5 keeps `127.0.0.1:8080` free so the registry runs by hand. So this change touches it not at all.

| Where | Registry | Connect |
|---|---|---|
| Laptop | `go run ./cmd/registry`, with the two new values, as `cmd/registry/README.md` says | `uv --directory python run --package auro-connect auro-connect` with `PORT=8001`, `AURO_API_URL=http://127.0.0.1:8080`, the token and `CONNECT_CONFIG`, as `python/connect/README.md` will say. The certificate stays outside the repo |
| DAE | `deploy/compose/coolify.yaml` gains `AURO_CONNECT_TOKEN_SHA256` and `AURO_AUTHORIZER_ADDR` | `coolify.yaml` gains Connect's env, and mounts its config file and certificate read-only. `coolify.env.example` names each value without one. `AURO_API_URL` is `${AURO_PUBLIC_URL}`, the registry's public `https://` address through Coolify's proxy, since inside the Compose network the registry is plain HTTP, which Connect refuses off loopback |

`deploy/.env.example` lists the laptop values, commented out, since Compose doesn't read them. `coolify.yaml` says the Authorizer is pushed but not run on DAE. Until D-001 runs it there, DAE answers 503 to every interactions batch, so the walkthrough runs on a laptop.

## Observability

- Connect logs one `connect.run` line per run. It holds the source kind, run id, outcome code, records read and sent, items dropped over the cap, ref conflicts, interactions left out as `unmapped` or `unresolved`, and duration. Nothing else.
- Request URLs stay out of Connect's log. httpx, which `msgraph-sdk` uses, logs every request's URL at INFO and quotes it in its status errors, and a Graph share id is the file's URL in base64url. So Connect sets the `httpx` logger to WARNING, and logs a Graph or Management API error by its status and error code, never its message.
- The registry's `api.request` lines carry the `connect` principal.
- `connect.sync_run` is the history of every run, with its cursor before and after.
- A 503 from the interactions operation logs the Authorizer's status code, never the request.

**How we'd know within an hour.** The failure this design picks on purpose is a stopped source: a `rejected_batch` repeats every tick and the cursor stays. Two places show it, and `python/connect/README.md` gives both:
- Connect's log, filtered on `event=connect.run` with an outcome other than `ok`, or with `unresolved` or `users_skipped` above zero. A failing run shows on its first failed tick, within the slowest schedule of 60 minutes. An unresolved file should be rare, so any count is worth a look: it can be a Word prompt with no row.
- This query, which also catches a source that has stopped running, or a Connect that has stopped altogether and logs nothing. It lists each source whose last success is older than its window, or that has never succeeded, with its latest error. The windows come from the example config's schedules: 2 hours for the labels source, twice its 60 minutes, so it isn't listed near the end of every hour, and 30 minutes for the export and the audit, twice the audit's 15, so a stopped Connect shows within the hour. A deployment that changes the schedules changes the windows to match:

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

Nothing alerts on it yet. That waits for `internal/jobs` and the alerting it brings.

## Risks

- **A row lock held across a network call.** The second transaction holds one or two interaction rows across `Decide`, for at most the 2 s deadline. Only the other Connect source can wait on it, and the Authorizer's foreign-key check doesn't, so it's cheap. Locking in id order keeps the export and the audit from deadlocking.
- **A decision written twice.** If the registry dies between `Decide` answering and the decision id being stored, the rerun decides again. The log then holds two observations for one interaction. That's rare and visible, and acceptable for the demo. A fix needs `Decide` to take an idempotency key, which is AURO-89's contract.
- **A new API shape.** ADR-030 has no rule for batch writes. This plan uses `PUT` on a run's sub-collection, answering 200 with a result per item. The plan's reviewer decides whether ADR-030 gains the rule.
- **A new auth surface.** The bearer path is the first non-session way into `/api/`. It's kept narrow: one token, one principal, five operations.
- **Every file read is recorded.** With the catch-alls, each Copilot prompt that read a SharePoint or OneDrive file becomes a row and a `Decide` call. On the demo tenant that's a handful. In a client's tenant it's every such prompt, which batches of 100 handle, but it grows the decision log. Volume is a question for after the demo.
- **Microsoft's APIs are young.** The Copilot interaction export and the `CopilotInteraction` audit schema have changed shape before. Pinning the SDKs and the fixtures catches a change at test time, not on demo day.
- **`extractSensitivityLabels` is a POST** that refreshes SharePoint's metadata, under a read permission. It's what Microsoft documents for `Files.Read.All`, but it should be watched on the tenant.
- **Copilot inside an open document.** On the demo tenant, Copilot in Word lists the open document only in `Contexts`, with no label, as Microsoft's example does. The audit now resolves those URLs and looks up the label (see "The audit source"), at the cost of two Graph calls per `Contexts` URL in each audit run, so four for a file Word lists twice, as the demo tenant's did. On the demo tenant that's a handful. In a client's tenant it's two to four per Word, Excel or PowerPoint prompt, which Graph's throttling limits may slow. A cache for each run, and skipping the label call for a ref already resolved, would cut that, and is for after the demo with the volume question. A Word record with `Contexts` empty as well still has no item, so its export row stays `provisional`. It keeps the export's decision, flagged if the export saw the label, and is never confirmed.
- **`/shares` under `Files.Read.All` is outside what Microsoft documents.** Its least application permission is `Files.ReadWrite.All`, so the forms that resolve today, plain paths and OneDrive links, could stop without notice, for the export as well as the audit. The amendment of 13 Nov tries Get driveItem first for a `Doc.aspx` link, which is documented for `Files.Read.All`. `/shares` is still behind it, and still the only route for plain paths and sharing links, so the risk stays.
- **`Sites.Read.All`, if it's needed, is broad.** It lets Connect read every site and list in the tenant, where `Files.Read.All` already lets it read every file. Connect would use it for one call, a site's id by its path. A narrower permission wasn't looked into: the catch-alls mean Connect reads files on any site, so anything scoped to named sites would need them all named. Medium: a client's security team will ask, and the answer is the one call.
- **Audit lag.** Microsoft says up to 24 hours for some records, not 90 minutes. The demo script needs slack, or a confirmed row recorded beforehand.

## Decisions

1. **Connect runs its own loop** (ADR-027's demo shortcut) and reaches the registry with a service token. The alternative, the registry pulling from Connect, departs from the scene 1 flow and puts the schedule in Go.
2. **A source is created on first use** by `POST /connect-runs`, keyed by vendor, kind and account. The schedule lives in Connect's config, so no seed or apply step creates sources.
3. **The site-to-resource map lives in Connect's config,** not on `registry.resource`. `docs/data-model.md` keeps vendor ids out of core tables, and a site URL is one.
4. **Connect's operations ship in this change,** not on `develop` first, as the proposal explains. The plan's reviewer agreed on 9 Nov.
5. **An interaction that read no mapped resource isn't sent,** as "`Decide`" explains. The alternative, sending it and expecting it flagged as `unknown_resource`, would flag most Copilot use for a reason that isn't true.
6. **Refs are keyed hashes,** from the first row written, because changing them later breaks the match with older rows.
7. **The audit looks up a `Contexts` file's label itself,** rather than the registry borrowing the export's `label_at_check`. Borrowing works only when the audit joins the export's row by ids or by person and time, and the join is unverified. When it doesn't join, the audit's decision would lack the label. The lookup also gives the file one ref from both of its URLs. Whether it needs a new permission is open until the route for a site file's `Doc.aspx` link is settled: the export's `extractSensitivityLabels` already runs under `Files.Read.All`, but the `/shares` lookup for that link doesn't. It needs no change to the contract's shape: `labelAtCheck`'s description widens to cover an audit item, and the registry's `Decide` table reads it for audit runs too.
8. **Retiring Connect is checked inside its operations' transactions,** not at the bearer gate, so the gate never reads the database. The cost is one indexed read per operation, in a transaction that's open anyway.

9. **A `Doc.aspx` link is resolved by its `sourcedoc`,** through Get driveItem, before `/shares`. `/shares` isn't documented for a read-only application permission at all, and it refuses a site file's link. Get driveItem is documented for `Files.Read.All` and takes the id the link already carries. The cost may be `Sites.Read.All`, to turn the site's path into its id, if the check shows that call needs it. A link it doesn't resolve still goes to `/shares`, so nothing that resolves today stops. The alternatives were `Files.ReadWrite.All` for `/shares`, a write permission this plan rules out, and Microsoft Search by the item's id, which for an application needs the tenant's region on every request, a new setting, and returns search hits where this needs one exact item.

## Stop and amend, specific to this plan

- `Decide`, as it lands on `develop`, differs from AURO-89's plan in a field this design uses.
- The export can't be read without holding message bodies in Connect's memory in a way the SDK logs or caches.
- The export and the audit can't be joined on thread and message ids, and the join needs another key.
- Connect needs any write permission in Microsoft, or any permission not in `deploy/entra/README.md`.
- Graph can't resolve a `Contexts` URL to a drive item under `Files.Read.All`, or resolving it needs another permission. Hit on 12 Nov for a site file's `Doc.aspx` link (see "The audit source"). The amendment of 13 Nov settles it with Get driveItem, and with `Sites.Read.All`, a read permission, only if the demo-tenant check shows the site lookup needs it.
- Any migration turns out to be needed.

## I'm not sure about

Piyal's, from 6 Nov:
- **The export-to-audit join.** A rehearsal on the test tenant, on 15 Nov, joined all 8 rows by ids (`deviations.md`). The demo tenant's walkthrough, AURO-124's, is still to show it. Before that: Microsoft doesn't promise that the export's session and message ids match the audit's `ThreadId` and `Messages[].Id`. It's unverified until the demo tenant shows it, and the `user_time` fallback is a guess at the window.
- **Naming Copilot and the site.** Is `urn:auro:microsoft:copilot` with one subject right for `m365-copilot`, or should each app (Word, chat) be its own vendor agent? Is mapping the SharePoint site to `applicant-files` in Connect's config right, rather than somewhere apply controls?
- **The Authorizer isn't ready.** `Decide` is still a plan (AURO-89), and its server and evaluator are D-001 and D-002. Connect can be built and tested against the fake, but the end-to-end demo run waits for them, and the freeze is Thu 26 Nov.
- **Copilot use that read no file.** With the catch-alls, every SharePoint or OneDrive file is recorded, so what's left out is a prompt that read no file, or only an email or a web search. Leaving it out keeps scene 1 readable, but Auro then has no record that it happened. Recording it needs a decision AURO-89 doesn't give yet, an observation with no resource that isn't a deny. Thahsan agreed on 9 Nov to leave it out for the demo.
- **A prompt whose only labelled read is an email.** It has no item with a `resourceKey`, so it's dropped and leaves no record, even when the email is labelled Personal Information. Thahsan agreed on 9 Nov to leave it out for the demo. Recording it, with a mail data source that declares no classes like the catch-alls, is F1 from his review, to be raised as its own Plane ticket.
- **Does the export list Word's open document?** Settled on 13 Nov: it does, in `contexts`. Before that: The audit check showed only the audit side. If the export doesn't list it, a Word prompt has no provisional row, and the audit's row is its only decision, about 60 to 90 minutes later. If the audit can't resolve the file either, the prompt leaves no row at all, only an `unresolved` count (see "The audit source").
- **Which URL form the export gives for a site file.** Settled on 13 Nov: none, for a Copilot Chat prompt (see "Copilot Chat's files"). Before that: Walkthrough step 3's flagged row depends on the export resolving the applicant file on its site. If the export gives a `Doc.aspx` link, its lookup answers 403 as the audit's does, and the same route covers both. It's checked on the demo tenant before group 8 is built.
- **The label a `Contexts` file carries.** It's Auro's lookup when Connect read the audit, not Microsoft's report of when Copilot read the file, which is why it's sent as `labelAtCheck`. A label changed in between gives the newer one. The export's `label_at_check` has the same gap, and the demo labels nothing in between.
- **A prompt that read two named sites.** `Decide` takes one resource, so such a prompt is decided on the one sent first. Both files' labels still reach `Decide`, but the second site's declared data classes don't.
- **Prompt text in the export.** The interaction export returns message bodies. It's untested whether `$select` can leave them out. If it can't, Connect holds them in memory for the length of one page, and the drop has to be proved by tests.
- **A flagged Chat prompt shows an hour or more late.** With no provisional row, a Chat prompt on a Personal Information file is invisible to Auro until its audit record arrives. The 14 Nov read saw Word's records about 100 minutes after the prompts, and Chat's only as under 12 hours. Thahsan accepted that for Demo 1 on 13 Nov. The demo script should allow for the wait.
- **Should rule 3 match across apps?** Decided by Thahsan on 14 Nov: rule 3 stays as it is for Demo 1, and a gap in the walkthrough is enough. It gets its own Plane ticket before the pilot, since a flag that turns into an allow is what the evidence pack mustn't hide, and moving between Word and Chat within 2 minutes isn't unusual. Before that: A Chat audit record can now take a Word prompt's provisional row when the two are within 2 minutes, and its allow can supersede the Word row's flag (see "Copilot Chat's files"). Limiting rule 3 to rows with the same `appClass`, or to none when the audit's app is one whose export never lists files, would stop it. That changes the registry, and adds a column if it matches on the provisional row's `appClass`, and a locked scenario. `connect.interaction` holds no `appClass` today, so matching on the same one needs a migration, where a guard on the incoming audit's own `appClass` needs none, since the batch carries it. The existing locked scenarios send no `appClass`, so a guard that applies only when it's present leaves them passing. It isn't in this amendment.
- **Is `Office` always Copilot Chat?** The demo tenant gave it for three Chat prompts. Another Microsoft 365 surface may report the same `AppHost`, and its rows would then show as `chat`.
- **Why the 12 Nov attempt at this route failed.** Settled on 14 Nov: the id in braces answers 400 (see "The check's result"). Before that: The item lookup in each library answered 400 or 404 under `Files.Read.All`, though Microsoft documents that permission for it. The tenant check tries the id's form first, then the permission. If neither helps, the docs and the service disagree, and the route is dropped as "A site file's `Doc.aspx` link" says.
- **Files the new route can't find.** A file in a library Graph hides by default, since Microsoft's "List drives" leaves out system libraries unless asked for, and a file on a host's root site. Both fall back to `/shares`.
