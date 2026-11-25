# Design: AURO-163 tell the requester when an approval is decided

## Context

Today an approval runs like this (AURO-28, AURO-29, AURO-30, ADR-032):

1. The Authorizer holds Maya's `update_case` call, opens an approval with `on_behalf_of_id` Maya, and ExtMcp answers with the pending reason and `Approval ID: <id>`.
2. The registry's notifier sends Jordan an `ApprovalCard` through the bot's `/api/notify`.
3. Jordan approves, in Teams or the console. `Service.Decide` sets the status and issues a token for 15 minutes (`RetryWindow`).
4. If Maya asks again within those 15 minutes, the Authorizer finds exactly one approval that fits, with no token named, and allows it.

Step 4 only happens if Maya knows to ask. This change adds a step between 3 and 4: Auro Approvals tells her.

What's already in place: the bot reaches a person by Entra object id in a one-to-one chat (`Chat.send_card`), the registry holds Maya's Entra identity under the tenant's v2.0 issuer, which the bot compares (`demo/northwind/seed.sql`, AURO-76), and the notifier has a lock, a tick and a backoff.

## Interfaces

### Contract: `api/typespec/approvals.tsp`

```diff
 /** The bot's reply when it is sent a card. */
 model CardDelivery {
   /** False when the channel can't reach the approver, as when they hold no identity it knows. */
   delivered: boolean;
 
   /** The channel's ids for the card, such as the conversation and the activity. Never content. */
   refs: Record<string>;
 }
+
+/**
+ * What the registry sends the bot once an approval that acted for a person is
+ * decided, so that person knows to ask again (AURO-163). Sent once for each
+ * approval, and answered with a CardDelivery. Metadata only (ADR-022): names,
+ * keys and the outcome, never a tool's arguments or the approver's note.
+ */
+model RequesterNotice {
+  noticeId: uuid;
+  approvalId: uuid;
+
+  /** Every identity the person holds. The bot uses the one its channel reaches. */
+  recipient: IdentityRef[];
+
+  /** approved or denied. A notice is never sent for any other status. */
+  status: ApprovalStatus;
+
+  decidedBy: PrincipalRef;
+  decidedAt: utcDateTime;
+
+  /** The agent whose call waited. */
+  actor: PrincipalRef;
+
+  action: Action;
+  resource?: ResourceRef;
+
+  /** When asking again stops working: the approval token's expiry. Only when approved. */
+  retryExpiresAt?: utcDateTime;
+}
```

`CardDelivery`'s doc comment changes to "The bot's reply when it is sent a card or a notice." No other model changes, so `ApprovalCard`'s locked shape (AURO-28) holds.

### Schema: a new migration

```sql
-- +goose Up
-- AURO-163: one notice to the person an approval acted for, written when it's
-- decided. The approvals schema's default grants apply: auro_registry selects,
-- inserts and updates, and auro_authorizer can't read it.
CREATE TABLE approvals.requester_notice (
  id           uuid PRIMARY KEY,
  approval_id  uuid NOT NULL UNIQUE REFERENCES approvals.approval,
  person_id    uuid NOT NULL REFERENCES registry.principal,
  channel      text,
  refs         jsonb NOT NULL DEFAULT '{}',
  sent_at      timestamptz,
  delivered_at timestamptz,
  created_at   timestamptz NOT NULL
);

CREATE INDEX requester_notice_unsent ON approvals.requester_notice (created_at) WHERE sent_at IS NULL;

-- +goose Down
DROP TABLE approvals.requester_notice;
```

`channel` is null until a channel takes the notice, because `Decide` doesn't know channels (ADR-024). `docs/data-model.md` gets the table beside `approvals.notification`.

### Go: `internal/approvals`

```go
// Notice is one message to the person an approval acted for, once decided.
// DueNotices fills every field.
type Notice struct {
	NoticeID       uuid.UUID
	ApprovalID     uuid.UUID
	Recipient      []Identity // every identity the person holds
	Status         string     // "approved" or "denied"
	DecidedBy      registry.PrincipalRef
	DecidedAt      time.Time
	Actor          registry.PrincipalRef
	Action         string
	Resource       *registry.ResourceRef
	RetryExpiresAt *time.Time // the token's expiry, only when approved
}

// Teller tells a person on its channel. internal/teamsbot fills it. Declared
// apart from Sender, so a Notifier with only a Sender sends no notices.
type Teller interface {
	Channel() string
	Tell(ctx context.Context, n Notice) (delivered bool, refs map[string]string, err error)
}

// DueNotices returns every notice not yet sent that was created less than
// RetryWindow ago, less any approved one whose token is already used.
func (s *Service) DueNotices(ctx context.Context) ([]Notice, error)

// Told records a notice the channel accepted, delivered or not, and the
// channel. A notice already recorded is an error.
func (s *Service) Told(ctx context.Context, notice uuid.UUID, channel string, delivered bool, refs map[string]string) error
```

