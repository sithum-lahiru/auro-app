# Design: AURO-28 the approvals service

## Context

What's on `develop` on 14 Nov:

- **AURO-67's tables:** `approvals.approval`, `approver`, `token` and `notification`. Only `auro_registry` writes them. `auro_authorizer` reads `approval` and `token`, and sets `used_at` and `used_by_decision_id` on a token, which a trigger then freezes.
- **AURO-18's interface:** `internal/authorizer` declares `Approvals` (`Open`, `Check`, `Consume`) and answers a gate or a token `unavailable` while it's nil.
- **AURO-19's annotations:** a pending answer carries its gate's `@approvers` group key and `@expires` duration. Northwind's gate, `case-writes-need-approval`, names `finance-leads` and `1d`. Jordan Blake is the group's seeded member.

AURO-64's feature branch adds `internal/approvals`' reader (`Summary`, `List`, `Get`), `ApprovalSummary` and the `Approvals` interface in `console.tsp`, and `roles.go`. This change builds on all four and changes none of them.

Thahsan decided four things on 14 Nov, and ADR-032 records them:

1. The Authorizer opens the approval and its pool in the pending decision's transaction.
2. A retry names its approval in `x-auro-approval-token`. With no header, it uses the only approved, unused approval that matches its actor, person, action and resource.
3. The approval doesn't cover the arguments. That risk is accepted for Demo 1: the way in records a keyed fingerprint of them, and enforcing a match comes later.
4. This change is the registry's side, and AURO-30 is the Authorizer's.

```
Authorizer (AURO-30)                    registry (this change)                     Teams bot (AURO-29)

Decide → pending
  one transaction:
    approvals.Open: approval + pool
    the pending decision row
                                        every 3 s, on one replica:
                                          expire what's due
                                          a notification per new approver ──────► POST /api/notify
                                                                                    card to Jordan
                                                                                    Jordan presses Approve
                                        POST /api/v1/approval-notifications/ ◄─── the identity it verified
                                             {id}/approve   (internal listener)
                                          approval → approved
                                          one token row, 15 minutes
                                        or the console: POST /api/v1/approvals/{id}/approve

Retry, with the approval id or without a header
  Check, then Consume in the allow row's transaction
```

## Interfaces

### The API

On top of AURO-64's `console.tsp`, whose `Approvals` interface gains two operations:

```diff
 @route("approvals")
 @tag("Approvals")
 interface Approvals {
-  /** Newest first, by requestedAt then id. Approve and deny belong to T-004. */
+  /** Newest first, by requestedAt then id. */
   @get list(
     ...PageParams,
     @query status?: ApprovalStatus = ApprovalStatus.pending,
   ): ApprovalSummaryPage | ProblemResponse;
+
+  /**
+   * Approves a pending approval, and issues the token its retry uses. Needs the
+   * admin or approver role, and the caller in the approval's pool: 403
+   * not-an-approver otherwise. 409 already-decided or expired.
+   */
+  @route("{id}/approve")
+  @post
+  approve(@path id: uuid, @body body: ApprovalDecision): ApprovalSummary | ProblemResponse;
+
+  /** Denies a pending approval. The same rules as approve, and no token. */
+  @route("{id}/deny")
+  @post
+  deny(@path id: uuid, @body body: ApprovalDecision): ApprovalSummary | ProblemResponse;
 }
```

A new `api/typespec/approvals.tsp`, imported from `main.tsp`:

```tsp
import "@typespec/http";
import "./common.tsp";
import "./http.tsp";
import "./vocab.tsp";
import "./console.tsp";

using Http;
using AuroHttp;

namespace Auro;

/** What an approver may add when deciding in the console. */
model ApprovalDecision {
  /** The approver's own words, kept on the approval. Never sent to the agent or logged. */
  @maxLength(500)
  note?: string;
}

/** An identity as its issuer names it (ADR-012): the issuer URL, and the value of its subject claim. */
model IdentityRef {
  @maxLength(512)
  issuer: string;

  @maxLength(256)
  subject: string;
}

/**
 * The bot's answer to one card: who answered, as the bot verified them, and
 * the channel's own references to that answer, which its audit can resolve
 * (ADR-025, as ADR-032 amends it).
 */
model CardResponse {
  approver: IdentityRef;

  /** The channel's id for the answer it verified, such as the Teams invoke activity's id. */
  @minLength(1)
  @maxLength(256)
  answerRef: string;

  /** The channel's id for the conversation the card was in. */
  @minLength(1)
  @maxLength(256)
  conversationRef: string;

  @maxLength(500)
  note?: string;
}

/**
 * What the registry sends the bot, once for each approver. Metadata only
 * (ADR-022): names, keys and the rule's line, never a tool's arguments.
 */
model ApprovalCard {
  notificationId: uuid;
  approvalId: uuid;

  /** Every identity the approver holds. The bot uses the one its channel reaches. */
  recipient: IdentityRef[];

  actor: PrincipalRef;
  onBehalfOf?: PrincipalRef;
  action: Action;
  resource?: ResourceRef;
  rule?: RuleRef;

  /** The pending decision's reason: one plain sentence that names the rule. */
  reason: string;

  requestedAt: utcDateTime;
  expiresAt: utcDateTime;

  /** The console's inbox, which is the fallback when the channel fails (ADR-024). */
  inboxUrl: url;
}

/** The bot's reply when it is sent a card. */
model CardDelivery {
  /** False when the channel can't reach the approver, as when they hold no identity it knows. */
  delivered: boolean;

  /** The channel's ids for the card, such as the conversation and the activity. Never content. */
  refs: Record<string>;
}

/** The Teams bot's answers. Its token only, on the internal listener only. */
@route("approval-notifications")
@tag("ApprovalNotifications")
interface ApprovalNotifications {
  /**
   * Approves the approval this card was sent for, as the approver it was sent
   * to. 403 not-an-approver when the identity isn't theirs. 409 already-decided
   * or expired.
   */
  @route("{id}/approve")
  @post
  approve(@path id: uuid, @body body: CardResponse): ApprovalSummary | ProblemResponse;

  /** Denies, with the same rules. */
  @route("{id}/deny")
  @post
  deny(@path id: uuid, @body body: CardResponse): ApprovalSummary | ProblemResponse;
}
```

`ApprovalCard` and `CardDelivery` belong to no Auro operation. They are in the Auro namespace because `datamodel-codegen` builds `auro_models` from the OpenAPI document, and the bot needs them as Pydantic models. Task 1.3 checks that both reach `components.schemas`.

What each status means, in the order the checks run. The first check that fails answers:

| Order | Status | `type` | When |
|---|---|---|---|
| 1 | 401 | `no-session` | No session on a console operation, or any bearer token there. No token, or a wrong one, on a bot operation |
| 2 | 400 | `invalid-request` | A malformed id, a `note` over 500 characters, or an `answerRef` or `conversationRef` that's empty or over 256 characters |
| 3 | 403 | `no-role` | Console only: a session with neither `admin` nor `approver` |
| 4 | 404 | `not-found` | No such approval or notification. Any path under `/api/v1/approval-notifications/` on the public listener, which answers before step 1 |
| 5 | 403 | `not-an-approver` | The caller isn't an active person in the pool. On a bot operation: the identity matches no principal, or not the one the card was sent to |
| 6 | 409 | `already-decided` | The approval is `approved`, `denied` or `cancelled` |
| 7 | 409 | `expired` | The approval is `expired`, or still `pending` but past `expires_at` |
| | 200 | | Decided. The body is the approval after the change |

