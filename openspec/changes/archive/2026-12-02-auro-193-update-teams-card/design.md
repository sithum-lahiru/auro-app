# Design: AURO-193 update the approver's Teams card when an approval is decided outside it

## Context

Today a card runs like this (AURO-28, AURO-29):

1. The notifier claims a `notification` row for each approver and sends an `ApprovalCard` to the bot's `/api/notify`.
2. The bot opens the approver's one-to-one chat, sends the card, and answers a `CardDelivery` whose `refs` hold Teams' `conversation` and `activity` ids. `Service.Sent` stores them in `approvals.notification.refs`.
3. If the approver presses a button, the bot posts the press to the registry, and its answer to Teams' invoke replaces that card with the outcome (`teams.py`, `_answer`). `Decide` records the press in `responded_at` and `response`.

When the approval closes any other way, step 3 never happens for that card, so it keeps its buttons. Step 3 can also fail after `Decide` has committed: the bot gives up on the registry after 5 seconds and leaves the card's buttons (`registry.py`, `teams.py`). This change adds a step after the approval closes: the registry asks the bot to replace every delivered card, pressed or not, using the ids from step 2 (decision 5).

What's already in place: the stored ids, the replacement cards (`card.decided`, `card.expired`), the notifier's lock, tick and backoff, and AURO-163's pattern for a second kind of message from the registry to the bot (`Teller`, `/api/notify-requester`). microsoft-teams-apps 2.2.1, the bot's pinned SDK, has the activity update (`PUT /v3/conversations/{conversation}/activities/{activity}`).

## Interfaces

### Contract: `api/typespec/approvals.tsp`

```diff
-/** The bot's reply when it is sent a card or a notice. */
+/** The bot's reply when it is sent a card, a notice or a card's update. */
 model CardDelivery {
-  /** False when the channel can't reach the person it's for, approver or requester, as when they hold no identity it knows. */
+  /**
+   * False when the channel can't reach the person it's for, approver or
+   * requester, as when they hold no identity it knows. For an update, false
+   * when the channel can no longer change the card.
+   */
   delivered: boolean;

   /** The channel's ids for what it sent, such as the conversation and the activity. Never content. */
   refs: Record<string>;
 }
+
+/**
+ * What the registry sends the bot once an approval closes, for each card it
+ * delivered, so the card shows the outcome in place of its buttons
+ * (AURO-193). Answered with a CardDelivery. Metadata only
+ * (ADR-022): names, keys and the outcome, never a tool's arguments, the
+ * pending reason or the approver's note.
+ */
+model CardUpdate {
+  notificationId: uuid;
+  approvalId: uuid;
+
+  /** The channel's ids for the card, as its CardDelivery gave them. */
+  refs: Record<string>;
+
+  /** approved, denied or expired. An update is never sent for any other status. */
+  status: ApprovalStatus;
+
+  /** Who decided, and when. Both absent when it expired. */
+  decidedBy?: PrincipalRef;
+  decidedAt?: utcDateTime;
+
+  actor: PrincipalRef;
+  onBehalfOf?: PrincipalRef;
+  action: Action;
+  resource?: ResourceRef;
+  rule?: RuleRef;
+}
```

The fields are exactly what `card.decided` reads from an `ApprovalSummary` today. No other model changes, so `ApprovalCard` and `RequesterNotice` keep their locked shapes (AURO-28, AURO-163). `v1` only grows.

### Schema: a new migration

```sql
-- +goose Up
-- AURO-193: when the channel took a card's update, once its approval closed
-- somewhere other than that card. Null until then, and on every row from before
-- this migration. The approvals schema's default grants cover the column.
ALTER TABLE approvals.notification ADD COLUMN update_sent_at timestamptz;

-- +goose Down
ALTER TABLE approvals.notification DROP COLUMN update_sent_at;
```

No backfill: `UpdateWithin` bounds which cards are due, so a card whose approval closed more than an hour before the deploy is never sent an update. `docs/data-model.md`'s `approvals.notification` gains `update_sent_at` beside `sent_at, delivered_at, responded_at`.

### Go: `internal/approvals`, a new `update.go`