`Notifier` gains `Teller Teller // nil: no notices sent`, and `toldRetry map[uuid.UUID]backoff`, the notices' own backoff. Each tick rebuilds `retry` from the cards it claimed (`notifier.go:176-182`), so a shared map would forget a notice's wait every tick. `toldRetry` is rebuilt the same way, from the notices `DueNotices` returned.

The tick today returns when `Sender` is nil (`notifier.go:164`), and when `Claim` fails (`notifier.go:167-173`). Both returns move into the card pass, so the tick runs: expire, then the cards when `Sender` is set, then the notices when `Teller` is set. The registry sets both, so a notifier with only one of them exists only in tests.

A failed card pass doesn't stop the notices. `DueNotices` doesn't read `approvals.notification`, so a lock held there (`cmd/registry/README.md:81`) shouldn't hold Maya's message too. The card pass logs its error and the notice pass still runs. The tick then returns the first error it met, as it does today. A failed `Expire` still ends the tick before either pass, as it does today (`internal/approvals/step_internal_test.go`). It fails when the database can't be reached, or when a lock holds `approvals.approval`. Under a table lock `DueNotices` would wait too, because it joins that table. Under a lock on one row, the notices wait with the cards until it clears, which is the price of keeping `Expire` first. A panic in either pass ends the tick, because one `recover` covers it all (`notifier.go:147-153`), and it's logged as today, with `error_kind` `panic`. The next tick tries again. The two new steps log `approvals.tick_failed` with `error_kind` `notices` when `DueNotices` fails, which ends the notice pass, and `told` when `Told` fails, which skips that one notice. Task 2.4 adds both kinds to the README.

`Decide` runs one more statement in its transaction, after `SetDecision`:

```sql
-- name: InsertNotice :exec
-- The notice to the person the approval acted for, if it names one.
INSERT INTO approvals.requester_notice (id, approval_id, person_id, created_at)
SELECT @id, a.id, p.id, @now
FROM approvals.approval a
JOIN registry.principal p ON p.id = a.on_behalf_of_id AND p.type = 'person'
WHERE a.id = @approval_id;
```

`created_at` is the decision's time, so the window is read from the notice itself, on the partial index:

```sql
-- name: DueNotices :many
-- Every unsent notice made since @since (now less RetryWindow), with what it
-- shows: ids, types, names and the outcome, never content (ADR-022). An
-- approved notice whose token is already used isn't due: the person has
-- already asked again. With no token row, an approved notice looks unused.
-- Nothing deletes tokens today. A cleanup that ever does must delete only
-- expired ones, which can no longer have a notice due.
SELECT n.id AS notice_id, a.id AS approval_id, n.person_id, a.status::text AS status,
       n.created_at AS decided_at, t.expires_at AS retry_expires_at, a.action::text AS action,
       decider.id AS decided_by_id, decider.type::text AS decided_by_type, decider.display_name AS decided_by_name,
       actor.id AS actor_id, actor.type::text AS actor_type, actor.display_name AS actor_name,
       res.id AS resource_id, coalesce(res.type::text, '')::text AS resource_type, res.display_name AS resource_name
FROM approvals.requester_notice n
JOIN approvals.approval a ON a.id = n.approval_id
JOIN registry.principal decider ON decider.id = a.decided_by_id
JOIN registry.principal actor ON actor.id = a.actor_id
LEFT JOIN registry.resource res ON res.id = a.resource_id
LEFT JOIN approvals.token t ON t.approval_id = a.id
WHERE n.sent_at IS NULL AND n.created_at > @since::timestamptz
  AND (a.status = 'denied' OR (a.status = 'approved' AND t.used_at IS NULL))
ORDER BY n.created_at, n.id;

-- name: SetTold :execrows
-- A notice the channel accepted, delivered or not, with the channel and its refs.
UPDATE approvals.requester_notice
SET channel = @channel::text, sent_at = @now::timestamptz,
    delivered_at = CASE WHEN @delivered::boolean THEN @now::timestamptz END, refs = @refs::jsonb
WHERE id = @id AND sent_at IS NULL;
```

