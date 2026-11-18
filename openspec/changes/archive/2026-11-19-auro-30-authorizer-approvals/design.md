# Design: AURO-30 the Authorizer's approvals

## Context

- **AURO-18's interface:** `internal/authorizer` declares `Approvals` (`Check`, `Consume`, `Open`), and `Decide` answers `unavailable` when it's nil. A token is checked before anything is evaluated and used up in the allow row's transaction. But `Open` runs before the pending row is written, outside its transaction (#271, F1).
- **AURO-28 (on `develop` since #326, 17 Nov):** `approvals.Open(ctx, tx, Opening)` writes the approval and its pool in the caller's transaction, or returns `ErrNoApprovers` and writes nothing. `approvals.Opening` takes resolved ids, and the caller mints the approval's id. Approving inserts one `approvals.token` row, with `token_hash` set to `TokenHash(approval id)` and `expires_at` 15 minutes on.
- **ADR-032:** a retry names its approval id in `x-auro-approval-token`. A retry with no header uses an approval only when exactly one fits. An approval binds the actor, the person acted for, the action and the resource, never the arguments.
- **AURO-67's grants:** `auro_authorizer` selects `approvals.approval` and `approvals.token`, and updates only the token's `used_at` and `used_by_decision_id`. A trigger refuses any update to a used token.
- **Both gateway checks already carry the token.** `extauthz` reads `x-auro-approval-token`, and `extmcp` reads `auro_approval_token` from `metadata_context`. Each strips the header on an allow and never echoes it. A pending answer carries `approval_id` to the caller in both.

```
gateway ── Decide(r) ──► Authorizer
                          │ token?  Check(token, r)            read-only, by TokenHash
                          │ no token, gate pending? Find(r)    read-only: one approved, or one waiting
                          │ Evaluate(r, approved)
                          ▼
                 decisionlog.Append(rec, before)   one transaction
                          │ resolve ids (observe principals, keys)
                          │ before(tx, ids):  Open(...)   on pending
                          │                   Consume(...) on an approved allow
                          ▼ insert decisions.decision
```

## Interfaces

No `.proto` or TypeSpec changes. The Go interfaces change as below.

### `internal/decisionlog`

```diff
+// Resolved is the ids a row names, as Append found them in its transaction:
+// the actor and the person acted for observed, the rest looked up by key.
+type Resolved struct {
+	Actor         uuid.UUID
+	OnBehalfOf    *uuid.UUID
+	Resource      *uuid.UUID // nil when the registry holds no such resource
+	WinningRule   *uuid.UUID // nil when no rule decided
+	WinningPolicy *uuid.UUID
+}
+
+// Bound is who and what a request names, read without writing anything. An
+// actor or person the registry hasn't seen is nil. A request that names a
+// person nil here binds to nothing, never to "no person": Check and Find test
+// for it before any query.
+type Bound struct {
+	Actor      *uuid.UUID
+	OnBehalfOf *uuid.UUID
+	Resource   *uuid.UUID
+}
+
+// Lookup finds r's ids as resolve would, read-only: it never observes a
+// principal. db is a pool or a transaction.
+func Lookup(ctx context.Context, db registry.DB, r policy.Request) (Bound, error)

-func (w *Writer) Append(ctx context.Context, rec Record, before func(pgx.Tx) error) error
+// Append resolves rec's ids, then runs before with them, then inserts the row,
+// all in one transaction. before's error rolls everything back, and Append
+// returns it wrapped, so errors.Is sees through.
+func (w *Writer) Append(ctx context.Context, rec Record, before func(pgx.Tx, Resolved) error) error
```

`build` splits into `resolve`, which observes principals and looks keys up, and the row. `Lookup` shares `lookUp`'s keys, including a tool's connector and name, and finds principals through `registry.FindPrincipal`. `Queue` calls `Append` with `nil`, as today.

### `internal/registry`

```diff
+// DB is a pool or a transaction: the three methods sqlc's DBTX has.
+type DB interface {
+	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
+	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
+	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
+}
+
+// FindPrincipal is whoever holds issuer and subject, whatever their type or
+// status, read only. found is false when nobody does.
+func FindPrincipal(ctx context.Context, db DB, issuer, subject string) (id uuid.UUID, found bool, err error)
```

`ObservePrincipal`'s two reads call `FindPrincipal`, so the two can't drift. Both key on issuer and subject only, never the type. That matters because `extauthz` and `extmcp` always send the actor as `agent`, while the seed holds the Applicant helper as a `vendor_agent`. A lookup by type would find nobody, and no retry would ever match.

### `internal/authorizer`

```diff
 type Log interface {
-	Append(ctx context.Context, rec decisionlog.Record, before func(pgx.Tx) error) error
+	Append(ctx context.Context, rec decisionlog.Record, before func(pgx.Tx, decisionlog.Resolved) error) error
 }

-// Approvals is ADR-024 as Decide uses it. ...
+// Approvals is ADR-024, as ADR-032 amends it, as Decide uses it. Every method
+// takes the decision's clock reading, at.
 type Approvals interface {
-	Check(ctx context.Context, token policy.Token, r policy.Request) (approval uuid.UUID, err error)
-	Consume(ctx context.Context, tx pgx.Tx, token policy.Token, decision uuid.UUID) error
-	Open(ctx context.Context, o Opening) (approval uuid.UUID, err error)
+	// Check returns the approval a retry's token names, when it is approved,
+	// its token is live at at, and it binds r's actor, person, action and
+	// resource. It consumes nothing. Anything else is ErrTokenInvalid.
+	Check(ctx context.Context, token policy.Token, r policy.Request, at time.Time) (approval uuid.UUID, err error)
+	// Find is what a gate-held request with no token can use: the approved
+	// approvals Check would accept, and one still waiting for an answer.
+	Find(ctx context.Context, r policy.Request, at time.Time) (Fit, error)
+	// Consume marks approval's live token used by decision, in tx, the allow
+	// row's transaction. It checks the binding again against ids. A token
+	// already used, expired, or bound to something else is ErrTokenInvalid.
+	Consume(ctx context.Context, tx pgx.Tx, ids decisionlog.Resolved, a policy.Action, approval, decision uuid.UUID, at time.Time) error
+	// Open opens o in tx, the pending row's transaction. A gate with nobody
+	// left to decide is ErrNoApprovers, and writes nothing.
+	Open(ctx context.Context, tx pgx.Tx, ids decisionlog.Resolved, o Opening) error
 }

+// Fit is what Find saw for r.
+type Fit struct {
+	Approved  int       // approved approvals with a live token that bind r, counted up to 2
+	Approval  uuid.UUID // the one, when Approved is 1
+	Waiting   uuid.UUID // when Approved isn't 1: the newest pending, unexpired approval that binds r, or zero
+}
+
+// ErrNoApprovers is what Approvals.Open returns for a gate with nobody left to
+// decide.
+var ErrNoApprovers = errors.New("authorizer: nobody can decide this approval")

 type Opening struct {
-	Request   policy.Request
-	Decision  policy.Decision // its ID is the approval's pending_decision_id
-	Approvers string
-	Expires   time.Duration
+	ID        uuid.UUID       // minted by Decide as a UUIDv7
+	At        time.Time       // requested_at
+	Action    policy.Action
+	Decision  policy.Decision // pending; its ID is pending_decision_id, its Reason the card's
+	Approvers string          // the gate's @approvers
+	Expires   time.Duration   // the gate's @expires
 }
```

Causes `authorizer.unavailable` gains: `no_gate` (a pending answer with no approvers or expiry) and `no_approvers`.

### `internal/approvals`

```go
// Retries is authorizer.Approvals, over a pool whose login holds
// auro_authorizer.
type Retries struct{ pool *pgxpool.Pool }

func NewRetries(pool *pgxpool.Pool) *Retries

func (r *Retries) Check(ctx context.Context, token policy.Token, req policy.Request, at time.Time) (uuid.UUID, error)
func (r *Retries) Find(ctx context.Context, req policy.Request, at time.Time) (authorizer.Fit, error)
func (r *Retries) Consume(ctx context.Context, tx pgx.Tx, ids decisionlog.Resolved, a policy.Action, approval, decision uuid.UUID, at time.Time) error
func (r *Retries) Open(ctx context.Context, tx pgx.Tx, ids decisionlog.Resolved, o authorizer.Opening) error
```

- `Check` takes only a token of exactly 36 characters that `uuid.Parse` accepts, so the `urn:uuid:` and braced forms are refused, and either case works. It hashes the parsed id, because `TokenHash` hashes `String()`, which is lower case. Anything else is `ErrTokenInvalid`, with no query. It then runs `Lookup` on the pool. These are `ErrTokenInvalid` with no further query:
  - an actor `Lookup` didn't find
  - a request with no resource, or one `Lookup` didn't find
  - a request that names a person `Lookup` didn't find

  Otherwise it runs `LiveApproval`.
- `Find` runs `Lookup`, and returns an empty `Fit` for the same three cases. Otherwise it runs `FittingApprovals` with `LIMIT 2`, then `WaitingApproval` only when that didn't find exactly one.
- `Consume` runs `UseToken`. Zero rows is `ErrTokenInvalid`.
- `Open` maps to AURO-28's `approvals.Opening`: `PendingDecisionID` from `o.Decision.ID`, `RuleID` and `PolicyID` from `ids.WinningRule` and `ids.WinningPolicy`, `ResourceID` from `ids.Resource`, and `ApplyID` and `Reason` from the decision. A nil rule, policy or resource is an error, so `Decide` answers `unavailable` with cause `write_failed`. An approval with no resource could never match a retry, and would only send Jordan a card nobody can use. In practice it can't happen: an unknown resource is a deny with `unknown_resource` before any gate runs. It maps `ErrNoApprovers` to `authorizer.ErrNoApprovers`.

The four queries, in `internal/approvals/queries.sql`:

```sql
-- name: LiveApproval :one
-- The approved approval a retry names, while its token is live, bound to the
-- request. One indexed read by token_hash.
SELECT a.id FROM approvals.token t JOIN approvals.approval a ON a.id = t.approval_id
WHERE t.token_hash = @token_hash AND t.used_at IS NULL AND t.expires_at > @at
  AND a.status = 'approved' AND a.actor_id = @actor_id
  AND a.on_behalf_of_id IS NOT DISTINCT FROM sqlc.narg('on_behalf_of_id')::uuid
  AND a.action = CAST(@action::text AS vocab.action) AND a.resource_id = @resource_id;

-- name: FittingApprovals :many
-- The same, with no token named. Two rows are enough to know it's ambiguous.
SELECT a.id FROM approvals.approval a JOIN approvals.token t ON t.approval_id = a.id
WHERE t.used_at IS NULL AND t.expires_at > @at AND a.status = 'approved'
  AND a.actor_id = @actor_id
  AND a.on_behalf_of_id IS NOT DISTINCT FROM sqlc.narg('on_behalf_of_id')::uuid
  AND a.action = CAST(@action::text AS vocab.action) AND a.resource_id = @resource_id
ORDER BY a.id LIMIT 2;

-- name: WaitingApproval :one
-- The newest approval still waiting for an answer that binds the request, so a
-- call held again before anyone answers reuses it rather than open another.
SELECT a.id FROM approvals.approval a
WHERE a.status = 'pending' AND a.expires_at > @at
  AND a.actor_id = @actor_id
  AND a.on_behalf_of_id IS NOT DISTINCT FROM sqlc.narg('on_behalf_of_id')::uuid
  AND a.action = CAST(@action::text AS vocab.action) AND a.resource_id = @resource_id
ORDER BY a.requested_at DESC, a.id DESC LIMIT 1;

-- name: UseToken :execrows
-- Single use: a second retry blocks on the row lock, then finds used_at set and
-- matches nothing, so the trigger never fires.
UPDATE approvals.token t SET used_at = @at, used_by_decision_id = @decision_id
FROM approvals.approval a
WHERE a.id = t.approval_id AND t.approval_id = @approval_id
  AND t.used_at IS NULL AND t.expires_at > @at AND a.status = 'approved'
  AND a.actor_id = @actor_id
  AND a.on_behalf_of_id IS NOT DISTINCT FROM sqlc.narg('on_behalf_of_id')::uuid
  AND a.action = CAST(@action::text AS vocab.action) AND a.resource_id = @resource_id;
```

### `cmd/authorizer`

- `run` sets `Approvals: approvals.NewRetries(pool)`.
- `snapshotRuleset.Evaluate` keeps `Approval`'s `ok`. When it's false, `Approvers` and `Expires` stay zero, and `Decide` answers `unavailable` with cause `no_gate`.

### `Decide`, in order

Two evaluations are kept apart. `first` is the evaluation before any match, and `ev` is the one being answered.

1. Validate, check the rules and the log, as today.
2. **A token** (gateway only, as `Validate` already requires). `Check`. Accepted: `approved` is true, and `how` is `named`. `ErrTokenInvalid`: a recorded deny with `approval_invalid`, not evaluated, as today. Any other error: `unavailable`, cause `approval_failed`.
3. `first = Evaluate(r, approved)`, and `ev = first`.
4. **While `ev` is pending:**
   1. No approvers or expiry: `unavailable`, cause `no_gate`.
   2. Not the gateway: record `pending` with no approval id. A hook row is queued as today. Go to step 6.
   3. The gateway, with `Approvals` nil: `unavailable`, cause `no_approvals`, as today.
   4. The gateway, with no token and no match yet: `Find`. An error: `unavailable`, cause `approval_failed`.
      - **One approved fit:** `approved` is true, `how` is `matched`, `ev = Evaluate(r, true)`, and go back to step 4 with that `ev`. From here on the request is decided as a named retry would be. If `ev` is still pending (a second gate), 4.4 doesn't run again, and 4.5 opens an approval under that gate. If it's a deny, step 5 records it.
      - **Two or more approved fits:** log `authorizer.approval_ambiguous`.
      - **Two or more approved fits, or none, with one waiting:** put the waiting approval's id on the decision, with `before` nil, and log `authorizer.approval_reused`. Nothing is opened, and the row records `pending` with that approval. Go to step 6.
      - **Two or more approved fits, or none, with none waiting:** go on to 4.5.
   5. Mint the approval id, put it on the decision, and set `before` to `Open` with `ev`'s gate, approvers and expiry.
5. **After step 4:**
   - **An approved allow:** set the decision's approval id, and set `before` to `Consume`.
   - **An approved deny:** record it with no approval id, leaving the token unused.
6. `Append`.
7. **If the error wraps `ErrTokenInvalid`,** the retry lost its race. Log `authorizer.approval_raced`. Check `ctx.Err()` first, and if it's set: `unavailable`, cause `cancelled`. Then, once, with a newly minted decision id:
   - **Named:** record a deny with `approval_invalid`, with `before` nil.
   - **Matched:** go to step 4.5 with `first`, the evaluation that the gate held, not the approved one. The new approval opens under `first`'s gate, approvers and expiry. It doesn't look for a waiting approval, because `Find` didn't fetch one on this path. If this second `Append` fails, it's answered under the rules below, with no third try.
8. **Any other error:**
   - Wraps `ErrNoApprovers`: `unavailable`, cause `no_approvers`.
   - Otherwise: `unavailable`, cause `write_failed`, as today.

T is one reading, `rec.At`, taken before step 2. `Check`, `Find`, `Consume` and `Open` all get it, so a token that expires between the check and the use can't pass one and fail the other.

## Decisions

### 1. Open and Consume run inside Append's transaction, with Append's ids

**Why:** the approval and its pending row commit together or not at all (#271, F1 point 1, and ADR-032). `decisions.decision.approval_id` references `approvals.approval`, so the approval has to be inserted first, in `before`. Handing `before` the ids `Append` resolved means the approval and the row name the same principals, resource and rule. Nobody resolves them a second way.

**Rejected:** having `Open` resolve its own ids. That duplicates `build`'s rules for tool resources, and a second resolution could disagree with the row.

### 2. Check and Find resolve read-only, and Consume checks the binding again

**Why:** `approved` has to be known before evaluating, which is before `Append` starts its transaction. `Lookup` never observes, so a check adds no principal before the row does. It finds principals exactly as `ObservePrincipal` does, through `registry.FindPrincipal`, by issuer and subject, so a check and its row always name the same principal. `Consume` repeats the binding against the ids the row records, in the same conditional update that uses the token. So nothing a `Check` saw can change between the check and the allow.

### 3. Find is asked only after a gateway gate answers pending

**Why:** it keeps the extra read off every other call. A request with no token that a gate doesn't hold needs no approval.

### 4. A lost race is answered, not `unavailable`

**Why:** a named retry whose token was just used is exactly what `approval_invalid` means. A matched retry that lost has no approval left to use, so it's pending like any other. Each costs a second transaction, only on that path.

### 5. Pending on the hook and Connect opens nothing

**Why:** ADR-024 keeps approvals to the gateway, and the hook "can only allow or block". An approval there would send Jordan a card nobody can use. The row still records `pending` and its rule, so evidence shows the gate held.

### 6. Two or more approved fits leave the call pending

**Why:** ADR-032 leaves an ambiguous retry pending. Every pending answer on the gateway carries an approval id, which `extauthz` and `extmcp` send back. So it reuses a waiting approval if there is one (decision 9), and otherwise opens one, as any gateway pending does.

### 7. The approval id isn't secret, and the token as sent never prints

**Choice:**
- Rows and log lines may carry an approval's id.
- `policy.Request.ApprovalToken` still never prints, logs or is stored. A value that isn't an approval's id, such as a canary or a guess, appears nowhere.
- Two current requirements change wording to match: "Every decision is recorded" now says "no approval token as sent", and so does "The Authorizer's logs carry no content".

**Why:** ADR-032 says the id isn't a secret, because the binding to the actor and the request is what protects an approval. The rest of the system already treats it that way: AURO-28 logs `approval_id` on `approvals.decided`, `extmcp` puts it in a pending call's reason, and every decision row carries it. Hiding it only in the Authorizer's lines would make them harder to follow and protect nothing.

**Rejected:** treating the id as secret everywhere. That contradicts ADR-032, and would mean amending AURO-28 and AURO-25.

### 8. Foundations first, then the approvals side

**Why:** groups 1 and 2 touch only `internal/decisionlog`, `internal/registry`, `internal/authorizer` and `cmd/authorizer/rules.go`, and run against fakes. Group 3 builds on `approvals.Open`, which is on `develop` since AURO-28's #326. So nothing outside this change holds any group back, and only the walkthrough waits, for AURO-107 and AURO-114.

### 9. A call held again before anyone answers reuses the waiting approval

**Choice:** a gateway call with no token that a gate holds, and that no single approved approval fits, answers with the newest pending, unexpired approval that binds the same actor, person, action and resource, if one exists. It writes a pending row carrying that approval's id, and opens nothing. Thahsan decided this on 17 Nov, on #335.

**Why:** Copilot Studio can't send the header, so every Demo 1 retry depends on `Find`. If Maya asks again, or the model retries before Jordan answers, a second approval would mean a second card. If Jordan then approved both, every retry would see two fits and stay pending until a token lapsed, 15 minutes later: a stuck beat on stage. Reusing the approval keeps Jordan to one card.

**Limits:**
- Two calls that both find nothing waiting, at the same moment, can still open two approvals. That's rare, and the rehearsal has Jordan approve one card.
- An approval that's decided or expires between `Find` and the row still has the row point at it. A later retry finds it approved and uses it, or finds it denied or expired and opens a new one.
- The waiting approval may have been opened under another gate on the same binding. No pack has two such gates (Risks, and AURO-142).

## Data changes

None. AURO-67's grants already cover `Check`, `Find` and `Consume`. AURO-28's migration covers `Open`.

## Test strategy

**The specs' fixtures.** Every `authorizer-server` scenario in this change uses these:

- **Scene 4's request:** what `extmcp` sends for the demo's `update_case` call. Gateway, `decision`, signed. The actor has type `agent` (as `extmcp` always sends it) and the Applicant helper's issuer and subject, whose seeded principal is a `vendor_agent`. The person is Maya Chen. The action is `call`, the resource is the tool with connector `case-system` and name `update_case`, and there's no approval token. AURO-107's `case-updates-need-approval` gates exactly this, with approvers `finance-leads`, whose one member is Jordan Blake.
- **The tool's rows:** AURO-107's seed adds resource `case-system.update-case` and its `registry.tool` row. Until AURO-107 is on `develop`, a test inserts both as that seed does, with `ON CONFLICT DO NOTHING`, so the test still passes once the seed has them.
- **An approved approval:** an `approvals.approval` row with status `approved`, the Applicant helper as actor, Maya Chen as the person, action `call` and resource `case-system.update-case`. It has one `approvals.token` row with `token_hash` `TokenHash(id)`, `expires_at` 15 minutes after T, and `used_at` null, inserted as `auro_registry`, as AURO-28's approve leaves it.
- **The seed's own pending approval** is the intake agent's `write` on the system `case-system`, with no person. It binds none of these requests, so nothing reuses it.
- **T** is the decision's clock reading.
- **Where they run:** every scenario not marked "(unit test)" runs on `dbtest` with the seed, as `auro_authorizer`.

The `gateway-decisions` scenario keeps its name, "an approval token, before approvals exist", because a MODIFIED block can't rename a scenario. Only its answer changes.

**Locked tests,** written by `/tests-from-plan` from the scenarios in `specs/`:

- `internal/approvals` against `dbtest` with the seed, as `auro_authorizer` through `PoolAs`. Approval and token rows are inserted directly, as the registry would leave them, so the tests need neither AURO-28's approve nor AURO-107's gate. They cover `Check`, `Find`, `Consume`, and `Open` inside the row's transaction.
- `authorizer.Service` with `decisionlog.Writer`, `approvals.Retries` and fake rules, on `dbtest`. They cover the pending row and its approval, a named retry, a matched retry, a race lost each way, `no_approvers`, and the hook and Connect.
- **Forcing the race.** Two concurrent `Decide` calls can still run one after the other, and then the second simply fails `Check` or finds nothing, so the lost-race path never runs. So the race scenarios wrap the real writer in a log that holds each round's first two `before` calls until both have arrived. By then both calls have passed `Check` or `Find`. Each then calls the real `Consume`: one updates the token, and the other waits on its row lock, then matches nothing. Any later call in the round passes straight through, so the loser's second write isn't held. The scenarios also require `authorizer.approval_raced` once per round, which only the lost-race path logs.

Unit tests cover `Decide`'s order against fakes, `rules.go`'s missing gate, `Lookup` and `Append`'s ids.

**Walkthrough (laptop),** once AURO-107 and AURO-114 are on `develop`:

1. `make up`, `make db-reset`.
2. The intake agent calls `update_case` through the MCP route. `case-updates-need-approval` holds it pending, with an approval id.
3. Jordan approves it, with AURO-132's Approve button if it has landed, or otherwise through `POST /api/v1/approvals/{id}/approve` with a console session.
4. The agent retries with `x-auro-approval-token: <id>`. The stub case system gets the call.
5. It retries again. That's a 403 `approval_invalid`.
6. The intake agent calls `update_case` twice before anyone answers. Both are pending with the same approval id, and the inbox shows one approval.
7. Jordan approves it, and the intake agent retries with no header. The stub case system gets the call, through the same `Find` path as Copilot Studio's retry. The laptop realm has no client that can issue the Applicant helper a token acting for Maya, so the person binding is covered by the locked tests on `dbtest` instead.
8. SQL: the pending row's `approval_id` is the approval, the approval's `pending_decision_id` is the row, the token's `used_by_decision_id` is the allow row, and the allow row's `approval_id` is the approval.

**Not here:** the Teams round trip and UAT are AURO-29's and the demo rehearsal's.

## Non-functional requirements

- **Performance:** a token adds one indexed read before evaluating, and one update in the allow's transaction. A pending gateway call with no token adds `Lookup` and `FittingApprovals`, and `WaitingApproval` when no single approved approval fits. Everything else adds nothing. All of it sits within the gateway's 450 ms.
- **Security:**
  - An approval is used once, only by the actor, person, action and resource it binds, and only within 15 minutes of approval.
  - Binding is checked twice, the second time atomically with the use.
  - A malformed token costs no query.
  - Retries run only through the gateway.
  - The token never prints (`policy.Token`).
- **Privacy:** no new content is stored or logged. Rows and log lines hold ids, never arguments (ADR-022).
- **Accessibility:** N/A, no UI.

## Rollout and rollback

Nothing deploys automatically. The registry needs AURO-28 for a token to exist, and until someone approves, every gateway gate answers pending where it answered `unavailable`. Rolling back is a revert. The approvals left open stay in the inbox and expire on the registry's tick.

## Observability

| Line | When | Fields |
|---|---|---|
| `authorizer.decided` | Every decision, as today | Adds `approved` (`named`, `matched` or absent) and `approval_id` when there is one |
| `authorizer.approval_ambiguous` | `Find` saw two or more fits | `decision_id`, `fits` |
| `authorizer.approval_raced` | `Consume` found the token used | `decision_id`, `approval_id`, `named` |
| `authorizer.approval_reused` | A held call reused a waiting approval | `decision_id`, `approval_id` |
| `authorizer.unavailable` | As today | New causes `no_gate` and `no_approvers` |

**Within an hour:** this query counts approvals someone granted that no retry used. On a demo day it should be zero, and anything above it means the retry path is broken:

```sql
SELECT count(*) FROM approvals.token
WHERE used_at IS NULL AND expires_at < now() AND expires_at > now() - interval '1 hour';
```

Alongside it, watch the counts of:
- `approval_invalid` denies
- `authorizer.approval_raced`
- `no_gate` and `no_approvers` in `authorizer.unavailable`

## Risks

- **Four groups, the locked tests and the walkthrough in six working days.** High. From Wed 18 to the freeze on Thu 26 Nov, with Poya on Tue 24 Nov off, and the final PR is due Wed 25 Nov.
- **The race loser's second transaction** runs inside the gateway's 450 ms. Medium. It happens only when two retries race for one token.
- **AURO-107's gate isn't on `develop` for the walkthrough.** Medium. The locked tests don't depend on it, but the walkthrough does.
- **An approved retry with different arguments.** Accepted (ADR-032). `arguments_hmac`, through AURO-114, makes it visible.
- **An approval lifts every gate on its request.** Accepted for Demo 1 on 17 Nov. An approval binds the actor, person, action and resource, not the rule, so `approved` true lifts every pending gate on that request. The binding already keeps the two Northwind gates apart: `case-updates-need-approval` is a `call` on the tool `case-system.update-case`, and `case-writes-need-approval` is a `write` on the system `case-system`. So an approval opened for one can never be presented for the other. The real gap is two gates on the same actor, person, action and resource, and no pack has that. AURO-142 binds the approval to its gate after the demo: `Decide` evaluates once with `approved` false to find the gate, and `Check`, `Find`, `Consume` and `WaitingApproval` match `a.rule_id` against it.
- **Two approved fits on stage.** Low, with decision 9. The rehearsal has Jordan approve only one card. #347's review found that any two overlapping held calls open two approvals, not only rare ones. AURO-148 opens one.
- **The hook must treat `pending` as a block.** Medium, for AURO-77. Until now no hook request could get `pending`, because a nil `Approvals` made every gate `unavailable`. After this change the hook gets a recorded `pending` with no approval (decision 5). `cmd/hooks` on `develop` doesn't call `Decide` yet. Whatever builds it must block on `pending`, and on any result it doesn't recognise, as AURO-76's follow-up already asks of `authorizerclient`. **Superseded in the final PR's review (#347):** this doesn't arise, because a gate off the gateway is already a `deny` with `approval_required` (`deviations.md`).

## Stop and amend, specific to this plan

- `approvals.Open` or `approvals.Opening` changes on `develop` from what #326 merged.
- Anything that needs a grant beyond AURO-67's and AURO-28's.
- A change to `auro.authorizer.v1`, `extauthz` or `extmcp`.

## Alternatives considered

- **Open through a registry API:** rejected by ADR-032.
- **Check the binding only in `Consume`:** rejected. A token for another request would then be evaluated as approved before failing, and its deny wouldn't say `approval_invalid` from the start.
- **Ask `Find` on every request with no token:** rejected for the read it adds to every call.
- **Answer `unavailable` to a race loser:** rejected. It hides a used token as an outage.

## I'm not sure about

Thahsan named four on 17 Nov. On #335 he accepted the first for Demo 1, which is now under Risks, and settled the fourth by ADR-008, which is now under the proposal's Clashes. Two remain:

1. **The second write when a retry loses a race.** The loser's transaction rolls back and `Decide` writes again, a deny or a new pending. That's two transactions inside the gateway's 450 ms.
2. **Ids resolved twice on a retry.** `Check` and `Find` resolve read-only before evaluating, and `Consume` checks against the ids `Append` resolved. That's one more read on a retry, and two resolutions that have to agree.