```go
// UpdateWithin is how long after an approval closes its cards are still
// updated. An older card stays as it was sent.
const UpdateWithin = time.Hour

// CardUpdate is one delivered card to replace with its approval's outcome,
// once the approval closed (AURO-193). DueUpdates fills every field. It holds
// metadata only (ADR-022): no reason, note or argument.
type CardUpdate struct {
	NotificationID uuid.UUID
	ApprovalID     uuid.UUID
	Refs           map[string]string      // the channel's ids for the card, as Sent recorded them
	Status         string                 // "approved", "denied" or "expired"
	ClosedAt       time.Time              // decided_at, or expires_at when it expired: where UpdateWithin counts from
	DecidedBy      *registry.PrincipalRef // nil when it expired
	DecidedAt      *time.Time             // nil when it expired
	Actor          registry.PrincipalRef
	OnBehalfOf     *registry.PrincipalRef
	Action         string
	Resource       *registry.ResourceRef
	Rule           *registry.RuleRef
}

// Updater replaces a delivered card on its channel. internal/teamsbot fills
// it. Declared apart from Sender and Teller, so a Notifier without one leaves
// every card as it was sent.
type Updater interface {
	Channel() string
	UpdateCard(ctx context.Context, u CardUpdate) (delivered bool, err error)
}

// DueUpdates returns every card on channel that was delivered with refs, pressed
// or not, whose update isn't recorded, and whose approval was approved, denied
// or expired less than UpdateWithin ago. channel is never empty.
func (s *Service) DueUpdates(ctx context.Context, channel string) ([]CardUpdate, error)

// UpdateSent records a card's update the channel accepted, shown or not. One
// already recorded is an error, as Sent's is.
func (s *Service) UpdateSent(ctx context.Context, notification uuid.UUID) error
```

The two queries, in `internal/approvals/queries.sql`:

```sql
-- name: DueUpdates :many
-- Every delivered card on the channel, pressed or not, whose update isn't
-- recorded and whose approval closed after @since (now less UpdateWithin), with
-- what its outcome shows: ids, types, names and keys, never content (ADR-022).
-- An expired approval closed at its expires_at, because ExpireDue leaves
-- decided_at null.
SELECT n.id AS notification_id, a.id AS approval_id, n.refs, a.status::text AS status,
       coalesce(a.decided_at, a.expires_at)::timestamptz AS closed_at,
       a.decided_at, a.action::text AS action,
       decider.id AS decided_by_id, coalesce(decider.type::text, '')::text AS decided_by_type, decider.display_name AS decided_by_name,
       actor.id AS actor_id, actor.type::text AS actor_type, actor.display_name AS actor_name,
       obo.id AS on_behalf_of_id, coalesce(obo.type::text, '')::text AS on_behalf_of_type, obo.display_name AS on_behalf_of_name,
       res.id AS resource_id, coalesce(res.type::text, '')::text AS resource_type, res.display_name AS resource_name,
       rule.id AS rule_id, coalesce(rule.key, '')::text AS rule_key, rule.description AS rule_description
FROM approvals.notification n
JOIN approvals.approval a ON a.id = n.approval_id
JOIN registry.principal actor ON actor.id = a.actor_id
LEFT JOIN registry.principal decider ON decider.id = a.decided_by_id
LEFT JOIN registry.principal obo ON obo.id = a.on_behalf_of_id
LEFT JOIN registry.resource res ON res.id = a.resource_id
LEFT JOIN registry.rule rule ON rule.id = a.rule_id
WHERE n.channel = @channel::text AND n.delivered_at IS NOT NULL AND n.refs <> '{}'::jsonb
  AND n.update_sent_at IS NULL
  AND a.status IN ('approved', 'denied', 'expired')
  AND coalesce(a.decided_at, a.expires_at) > @since::timestamptz
ORDER BY closed_at, n.id;

-- name: SetUpdateSent :execrows
-- A card's update the channel accepted, shown or not.
UPDATE approvals.notification SET update_sent_at = @now::timestamptz
WHERE id = @id AND update_sent_at IS NULL;
```

`n.refs <> '{}'` leaves out the seed's rows: every seeded notification has empty refs, because no Teams message exists for it (`demo/northwind/seed.sql`).

### Go: the notifier

`Notifier` gains `Updater Updater // nil: no card is updated` and `updateRetry map[uuid.UUID]backoff`, the updates' own backoff, rebuilt each pass from what `DueUpdates` returned, as `toldRetry` is (`notifier.go`, `notices`).

The tick becomes: expire, then the cards with a `Sender`, then the notices with a `Teller`, then the updates with an `Updater`. Updates go last because they only change how a card looks, while a notice is on Maya's 15 minutes. A failed card or notice pass doesn't stop the updates, and the tick still returns the first error it met. `DueUpdates` reads `approvals.notification`, so a lock held there stops the cards and the updates alike. The new steps log `approvals.tick_failed` with `error_kind` `updates` when `DueUpdates` fails, which ends the pass, and `update_sent` when `UpdateSent` fails, which skips that one card. `update` sends with `sendWithin` and logs:

- `approvals.card_updated`: `notification_id`, `approval_id`, `delivered`.
- `approvals.update_failed`: `notification_id`, `retry_in`, and the bot's `status` or an `error_kind`, through the same `failure` helper.

A card past `UpdateWithin` drops out of `DueUpdates`, so its retries end there. `update` also checks `ClosedAt` plus `UpdateWithin` against its own clock before sending, as `tell` checks `DecidedAt` plus `RetryWindow`, because a slow pass can carry the clock past the window.

### Go: `internal/teamsbot`

`Client` gains `update`, the base URL plus `/api/update-card`, and `UpdateCard`, which posts `wireUpdate(u)` through the existing `post` with the notify token, and returns `delivered`. `var _ approvals.Updater = (*Client)(nil)`. `cmd/registry/config.go` sets `notifier.Sender, notifier.Teller, notifier.Updater = bot, bot, bot`, and its unit test checks all three or none.

### The bot: `POST /api/update-card`

A new module, `update.py`, registered on the private app beside `notify` and `requester`, answering 404 while the bot is unconfigured:

1. The notify token, by `token_matches`. Otherwise 401.
2. The body as a `CardUpdate` from `auro_models.generated`. Otherwise 400.
3. `status` approved, denied or expired, and `refs` holding `conversation` and `activity`. Otherwise 400.
4. The card: `card.decided(update)` for approved or denied, `card.expired()` for expired. `decided` and `_facts` take `ApprovalSummary | CardUpdate`, which name the same fields.
5. `chat.update_card(conversation, activity, card)` inside `BUDGET_SECONDS`.
6. 200 `CardDelivery` with `delivered` true and the request's `refs`. `delivered` false when Teams answers that the card can't be changed. 502 when Teams fails in a way worth retrying.

`chat.py`'s `Chat` gains:

```python
async def update_card(
    self, conversation_id: str, activity_id: str, card: dict[str, object]
) -> Sent | NotReachable: ...
```

`NotReachable.reason` gains `"no-such-card"`. The real `Teams.update_card` sends a `MessageActivityInput` with the card attached to the SDK's activity update. It maps the answers task 0.3 recorded: what Teams gives for a card the bot deleted, or for a deleted chat if Teams refuses that update, is `no-such-card`, and what it gives once the app is removed is `not-installed`. 429 and 5xx raise `TeamsUnavailable`, as for a send. The plan expects 404 and 403, but AURO-29's spike found Teams answering 403 `BadArgument` where its docs gave another code (`openspec/changes/archive/2026-11-19-auro-29-teams-bot/deviations.md`), so the spike decides. The SDK reads `id` from a successful update's answer (`microsoft_teams/api/clients/conversation/activity.py`), so the spike also records that answer: one without an `id` would make every update look failed.

Logs: `teams_bot.update_card` (`notification_id`, `delivered`), `teams_bot.update_card_refused` (`reason`), `teams_bot.update_card_failed` (`error_kind`). Never a name, an identity or the card.

## Decisions

### 1. The registry pushes the update

Adaptive Cards can refresh themselves when the person opens the chat (`refresh` with `Action.Execute`). The bot would then ask the registry for the approval. That needs a new read from the bot, which today only answers presses, and a card would change only when someone looked at it. A push reuses the notifier, and the card changes within seconds whether Jordan is looking or not.

### 2. A column, not memory

`update_sent_at` records each update, so a restart or a second replica taking the lock doesn't send it again. The bot remembers nothing (decision 4), and the registry's backoff is in memory only, as it is for cards and notices.

### 3. `Updater` beside `Sender` and `Teller`

It's declared by its consumer (ADR-028), as `Teller` was. A notifier with only a `Sender` sends no updates, which keeps every AURO-28 and AURO-163 test's notifier as it is.

### 4. Its own route, and no memory of repeats

`/api/notify` and `/api/notify-requester` remember what they sent, because a repeat would send a second message. An update replaces the same message with the same card, so a repeat changes nothing, and the bot keeps no memory for it.

### 5. Every delivered card is updated, pressed or not