Steps 1 to 3 are middleware (`requireSession` or the bot's gate, then `validate`, then the role table), and steps 4 to 7 are `Decide`'s order. Step 2 relies on `validate` checking request bodies, which AURO-76 adds. On `develop` today it skips them (`ExcludeRequestBody: true`), so group 4 waits for that change. An `admin` outside the pool is refused, because the pool is who the rule says decides.

### The bot's endpoint

The registry calls the bot. The bot doesn't call back for the card.

```
POST {AURO_TEAMS_BOT_URL}/api/notify
Authorization: Bearer {AURO_TEAMS_BOT_NOTIFY_TOKEN}
Content-Type: application/json

ApprovalCard  →  200 CardDelivery
```

Any other status, or no answer within 10 seconds, is a failed send, which the registry retries. The bot checks the token's SHA-256 in constant time, as the registry checks Connect's. It answers a repeated `notificationId` with its first answer, because the registry can send twice if it stops between the bot's 200 and recording it.

### `internal/approvals`

These are added beside AURO-64's reader:

```go
// Opening is one approval as the Authorizer opens it. The caller mints ID as a
// UUIDv7, and resolves every id in its own transaction first.
type Opening struct {
	ID                uuid.UUID
	PendingDecisionID uuid.UUID
	RequestedAt       time.Time
	Approvers         string        // the gate's @approvers group key
	Expires           time.Duration // the gate's @expires
	ActorID           uuid.UUID
	OnBehalfOfID      *uuid.UUID
	Action            string
	ResourceID        *uuid.UUID
	RuleID, PolicyID  uuid.UUID
	ApplyID           uuid.UUID
	Reason            string // the decision's reason, kept in context for the card
}

// ErrNoApprovers is a group with nobody left to decide: no active person, or
// only the actor and the person acted for. Open writes nothing.
var ErrNoApprovers = errors.New("approvals: nobody can decide this approval")

// Open writes the approval and its pool in tx, the pending decision's
// transaction (ADR-032), as auro_authorizer. The pool is every active person in
// the group, less the actor and the person acted for.
func Open(ctx context.Context, tx pgx.Tx, o Opening) error

// RetryWindow is how long an approved call has to retry (ADR-032).
const RetryWindow = 15 * time.Minute

// TokenHash is what approvals.token.token_hash holds: the SHA-256 of the
// approval id in its canonical text, which is what a retry presents.
func TokenHash(approval uuid.UUID) []byte

var (
	ErrNotAnApprover  = errors.New("approvals: not in the pool")
	ErrAlreadyDecided = errors.New("approvals: already decided")
	ErrExpired        = errors.New("approvals: expired")
)

// Service decides, expires and notifies, as auro_registry.
type Service struct{ /* pool, now */ }

// NewService takes the clock that every recorded time, every expiry and
// retry-window check, and the notifier's backoff are read from. nil means
// time.Now.
func NewService(pool *pgxpool.Pool, now func() time.Time) *Service

// Decision is one approve or deny.
type Decision struct {
	ApprovalID uuid.UUID
	Approve    bool
	By         uuid.UUID // the principal deciding
	Note       string
	// Set when the answer came through a channel: the card it answers, and
	// the facts the channel signed. By must be that card's approver.
	Notification *uuid.UUID
	Response     *ChannelResponse
}

type ChannelResponse struct {
	AnswerRef, ConversationRef string
}

// Decide approves or denies, and on approve issues the token, in one
// transaction. ErrNotFound, ErrNotAnApprover, ErrAlreadyDecided or ErrExpired.
func (s *Service) Decide(ctx context.Context, d Decision) (Summary, error)

// ApproverFor resolves the principal behind an identity a channel verified,
// and the approval its card belongs to. ErrNotFound for an unknown card.
// ErrNotAnApprover for an identity no principal holds, or not the card's approver.
func (s *Service) ApproverFor(ctx context.Context, notification uuid.UUID, issuer, subject string) (approver, approval uuid.UUID, err error)

// Expire sets every pending approval past its expiry to expired, and returns
// how many it changed.
func (s *Service) Expire(ctx context.Context) (int, error)

// Card is one notification to send. Claim fills every field but the inbox
// link, because Service has no public URL. The Notifier sets that from
// PublicURL before Send.
type Card struct { /* ApprovalCard's fields, as plain Go values */ }

// Claim adds a notification row on channel for every approver of a pending,
// unexpired approval who has none there, then returns every row on channel
// not yet sent whose approval is still pending and unexpired. channel is
// never empty.
func (s *Service) Claim(ctx context.Context, channel string) ([]Card, error)

// Sent records a card the channel accepted, delivered or not.
func (s *Service) Sent(ctx context.Context, notification uuid.UUID, delivered bool, refs map[string]string) error

// Sender delivers one card on its channel. internal/teamsbot fills it, and
// tests fake it. Declared here, by its consumer (ADR-028).
type Sender interface {
	Channel() string
	Send(ctx context.Context, c Card) (delivered bool, refs map[string]string, err error)
}

// Notifier expires approvals and sends cards, on one replica at a time.
type Notifier struct {
	Service *Service
	Pool    *pgxpool.Pool // for the lock's own connection
	Sender  Sender        // nil: expire only, no notification rows
	Every   time.Duration // 3 s in the registry
	Logger  *slog.Logger
	// PublicURL is the console's origin, AURO_PUBLIC_URL, such as
	// https://auro.example.org. Each card's inboxUrl is PublicURL + "/approvals".
	// Empty is allowed, and cards then carry "/approvals". Neither Once nor
	// Run checks it. The registry always sets it, because its config won't
	// start without AURO_PUBLIC_URL.
	PublicURL string
}

// Run ticks every n.Every until ctx ends. A replica ticks only while it holds
// the session-level advisory lock on a connection of its own. It takes the lock
// on its first tick that can, keeps it for as long as it runs, checks the
// connection before each tick, and gives it up when the connection fails.
// A tick recovers from a panic and logs it.
func (n *Notifier) Run(ctx context.Context) error

// Once takes the lock if it can, then runs one tick: Expire, then, with a
// Sender, Claim and each card due a send, in turn. It reports whether this
// Notifier held the lock. Tests drive the notifier through it.
func (n *Notifier) Once(ctx context.Context) (held bool, err error)

// LastTick is when the last tick attempt finished, whether it held the lock,
// failed or succeeded.
func (n *Notifier) LastTick() time.Time

// Watch runs until ctx ends, apart from Run, so it outlives a hung tick.
// Each minute that LastTick is over 60 seconds old, it logs one
// approvals.notifier_stalled line.
func (n *Notifier) Watch(ctx context.Context)
```

### `internal/teamsbot`

The bot's client, and the only new package. It's a client of our own service, as `internal/azurevm` is of the VM's metadata service, so it gets the same named `net/http` exception in `.golangci.yml`.

```go
// Client sends cards to the Teams bot's /api/notify (design.md, "The bot's
// endpoint"). It fills approvals.Sender.
type Client struct{ /* base URL, token, http.Client with a 10 s timeout */ }

func New(baseURL, token string) *Client

func (c *Client) Channel() string // "teams"
func (c *Client) Send(ctx context.Context, card approvals.Card) (delivered bool, refs map[string]string, err error)
```

A non-200 answer, or a body that isn't a `CardDelivery`, is an error that names the status and never the body.

### `internal/api`

What the handlers and the locked tests build against:

```go
type Config struct {
	// … AURO-64's and AURO-76's fields …

	// TeamsBot is the bot's token, or nil when AURO_TEAMS_BOT_TOKEN_SHA256 is
	// unset, which makes both bot operations answer 401.
	TeamsBot *BotToken
}

// BotToken is a caller that sends a bearer token, as AURO-76's ConnectToken.
type BotToken struct {
	SHA256      [32]byte
	PrincipalID uuid.UUID
}

type Server struct {
	// … AURO-64's readers …
	ApprovalService *approvals.Service // the four new operations only
}

// NewHandler, as today, plus 404 not-found for any path under
// /api/v1/approval-notifications/.
func NewHandler(cfg Config, svc *auth.Service, srv *Server) http.Handler

// NewInternalHandler serves only /api/v1/approval-notifications/, behind the
// bot's token, with the same validate and api.request line as the public API.
func NewInternalHandler(cfg Config, srv *Server) http.Handler
```

`cmd/registry` only wires these together: the config, both servers, and `approvals.Notifier`'s `Run` and `Watch`, each in its own goroutine, with `PublicURL` set from `AURO_PUBLIC_URL` as the registry already reads it. `/healthz` doesn't change.

`Decide` runs in this order:

1. Lock the approval's row, `FOR UPDATE`. If there's no row: `ErrNotFound`.
2. If `By` isn't an active person in its `approvals.approver`: `ErrNotAnApprover`. With a notification, `By` must also be that row's `approver_id`.
3. If the status is `expired`: `ErrExpired`. If it's `approved`, `denied` or `cancelled`: `ErrAlreadyDecided`.
4. If it's still `pending` but `expires_at` isn't after now: `ErrExpired`.
5. Set the status, `decided_at`, `decided_by_id`, `note` and `updated_at`. On approve, insert the token row: a new UUIDv7, `TokenHash(id)`, `issued_at` now, `expires_at` now plus `RetryWindow`. With a notification, set its `responded_at` and `response`: `{"verb": "approve" | "deny", "answer_ref": "…", "conversation_ref": "…"}`.
6. Commit, then read the `Summary` back with AURO-64's `Get`.

### The notifier

`approvals.Notifier` always runs in the registry, with or without a bot:

- **Every 3 seconds, one tick on one replica.** The replica holding the session-level advisory lock ticks, and the others only try for the lock. Because the lock is held across the whole tick, sends included, and for as long as the replica runs, no other replica can claim the same rows mid-send, and the backoff in memory belongs to the one replica sending.
- **A tick expires first,** so expiry runs even with no bot and survives a hung send.
- **With a `Sender`, a tick then claims and sends.** Each card goes in turn, with a 10-second timeout. A 200 calls `Sent`. With `delivered` false the card isn't retried, because the console is the fallback. Without a `Sender`, no notification row is ever written.
- **A failed send is retried on a later tick.** The wait starts at 3 seconds and doubles to at most 5 minutes. It's kept in memory, so a new lock holder retries at once. A card whose approval has closed is never sent, because `Claim` returns only open approvals' rows.
- **A stalled notifier is logged, and `/healthz` stays about serving requests.** `Watch` logs `approvals.notifier_stalled` once a minute while `LastTick` is over 60 seconds old. `/healthz` keeps answering 200 with today's body.
  - It can't answer 503 for this. DAE's health check calls `/healthz` every 5 seconds (`deploy/compose/coolify.yaml:47-53`), and Coolify's Traefik drops a container that isn't healthy from the proxy. So a 503 would take the console, sign-in and Connect's API down because cards stopped.
  - There's no field in `/healthz`'s body for it either. `Health` is one model shared by every service, nothing reads the body, and the log line is what an operator sees.
  - A database that's down still counts as an attempt, so it doesn't log a stall by itself.

The bot's endpoint is `AURO_TEAMS_BOT_URL` plus `/api/notify`, with `AURO_TEAMS_BOT_NOTIFY_TOKEN` as its bearer token.

### Configuration

| Value | Meaning | When unset |
|---|---|---|
| `AURO_INTERNAL_ADDR` | The listener that serves `/api/v1/approval-notifications/`, which is never published, such as `:8081` | No internal listener, so the bot can't answer |
| `AURO_TEAMS_BOT_URL` | The bot's base URL on the private network, such as `http://teams-bot:8080` | No cards and no notification rows. The notifier still expires approvals, and they wait in the console |
| `AURO_TEAMS_BOT_NOTIFY_TOKEN` | The token the registry sends the bot. Required when the URL is set | Refuses to start if the URL is set |
| `AURO_TEAMS_BOT_TOKEN_SHA256` | The SHA-256, in hex, of the token the bot sends. When set, the registry creates the `app` principal `teams-bot` at start-up, as AURO-76 does for `connect` | Both bot operations answer 401 |

The public listener answers 404 for any path under `/api/v1/approval-notifications/`. The internal listener serves only that prefix.

## Decisions

### 1. The Authorizer opens the approval

**Choice:** `approvals.Open` runs in the pending decision's transaction, as `auro_authorizer`, and resolves the pool there.

**Why:** the approval and its pending row commit together or not at all. That closes AURO-18's decision 8 gap, an approval with no decision behind it. It needs no new service-to-service call or credential, while TM-AZ-1 is still open. Pending is the one case where the Authorizer already writes outside `decisions`: it consumes tokens there too. The code and its SQL stay in `internal/approvals`, as ADR-028 asks.

**Rejected:** an API on the registry that the Authorizer calls, as `docs/data-model.md` wrote it. That's two steps that can half-fail, and a new caller credential.

**An exception to `internal/CLAUDE.md`'s rule that an area's tables belong to it.** `internal/approvals`' queries read `registry` tables directly, with no exported function in between:
- `Open`'s pool insert selects from `registry."group"`, `registry.group_member` and `registry.principal`, inside the caller's transaction.
- `ApproverFor` and `Claim` read `registry.principal_identity`, for the answering identity and a card's `recipient`.
- `Claim` reads the same reference columns as AURO-64's reader.

AURO-64's reader already joins `registry` this way (`internal/approvals/queries.sql` on its branch), so this follows an existing pattern rather than starting one. The queries only read, and only ids, types, keys, names, issuers, subjects and statuses. Writing to `registry`, or reading any other area's tables, isn't covered. The implementer doesn't log these reads as a deviation.

### 2. Who the pool is

**Choice:** every active person in the `@approvers` group when the approval opens, less the actor and the person acted for. A group with nobody left is `ErrNoApprovers`, which AURO-30 answers as `unavailable`.

**Why:** the evidence shows exactly who was asked (`docs/data-model.md`). Leaving out the person acted for closes TM-RG-9 for Demo 1: Maya can't approve her own update, even if she joins the Finance leads. A pending call that nobody can decide would wait for nothing, so failing closed is honest.

**Not left out: the actor's owner.** Jordan owns the Applicant helper (`demo/northwind/seed.sql:23-24`) and approves its writes in Demo 1. He's the only Finance lead, so leaving owners out would empty the pool. ADR-032 records this as a consequence. Leaving the owner out whenever someone else remains is AURO-131, for after the demo.

### 3. A token row that holds the approval id's hash

**Choice:** approving inserts one `approvals.token` row, with `token_hash` set to the SHA-256 of the approval id's canonical text and `expires_at` 15 minutes on.

**Why:** ADR-032 has a retry present its approval id, so the row's hash is of what the retry presents. AURO-30's `Check` then has one lookup, by hash, and a later change that issues a secret value only changes what's hashed. The row keeps everything AURO-67 built: one live token per approval, and a trigger that freezes it once used. The id isn't a secret, so the binding to the actor and the request is what protects it, and that check is AURO-30's.

**Rejected:** making `token_hash` nullable. That's a schema change, and its rollback would have to delete rows.

### 4. Two operations for the console, two for the bot

**Choice:** `/approvals/{id}/approve` takes a session. `/approval-notifications/{id}/approve` takes the bot's token and the identity it verified.

**Why:** they differ in who's calling, how they authenticate and what they send. A card answers for one approver, so the bot's operation is keyed by the notification. The registry then checks the answering identity against the approver the card went to (TM-TB-2), as well as against the pool. ADR-030 asks for one operation per action and caller.

**What the bot's answer records.** The bot sends the channel's own references to the answer: the invoke activity's id and its conversation's. ADR-025 asked for a hash of the claims, but nothing keeps the claims behind it, so nobody could ever recompute it, and it would prove nothing. The references point back into the channel's own records, and they're metadata: ids, never content. ADR-032 amends ADR-025 to match.

### 5. The bot's answers only on a listener that isn't published

**Choice:** the two bot operations are served only on `AURO_INTERNAL_ADDR`, which no compose file publishes.

**Why:** the registry trusts the bot about who pressed the button. A leaked bot token from outside the network should get nowhere. Connect's token stays on the public listener, as AURO-76 planned it.

### 6. Push, polled, with no queue

**Choice:** the registry pushes cards to the bot every 3 seconds, from one replica that holds an advisory lock for as long as it runs. Notification rows record what was sent, and failed sends are retried from memory. There's no `LISTEN` and no `internal/jobs`.

**Why:** ADR-024 has the service hand requests to notifiers, and ADR-027 lets the demo call the bot directly, with retries. A 3-second poll keeps the card within a few seconds of the call, at the cost of a few queries on a small table. A lock held for one transaction would be released before the sends, so a second replica could send the same card, and the lock is held across them instead. `internal/CLAUDE.md` sends background work through `internal/jobs`, which doesn't exist yet. ADR-032 amends ADR-027 for this, and says how the notifier moves there.

### 7. The contract stays on the feature branch

**Choice:** the contract and the grant land with this change's final PR, not first on `develop` under a ticket of their own. This is an exception to CLAUDE.md's contract-first rule.

**Why:** only this change defines the contract, so two plans can't drift on it, which is what the rule guards against. AURO-30's `Open` call and AURO-64's buttons build on code that only lands with this change anyway. A contract ticket would need its own plan and locked tests before 20 Nov. The one who loses time is AURO-29: Piyal builds the bot against this plan's TypeSpec, and generates `auro_models` from the feature branch until the final PR lands.

**Rejected:** a separate contract ticket. It's worth doing if AURO-64's final PR slips past Tue 17 Nov, because group 1 then waits either way.

**What this means for AURO-64's Approve and Deny buttons.** They can't land in AURO-64's final PR. That PR has to reach `develop` before this change's group 1, and the operations its buttons call reach `develop` only with this change's final PR. AURO-64 can't hold its last task open past that either, because this change waits for AURO-64. So the buttons are a follow-up T1 ticket for Kishon:
- **Scope:** `features/approvals`' Approve and Deny, over the generated `ApprovalsApprove` and `ApprovalsDeny` hooks, as AURO-64's design describes them.
- **Timing:** it starts when this change's final PR merges, which is due Fri 20 Nov, and lands by Wed 25 Nov, the day before the freeze.
- **The ticket:** AURO-132, for Kishon.

Until then, approving in the console is `curl` against the operation. If Teams isn't ready for the demo, the buttons are scene 4's only way to approve, so the ticket is on the demo's critical path whenever Teams is late.

### 8. The seed's pending approval gets no card

**Choice:** the seed adds a `teams` notification for its pending approval, already sent.

**Why:** a reset reseeds the database, and without the row, the first tick on DAE or UAT sends Jordan a card for seeded history, which would show up in his Teams chat during the demo.

### 9. The retry window is a constant

**Choice:** 15 minutes, in code.

**Why:** ADR-032 fixes it. A shorter window limits what an unbound approval can be used for, and Maya retries within a minute in the demo. Making it configurable is additive.

## Data changes

One migration, sorted after everything on `develop`:

```sql
-- +goose Up
-- ADR-032: the Authorizer opens an approval and its pool in the pending
-- decision's transaction. It still can't read the pool or the notifications,
-- or change an approval once written.
GRANT INSERT ON approvals.approval, approvals.approver TO auro_authorizer;

-- +goose Down
REVOKE INSERT ON approvals.approval, approvals.approver FROM auro_authorizer;
```

`Open`'s insert into `approvals.approver` selects from `registry`, which the role already reads. It uses no `RETURNING` and no `ON CONFLICT`, so it needs no `SELECT` on `approvals.approver`.

- **Backfill:** none.
- **Rollback:** the Down revokes the grant. AURO-30's `Open` would then fail, and the Authorizer answers `unavailable`, which fails closed.
- **A locked test this reverses.** AURO-67's `tests/acceptance/auro-67-data-model/grants_test.go` asserts that `auro_authorizer` can't insert into `approvals.approval`. ADR-008 lets a later change alter what an earlier one locked, and CI doesn't rerun AURO-67's tests. The `data-model` delta here states the new rule, and this change's own locked tests cover it.

The seed (decision 8) gains, after its approver row:

```sql
INSERT INTO approvals.notification (id, approval_id, approver_id, channel, refs, sent_at, created_at)
VALUES ('5eed0c10-0000-4000-8000-000000000001', '5eed0c00-0000-4000-8000-000000000001',
        '5eed0100-0000-4000-8000-000000000002', 'teams', '{}', now(), now());
```

These docs change to match ADR-032: `docs/data-model.md`'s approvals section, its "Who writes what" table and its scene 4 notes. So does the scene 4 diagram, which `docs/images/make_flows.py`'s `flow_scene4` draws and which still shows a gRPC `CreateApproval`.

## Test strategy

**Terms the scenarios use.** "The seed" is `demo/northwind/seed.sql`. "Scene 4's opening" is an `approvals.Opening` with:

- a new UUIDv7 id, and a new pending decision id
- the seed's intake agent as the actor, and no person
- action `write` and resource `case-system`
- rule `case-writes-need-approval`, its policy `privacy-act-starter`, and the seed's apply
- approvers `finance-leads`, expiring after `24h`, requested at T
- reason `Writes to the case system need a Finance lead's approval.`

**Locked (Thahsan, `/tests-from-plan`).** Every scenario in `specs/` not marked "(unit test)" or "(walkthrough)":

- The `data-model` delta, as SQL under each role through `dbtest.PoolAs`.
- `approvals.Open` as `auro_authorizer`, inside a transaction the test owns.
- The four operations, against `dbtest` Postgres with the seed:
  - the console's through `api.NewHandler`, with `Server{ApprovalService: approvals.NewService(pool, clock)}` and sessions from `authtest`
  - the bot's through `api.NewInternalHandler`, with `Config.TeamsBot` set
  - the public handler for the bot's prefix
- The notifier through `approvals.Notifier.Once`, on the seed:
  - its `Service` has a fake clock, and its `Sender` is a `teamsbot.Client` pointed at an `httptest` stub of the bot
  - each scenario counts ticks, never wall time, and two `Notifier`s on one database stand for two replicas
  - a scenario counts only the stub's requests that name the approval it opened, because the seed's own pending approval already has a sent `teams` notification
- A log capture for the canaries.

Nothing locked imports `cmd/registry`. They need AURO-64's `ApprovalSummary`, reader and role table, and AURO-76's bearer helper and body checks, on `develop`.

**Unit (implementer).** The "(unit test)" scenarios. Config parsing, including a URL without its token. `Run` taking, keeping and losing the lock. The backoff's doubling. `Watch` with a stale `LastTick`.

**Walkthrough (laptop, noted on the final PR):**
1. `make up`.
2. Open an approval as `auro_authorizer` with the SQL `Open` writes (task 6.2 gives it).
3. Sign in as `jordan.blake` and approve it with `curl`, and with AURO-64's buttons if they've landed.
4. Run a stub bot with `AURO_TEAMS_BOT_URL` set. Watch one card arrive, then a 500 being retried. Then block the notifier's tick in a debugger, and watch `approvals.notifier_stalled` appear while `/healthz` stays 200.
5. Check the token row.

**Rehearsal check (UAT, before Fri 27 Nov):** after one pending call, Jordan's card arrives, and no `approvals.notify_failed`, `approvals.tick_failed` or `approvals.notifier_stalled` line appears.

**Not here:** the Teams round trip and scene 4 end to end are AURO-29's and AURO-30's, on UAT.

## Non-functional requirements

- **Performance:** `Open` adds two inserts to a pending decision's transaction, and only on pending. `Decide` is one transaction of a few statements, with a p95 under 100 ms on a laptop. The tick is two queries over pending rows.
- **Security:**
  - The pool is fixed when the approval opens, and checked again under a row lock when someone decides.
  - The person acted for and the actor are never in the pool.
  - An approval is decided once, and never after its expiry.
  - The bot's token is checked by hash in constant time, only on the internal listener, and an answer counts only for its card's approver.
  - The registry's token for the bot sits in its env, because it sends it.
  - No token value, identity, note or card is logged.
- **Accessibility:** N/A. There's no UI here. AURO-64 owns the buttons.
- **Privacy:** a card carries display names, keys, the action and the rule's line: no arguments, findings or refs (ADR-022). That makes TM-TB-5's "what a card may carry" in place for Teams. The note is the approver's own words. It's stored on the approval, and never logged or sent to the agent.

## Rollout and rollback

Nothing deploys automatically. With none of the four values set, the registry behaves as it does today, plus two console operations. No approval opens until AURO-30 lands, so merging this alone changes nothing on the request path. Rolling back is a revert and the migration's Down.

## Observability

| Event | Fields | When |
|---|---|---|
| `approvals.decided` | `approval_id`, `status`, `decided_by`, `channel` (`console` or `teams`) | Every approve and deny |
| `approvals.expired` | `count` | A tick that expired at least one |
| `approvals.notified` | `notification_id`, `delivered` | The bot answered 200 |
| `approvals.notify_failed` | `notification_id`, `status` or `error_kind`, `retry_in` | A failed send. Never the body |
| `approvals.tick_failed` | `error_kind` | A tick that couldn't run, or recovered from a panic |
| `approvals.notifier_lock` | `held` | This replica took the lock, or lost it |
| `approvals.notifier_stalled` | `since` | Once a minute while the last tick attempt is over 60 seconds old |

`api.request` already carries the caller's principal id, which is the bot's `teams-bot` principal on its operations.

**Within an hour:** a dead or hung notifier logs `approvals.notifier_stalled` within two minutes, and every minute after. A bot that refuses every card shows as `approvals.notify_failed` on every attempt. A broken `Open` shows in AURO-30's `authorizer.unavailable` lines, and the rehearsal check above catches anything else before the demo.

## Risks

- **AURO-64's contract and reader aren't on `develop`.** High. Group 1 waits for them, and the clash in `proposal.md` asks for a date. If that's after Tue 17 Nov, decision 7's rejected option, a contract ticket, comes back.
- **AURO-76's body checks aren't on `develop`.** Medium. Group 4 waits for them. Without them, a note that's too long or a malformed hash would reach a handler unchecked.
- **The Microsoft subscription and the bot.** High for Teams, low for the demo. The demo tenant waits on the subscription (Thahsan is pushing for Mon 16 Nov), and AURO-29 can't be tested until it exists. The console inbox is the fallback either way.
- **Jordan isn't reachable on Teams.** Medium. This needs his Entra identity on his seeded principal, which AURO-76's seed adds when `auro.seed_microsoft_tenant` and `auro.seed_microsoft_people` are set on UAT. The fallback is Jordan signing in once on UAT before the approval opens.
- **The approval doesn't cover the arguments.** Accepted on 14 Nov (ADR-032). Someone who can drive the agent as a person, or content that steers it, can make the one approved retry carry other values. The fingerprint, if AURO-25 or AURO-114 adds it, makes that visible in evidence. Enforcing it is AURO-130, after the demo.
- **An agent's owner can approve its writes.** Accepted for Demo 1 (ADR-032), because Jordan is both the Applicant helper's owner and the only Finance lead. Leaving the owner out whenever someone else remains is AURO-131, after the demo.
- **The bot's token.** Medium. Whoever holds it, and can reach the internal listener, can answer any card as its approver. The internal listener and the per-card binding are what limit it.
- **Whether Microsoft's audit resolves an answer's refs.** Low, and unchecked. Nobody has confirmed that Teams' or Purview's audit can look up an invoke activity's id. If it can't, the refs still join the notification row to the bot's own log line for the same answer, which AURO-29 decides.
- **An empty pool on UAT.** Low. If Finance leads has no active person, every gate answers `unavailable`.
- **A hung bot slows the tick.** Low. Each send has 10 seconds, and expiry runs before any send.
- **A lock holder whose connection silently stalls.** Low. Until its check before the next tick fails, it still sends, and another replica that took the lock could send the same card once. The bot answers a repeated `notificationId` with its first answer.

## Stop and amend, specific to this plan

- AURO-64 changes `ApprovalSummary` or `internal/approvals`' reader, or its final PR leaves them out.
- `ApprovalCard` or `CardDelivery` can't reach `auro_models` without a change to the generator's config or a new operation.
- AURO-30's plan needs `Open` to need more than `INSERT` on the two tables.
- The internal listener can't be kept off the public proxy on DAE or UAT.

## Alternatives considered

- **The bot polls the API for approvals to send:** rejected. ADR-024 has the service hand requests out, and polling would put the approver list and claim logic in the bot.
- **One approve operation for the console and the bot:** rejected (decision 4).
- **`LISTEN`/`NOTIFY` for new approvals:** rejected for now (decision 6). It's additive if 3 seconds proves slow.
- **Sending the agent a secret token:** rejected. No channel exists to send it, and Copilot Studio can't present one (ADR-032).
- **Binding the arguments now:** rejected for Demo 1 (ADR-032).

## I'm not sure about

Thahsan's, from the prompts offered on 14 Nov:

1. **The retry window is a constant.** Is 15 minutes, fixed in code, right for every deployment, or should a client be able to set it?
2. **`token_hash` holds the hash of an approval id, which isn't a secret.** It keeps AURO-67's table and one lookup path, but a reader may take it for a secret. Making the column nullable would be more honest, at the cost of a schema change.
3. **A second listener for the bot's answers.** It keeps a leaked bot token off the public internet, but it's one more port to wire and keep unpublished on DAE and UAT.
4. **An admin outside the pool can't approve.** In the demo Maya is an `admin`, and she'd get 403 `not-an-approver` from AURO-64's buttons. That's right by the rule, but the console may need to hide the buttons from her.
5. **ADR-032 rides in this plan PR, not AURO-30's.** This change lands first, and its grant needs the ADR, but AURO-30 builds most of what the ADR decides.
6. **Group 1 waits on AURO-64's final PR.** If that's late, this change slips, unless Kishon lands his groups 1 to 3 on `develop` first.