An approval has at most one token, issued when it's approved, so the token join adds no rows. The recipient's identities come from `IdentitiesOf`, as a card's do.

`internal/teamsbot.Client` implements `Teller`, posting to `<url>/api/notify-requester` with the same token, timeout and error rules as `Send`. `cmd/registry/config.go` sets `notifier.Teller` beside `notifier.Sender`.

### Go: `internal/extmcp`

```diff
 	case policy.ResultPending:
-		reason := d.Reason + " Approval ID: " + d.ApprovalID.String()
+		reason := d.Reason
+		if onBehalfOf != nil {
+			reason += " " + toldReason
+		}
+		reason += " Approval ID: " + d.ApprovalID.String()
```

`toldReason` is "Auro Approvals will message you when it's decided." It names no vendor (ADR-009). `Approval ID:` stays last, because the intake agent tells pending from refused by it (`python/intake-agent/src/auro_intake_agent/mcp.py:23`).

### The bot: `POST /api/notify-requester`

On the private listener only, with the notify token, exactly as `/api/notify`. The body is a `RequesterNotice`, and the answer is a `CardDelivery`. A body that isn't one is 400 `invalid-notice`. The bot sends one Adaptive Card 1.5 with no actions to the person's one-to-one chat, through `Chat.send_card`, trying each identity under its tenant's issuer, as `/api/notify` does. It remembers each answer by `noticeId` until `decidedAt` plus 15 minutes, so a repeat sends nothing. Unconfigured, it answers 404, as the other routes do.

The text, built only from the notice:

| Status | Text |
|---|---|
| approved | **Jordan Blake approved** Applicant helper's request: Update a case. Nothing has happened yet. Ask Applicant helper again within 15 minutes. |
| denied | **Jordan Blake denied** Applicant helper's request: Update a case. Nothing was changed. |

The names are `decidedBy.displayName`, `actor.displayName` and `resource.displayName`, falling back to the action when there's no resource.

## Decisions

### 1. The notice is written when the approval is decided, not found by the notifier

The ticket suggests a notifier pass over decided approvals with no message yet. A pass like that would also find every approval decided before this change, and the seeded week's. AURO-158 (#412) seeds an approved update for Maya, so a reset could message her. Writing the row in `Decide`'s transaction means only a decision made through Auro gets a notice, and the decision and its notice commit together. Seeds never write `requester_notice`.

### 2. A notice is due for 15 minutes from the decision

After `RetryWindow`, asking again no longer works, so an approve notice is useless, and a late deny is noise. Both stop at `decided_at + RetryWindow`. A notice that never went stays unsent, which the row shows.

### 3. `Teller` beside `Sender`, not a second method on `Sender`

AURO-28's locked harness builds a `Notifier` with only a `Sender`, and counts the requests its stub gets for each approval. With `Teller` apart, that harness sends no notices, whatever its approvals hold. Its scene 4 also acts for nobody, so it's safe twice over.

### 4. Its own route on the bot

AURO-29's locked `test_not_a_card` wants 400 for anything on `/api/notify` that isn't a card. A second route keeps that true, and keeps each route's body one shape.

### 5. The bot writes the words

As with the card, the registry sends metadata and the bot turns it into text. Wording changes then stay in Python, and the contract carries no prose.

### 6. The pending sentence only when a person is named

ExtMcp already knows the person acted for. With nobody named, there's nobody to message, so the intake agent's reply doesn't change, and nor do its fixtures. The sentence goes before `Approval ID:`, never after.

It names "Auro Approvals" rather than a neutral "Auro", because that's the app the message arrives from in Maya's Teams, so she knows where to look. The cost is that the Authorizer's text assumes a channel it can't see ("I'm not sure about").

Only ExtMcp's reply says it. A pending decision on another way in that acts for a person also writes a notice, because the notice is written where approvals are decided, but its reply is unchanged. Demo 1 has no such pending beat.

### 7. Three sub PRs, two of them in parallel