The bot's answer to a press usually replaces the card already. But it can fail after `Decide` has committed `responded_at`: the bot gives up on the registry after 5 seconds (`python/teams-bot/src/auro_teams_bot/registry.py`), shows "Your answer wasn't recorded" and leaves the buttons (`teams.py`, `_answer`), and the same happens when the commit succeeds and the read-back after it fails (`internal/approvals/decide.go`). Skipping pressed cards would leave that card with its buttons for good. Updating a pressed card puts back the card it already shows, `card.decided` from the same fields, for one Teams call per decided approval, and the query no longer reads `responded_at` (Thahsan, #489, 1 Dec). A press the registry refused with 409 shows "Already decided" or "Expired", and the update then replaces it with the outcome and who decided.

### 6. One hour

`UpdateWithin` is one hour from the approval closing. It covers the bot or Teams being down for a while, and it stops the first tick after the deploy from updating every old card. A card that misses its update still answers a press with "Already decided", so a short window costs little, and the approval's own expiry, 24 hours for scene 4, would make that first tick update a day's cards (Thahsan, #489, 1 Dec).

### 7. Three sub PRs, foundations first

`-Contract` (the model, the column and the queries) merges first. Then `-Registry` and `-Bot` are each cut from the feature branch, and either can merge first. Group 4 goes straight on the feature branch. Each stays under 600 changed lines.

## Data changes

| Change | Migration | Backfill | Rollback |
|---|---|---|---|
| `approvals.notification.update_sent_at timestamptz`, nullable | One `ALTER TABLE … ADD COLUMN` | None, by `UpdateWithin` (decision 6) | The migration's Down drops the column. Only an update's time is lost |

## Test strategy

Locked tests, written by Thahsan once the plan merges, cover the scenarios not marked "(unit test)" or "(walkthrough)":

- **Approvals (Go, `tests/acceptance/auro-193-update-teams-card/`):** a console approve, a console deny and an expiry each send one `CardUpdate` to a stub, with the card's `refs`, and record `update_sent_at`. A card a press decided gets one too, and so does a second approver's. A 500 is retried, retries stop after `UpdateWithin`, and `delivered` false is recorded and not retried. A card never delivered gets none, a notifier without an `Updater` sends none, and the body and the log hold no canary.
- **Data model (Go):** the column's type, and null on rows from before the migration.
- **The bot (Python):** the route's token, listener, body, status and refs checks. The update for approve, deny and expiry, through the fake Teams. A card Teams can't change is `delivered` false, Teams failing is 502, nothing beyond the contract reaches Teams, and the log canaries.

Unit tests: the notifier's backoff for updates, an updater with no sender, a failed notice pass before the updates, the client's error mapping, `decided` built from a `CardUpdate` with and without names, and `Teams.update_card`'s mapping of the statuses task 0.3 recorded, 429 and 5xx.

Before any code, task 0.3's spike tries the real Teams from a laptop, as AURO-29's task 0.3 did, because neither DAE nor UAT runs this change's bot until the final PR has merged.

Walkthrough on UAT: Jordan approves from `/approvals`, and his card in Teams shows Approved with his name and no buttons within about 10 seconds. Expiry isn't walked: an approval lasts as long as its rule's `@expires`, so the locked tests cover it.

## Non-functional requirements

- **Performance:** one read each tick, every 3 seconds, over `approvals.notification` joined to `approvals.approval`, and one Teams call per card due. Both tables hold one row per approver per approval, a few hundred on UAT, so there's no index. The request path doesn't change.
- **Security:** the same notify token and private listener as the card. The bot edits only messages whose ids came from its own sends, and Teams lets a bot edit only its own messages. An update decides nothing.
- **Privacy:** metadata only (ADR-022), the same fields the presser's card already shows. The decider's name reaches the other approvers in the pool, who already see it in `/approvals`. Nothing new is logged about a person.
- **Accessibility:** N/A. The cards are the ones the presser sees today.

## Rollout and rollback

- The registry and the bot ship in the same release, from the feature branch's final PR, in the next UAT cut after it merges.
- If the registry runs ahead of the bot, `/api/update-card` answers 404. The notifier backs off, logs `approvals.update_failed` with status 404, and stops at `UpdateWithin`. Cards stay as they are today, and nothing else breaks. Both images come from the same frozen branch, so they only split if one fails to start (Thahsan, #489, 1 Dec).
- If the bot runs ahead, nothing calls the new route.
- This won't be in the Thu 3 Dec cut. Until a UAT cut carries it, approving from `/approvals` leaves Jordan's card with its buttons, so the demo's cue cards keep the approval on the card whenever his Teams is on screen (Thahsan, #489, 1 Dec).
- Rollback: redeploy the previous release. The column stays, and the older registry never reads it. Never run the migration's Down while this registry is running.

## Observability

- Registry: `approvals.card_updated`, `approvals.update_failed`, and the `updates` and `update_sent` kinds of `approvals.tick_failed`. `cmd/registry/README.md`'s table gains them.
- Bot: `teams_bot.update_card`, `teams_bot.update_card_refused`, `teams_bot.update_card_failed`.

**How we'd know within an hour.** On UAT after a deploy, and after each walkthrough run, this query returns no rows when every card that should have changed was updated:

```sql
SELECT n.id, a.status
FROM approvals.notification n JOIN approvals.approval a ON a.id = n.approval_id
WHERE a.status IN ('approved', 'denied', 'expired')
  AND coalesce(a.decided_at, a.expires_at) BETWEEN now() - interval '1 hour' AND now() - interval '1 minute'
  AND n.delivered_at IS NOT NULL AND n.refs <> '{}'::jsonb
  AND n.update_sent_at IS NULL;
```

A row means a card wasn't updated, and the registry's `approvals.update_failed` lines say why:

- `status` 404: the bot is older than the registry, and has no `/api/update-card`.
- `error_kind` `unreachable` or `timeout`: the bot is down.
- `status` 502: the bot is up and Teams is failing, or answered something task 0.3 didn't see.

`approvals.card_updated` with `delivered` false means Teams wouldn't change that card.

## Risks

- **Teams may refuse to edit some cards with an answer we don't map.** Task 0.3's spike records what Teams gives for a card the bot deleted, a deleted chat and a removed app before any code, and task 3.1 maps those. An answer the spike didn't see, such as one for an old message, becomes a 502, and that card is retried until `UpdateWithin`, logged, and left as today.
- **The next UAT cut.** AURO-192's plan says Thahsan cuts the next UAT version from `develop` on Thu 3 Dec. This won't be on `develop` by then, so it goes in a later cut, and the demo approves on the card until then (Rollout). Task 4.1's pass mark lands with the code, so the walkthrough never asks for it early.
- **Kasun also has AURO-190, due Thu 3 Dec.**
- **AURO-148 (Kishon) edits `internal/approvals/queries.sql` too.** `make generate` runs sqlc, so whoever lands on `develop` second merges `develop`, keeps both sets of queries, reruns `make generate`, and never merges generated files by hand.
- **AURO-192 (Kishon) is the console's half of the same problem.** It doesn't touch the registry or the bot, so there's no conflict. The demo needs both for the console and Teams to agree.
- **The locked fakes of AURO-29 and AURO-163** have no `update_card`. They never call the new route, and pyright doesn't check `tests/acceptance/`, so they pass unchanged.

## Stop and amend, specific to this plan

- Any change to `ApprovalCard`, `RequesterNotice`, `/api/notify`, `/api/notify-requester`, or the AURO-28, AURO-29 or AURO-163 locked suites.
- Sending anything beyond `CardUpdate`'s fields, or the pending reason, a note or an argument.
- An update for a pending or cancelled approval.
- Task 0.3 finding that Teams can't edit a card this way, or that a successful update's answer has no `id`.
- An index, a backfill, or any other change to `approvals.notification`.

## I'm not sure about

Kasun picked these on 1 Dec from the prompts plan-draft offered. Thahsan answered each on #489 the same day.

- **How long to keep trying.** `UpdateWithin` is one hour from the approval closing. Long enough for the bot or Teams to come back, short enough that the first tick after a deploy doesn't update old cards. It might want to be longer, or the approval's own expiry. *Thahsan: keep one hour (decision 6).*
- **Release order.** If the registry is deployed before the bot, the bot answers 404 and the registry logs `approvals.update_failed` until the bot catches up. Both ship in one release, but a partial deploy on UAT would show it. *Thahsan: fine as written. Both images come from the same frozen branch, and the 404s stop at the hour.*
- **Teams editing old cards.** Teams may refuse to edit an old card, or one whose chat the approver deleted, and its exact answers haven't been seen here. *Thahsan: settle it before any code. Task 0.3 is now a spike from a laptop, and task 3.1 maps what it records. A person can't delete a bot's card on a default tenant, so the spike has the bot delete one, and deletes a chat from Priya Nair's account.*
- **Skipping the pressed card.** The plan first skipped a card whose press decided the approval, so a press whose answer never reached Teams would leave that card's buttons. *Thahsan: drop the skip, and update every delivered card, pressed or not (decision 5).*