The waiver on `develop` (#414) says the tech lead reviews "the sub PRs he writes", and groups 1 and 2 together come to about 700 hand-written lines, so they go as sub PRs that meet the 600-line check:

1. `AURO-163/mthahzan/NotifyRequester-Contract` (Thahsan, group 1): the contract, the migration, the queries and ExtMcp's sentence. About 250 lines.
2. `AURO-163/mthahzan/NotifyRequester-Registry` (Thahsan, group 2): `Decide`, the notices, the notifier pass and the client. About 500 lines.
3. `AURO-163/piyal/NotifyRequester-Bot` (Piyal, group 3), approved by Thahsan.

`-Contract` merges into the feature branch first. Then `-Registry` and `-Bot` are each cut from the feature branch and built at the same time, because the bot needs only the generated `RequesterNotice`. Group 4's docs go straight on the feature branch. The `approvals` check on the final PR then names the plan PR, `-Contract` and `-Registry`, as the waiver says.

## Data changes

- **Migration:** the table above, forward only, additive. `make migration-renumber` before the final PR.
- **Backfill:** none. Approvals decided before the migration get no notice.
- **Rollback:** the Down drops the table, and runs only after the registry is rolled back: a registry with this change and no table fails every `Decide` at `InsertNotice`. Rolling the registry back alone leaves the table unused, which is harmless.
- **No `updated_at`.** The row changes once, when it's sent, and `sent_at` records that, as `approvals.notification` does.
- **Seed:** no change. Neither `demo/northwind/seed.sql` nor AURO-158's rewrite writes the new table.

## Test strategy

Locked tests, written by Thahsan under the waiver once the plan merges, cover the scenarios not marked "(unit test)" or "(walkthrough)":

- **Approvals (Go, `tests/acceptance/auro-163-notify-requester/`):** deciding for Maya writes one notice; scene 4 writes none; a notifier with a `Teller` sends one `RequesterNotice` to a stub, retries a 500, stops after the window or once the token is used, and sends nothing without a `Teller`; the body holds no canary; the Authorizer can't read the table; nothing logged holds Maya's subject.
- **ExtMcp (Go):** the pending reason with and without a person.
- **The bot (Python):** the route's token, listener and body checks; Maya's message for approve and deny; a repeat sends once; an unreachable person is `delivered` false; the log canaries.

Unit tests: the notifier's backoff for notices, a teller without a sender, a failed card pass, the client's error mapping, the message builder's fallbacks.

Walkthrough on UAT: Jordan approves, Maya gets the message in Teams within about 10 s, asks again, and an `allow` is recorded with `approval` true. Then a deny.

## Non-functional requirements

- **Performance:** one more indexed read and one update per notice each tick. No change to the request path's latency: ExtMcp appends a constant.
- **Security:** the same notify token and private listener as the card. The recipient comes from the registry's identities, never from a request. The bot never decides anything from a notice.
- **Privacy:** metadata only (ADR-022). The approver's name goes to the requester, the way the requester's name already goes to the approver. No note, no arguments, no identity in any log.
- **Accessibility:** plain text in one `TextBlock`, with the outcome in bold, so a screen reader reads it in order.

## Rollout and rollback

- Registry, Authorizer and bot ship in the same release, from the feature branch's final PR, into the next UAT cut after the freeze.
- If the registry runs ahead of the bot, `/api/notify-requester` answers 404. The notifier backs off and retries until the window ends, logs `approvals.tell_failed` with status 404, and nothing else breaks.
- Rollback: redeploy the previous release. Unsent notices stay in the table. Never run the migration's Down while this registry is running.
- Nothing reaches `develop` in part. The final PR squash-merges the whole feature branch, so if `-Bot` isn't merged into it by Thu 26 Nov, midday, none of this ships for Demo 1, and the pending beat stays as it is today, with Maya told on stage to ask again. Shipping groups 1 and 2 alone would promise a message nobody sends.
- UAT needs Auro Approvals installed for Maya by hand, as Jordan's was (`docs/DEPLOYMENT.md:583`). After the demo, it's removed with Jordan's.

## Observability

- Registry: `approvals.told` (notice id, approval id, delivered), `approvals.tell_failed` (notice id, retry in, status or error kind). Never the recipient or the text.
- Bot: `teams_bot.notify_requester` (notice id, delivered, repeat), `teams_bot.notify_requester_refused` (reason), `teams_bot.notify_requester_failed` (error kind).
- `cmd/registry/README.md`'s table of the notifier's events gains the two registry lines, and its note that "a tick writes both tables" names the third.

**How we'd know within an hour.** On UAT after a deploy, and after each rehearsal, this query should return no rows:

```sql
SELECT n.id, n.sent_at IS NULL AS unsent, n.delivered_at IS NULL AS undelivered
FROM approvals.requester_notice n
WHERE n.created_at > now() - interval '1 hour' AND n.created_at < now() - interval '1 minute'
  AND ((n.sent_at IS NOT NULL AND n.delivered_at IS NULL)
       OR (n.sent_at IS NULL
           AND NOT EXISTS (SELECT 1 FROM approvals.token t
                           WHERE t.approval_id = n.approval_id AND t.used_at IS NOT NULL
                             AND t.used_at < n.created_at + interval '15 seconds')));
```

An approved notice whose token was used before it could go out is left unsent on purpose ("already asked again"), so the query leaves it out. What counts is how soon a working notifier first reads the notice, because a send the bot accepts sets `sent_at` whatever the token does. `Run` waits 3 seconds after each tick ends (`notifier.go:83-90`), so on a quiet notifier the first `DueNotices` read comes about 3 seconds after the decision, plus any sends already in that tick and the card sends at the start of the next, each up to 10 seconds (`sendWithin`). So on UAT, a token used within 15 seconds of the decision means Maya asked again before her message could arrive. A tick with two slow sends can still push past 15 seconds, and then a working system shows a row. That's rare, and Teams that slow is worth a look anyway. A token used later, on a notice that's still unsent, means the message never came and she asked anyway, so the query reports it. Unsent with `approvals.tell_failed` in the registry's log means the bot is down or older than the registry. Sent but undelivered means Teams can't reach the person: the app isn't installed for them.

No rows means the messages went out only if the registry's log also has no `approvals.tell_failed` for that hour. If the bot is down and Maya asks again within 15 seconds anyway, her used token hides the notice from the query, as it would with any cut-off. The log still shows it, and so does task 4.3's watched walkthrough.

## Risks

- **The Applicant helper may not repeat the new sentence.** Copilot Studio's model rewrites tool errors. Piyal checks it on UAT and, if needed, adds a line to the agent's instructions (tasks.md, 4.2).
- **Maya may not have Auro Approvals.** Then Teams answers `not-installed`, the notice is recorded undelivered, and Maya hears nothing. Install it and check before the dry run.
- **Asking again with other arguments still runs.** The approval doesn't bind arguments until AURO-130. Unchanged by this plan, but the message makes asking again more likely.
- **Two days to the freeze.** If `-Bot` isn't on the feature branch by Thu 26 Nov, midday, the whole change waits until after the demo (Rollout), and the beat stays as today's: Maya is told on stage to ask again.
- **AURO-162 lands the same day, in the same files.** Its tasks 2.1 and 3.1 add `CountPending` and change `Reader.List` in `internal/approvals/queries.sql`, which regenerates `internal/approvals/internal/queries/queries.sql.go`, and its task 1.3 changes `cmd/registry/config.go`. `make generate` runs sqlc too. Whoever lands on `develop` second merges `develop`, keeps both sets of queries, reruns `make generate`, and never merges generated files by hand.
- **Other plans in flight.** AURO-123 (Kasun) runs `demo/northwind/WALKTHROUGH.md` and `docs/DEPLOYMENT.md`, which group 4 edits, and its acceptance run will deploy this change's migration, so Kasun hears of it before the cut (tasks.md, 0.4). AURO-158 (#412) edits other parts of `docs/DEPLOYMENT.md`, and its seed writes no `requester_notice`. AURO-149 edits `internal/extmcp/extmcp.go` and AURO-148 edits `internal/approvals/queries.sql`, both after the demo, so they rebase onto this. #407 (AURO-122, open into `develop`) rewrites `demo/northwind/WALKTHROUGH.md:208`, the line just above the "Pending, then approve" step that task 4.3 edits, so whichever lands second resolves the conflict.
- **Maya retries before her message arrives.** Her retry uses the token, so "ask again" would send her into a new approval. `DueNotices` skips an approved notice whose token is used, so she isn't told to.

## Stop and amend, specific to this plan

- Any change to `ApprovalCard`, `/api/notify`, or the AURO-28 or AURO-29 locked suites.
- Sending anything beyond the `RequesterNotice` fields, or any note or argument.
- A notice for an approval with no person, or for any status but approved and denied.

## I'm not sure about

Thahsan picked these on 24 Nov from the prompts plan-draft offered.

- **The pending text may over-promise.** ExtMcp says "Auro Approvals will message you" whenever a person is named. On a deployment with no bot, or where the person doesn't have the app, no message comes.
- **The agent may not relay it.** Copilot Studio rewrites tool errors, so the Applicant helper may drop the new sentence before Maya sees it (tasks.md, 4.2).
- **"Within 15 minutes" or a clock time.** The message counts from the decision. A local clock time, through the Adaptive Card's `TIME()` function, would be exact, but hasn't been tried in Teams here.
- **The approver's name goes to the requester.** Fine for the demo, but it may not suit every client's privacy posture.
