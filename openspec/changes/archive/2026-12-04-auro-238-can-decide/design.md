# Design: AURO-238 canDecide and the approver group on ApprovalSummary

## Context

An approval's pool is written once, by `Open` in the Authorizer's pending-decision transaction (ADR-032). `InsertPool` adds every active person in the gate's `@approvers` group, less the actor and the person acted for. `Decide` locks the approval, checks the status and expiry, then checks `IsApprover`: the principal is in `approvals.approver` for that approval and is still an active person. It answers 403 `not-an-approver` if not.

So "can this person decide it" has one answer today, but only `Decide` works it out. This change works out the same answer when an approval is read, for the person reading it, and stores the group the pool came from so the console can name it.

`ApprovalSummary` is built in one place, `approvalSummary` in `internal/api/approvals.go`, from `approvals.Summary`. It's read by `Reader.List` (the inbox), `Reader.Get` (the decision detail, and `Decide`'s read-back for both approve routes).

## Interfaces

### Contract: `api/typespec/console.tsp`

```diff
 model RuleRef {
   id: uuid;
   key: string;
   description?: string;
 }

+/** A registry group, by its key and display name. */
+model GroupRef {
+  id: uuid;
+  key: string;
+  displayName?: string;
+}
+
 model ApprovalSummary {
   id: uuid;
   status: ApprovalStatus;
   requestedAt: utcDateTime;
   expiresAt: utcDateTime;
   decidedAt?: utcDateTime;
   decidedBy?: PrincipalRef;
   actor: PrincipalRef;
   onBehalfOf?: PrincipalRef;
   action: Action;
   resource?: ResourceRef;
   rule?: RuleRef;
   policy?: PolicyRef;
   pendingDecisionId?: uuid;
+
+  /**
+   * The gate's @approvers group, whose active people, less the actor and the
+   * person acted for, made up the pool when the approval opened. Absent on an
+   * approval opened before AURO-238.
+   */
+  approverGroup?: GroupRef;
+
+  /**
+   * Whether the person who asked can decide it now: it's pending, expiresAt
+   * is after now, and they're an active person in its pool. A hint for
+   * what to show. Approve and deny still check, and answer 403
+   * not-an-approver or 409 if it no longer holds.
+   */
+  canDecide: boolean;
 }
```

`v1` only grows. `canDecide` is required, so a client never has to guess what a missing value means (decision 2).

### Schema: a new migration

```sql
-- +goose Up
-- AURO-238: the gate's @approvers group the pool came from, so the console can
-- say who an approval is waiting for. Null on every row from before this
-- migration. auro_authorizer's table-level INSERT grant covers the column.
ALTER TABLE approvals.approval ADD COLUMN approver_group_id uuid REFERENCES registry."group";

-- +goose Down
ALTER TABLE approvals.approval DROP COLUMN approver_group_id;
```

There's no backfill, because the group isn't recorded anywhere for an older approval. There's no index, because nothing looks an approval up by its group. `docs/data-model.md`'s `approvals.approval` gains `approver_group_id`.

### Queries: `internal/approvals/queries.sql`

`InsertApproval` sets the group from the key `Open` already has, in the same statement:

```diff
 INSERT INTO approvals.approval (id, status, requested_at, expires_at, actor_id, on_behalf_of_id, action, resource_id,
-                                rule_id, policy_id, apply_id, context, pending_decision_id, created_at, updated_at)
+                                rule_id, policy_id, apply_id, context, pending_decision_id, approver_group_id,
+                                created_at, updated_at)
 VALUES (@id, 'pending', @requested_at, @expires_at, @actor_id, sqlc.narg('on_behalf_of_id'), CAST(@action::text AS vocab.action),
         sqlc.narg('resource_id'), @rule_id, @policy_id, @apply_id, jsonb_build_object('reason', @reason::text),
-        @pending_decision_id, @requested_at, @requested_at);
+        @pending_decision_id, (SELECT id FROM registry."group" WHERE key = @group_key::text AND status = 'active'),
+        @requested_at, @requested_at);
```

A key with no active group gives null. `InsertPool` then adds nobody, and `Open` rolls the approval back with `ErrNoApprovers`, as it does today. `auro_authorizer` already reads `registry."group"` for `InsertPool`.

`ListApprovals` and `GetApproval` gain the same four columns and two parameters, so a `GetApproval` row still converts to a `ListApprovals` row:

```sql
       grp.id AS approver_group_id, grp.key AS approver_group_key, grp.display_name AS approver_group_name,
       (a.status = 'pending' AND a.expires_at > @at::timestamptz AND EXISTS (
          SELECT 1 FROM approvals.approver ap
          JOIN registry.principal p ON p.id = ap.principal_id
          WHERE ap.approval_id = a.id AND ap.principal_id = @viewer_id::uuid
            AND p.type = 'person' AND p.status = 'active'
       ))::boolean AS can_decide
...
LEFT JOIN registry."group" grp ON grp.id = a.approver_group_id
```

The `EXISTS` is `IsApprover`'s body with `a.id` for the approval. It's an index probe on `approver`'s primary key `(approval_id, principal_id)` plus one on `principal`'s, once per row (decision 3). `ExpireDue` hasn't necessarily run, so the query checks `expires_at` against `@at` itself, as `Decide` does.

### Go: `internal/approvals`

```go
// Viewer is who an approval is read for, and when, so a Summary can say
// whether they can decide it (AURO-238).
type Viewer struct {
	PrincipalID uuid.UUID
	At          time.Time
}

type Summary struct {
	// ...as today, then:
	ApproverGroup *registry.GroupRef // nil on an approval opened before AURO-238
	CanDecide bool               // pending, unexpired at Viewer.At, and Viewer in the pool
}

func (r *Reader) List(ctx context.Context, v Viewer, statuses []string, after *page.Cursor, limit int) ([]Summary, *page.Cursor, error)
func (r *Reader) Get(ctx context.Context, id uuid.UUID, v Viewer) (Summary, error)
```

`registry.GroupRef` is `{ID uuid.UUID; Key string; DisplayName *string}`, beside `RuleRef`. `Decide`'s read-back passes `Viewer{d.By, now}`, so approve and deny answer `canDecide` false: the approval is no longer pending.

### Go: `internal/api`

- `ApprovalsList` takes the viewer from `sessionFrom(ctx)` and the server's clock (`s.now`, `time.Now` outside tests). With no session it fails closed with an error, as `decideInConsole` does, because `requireSession` comes first on every console route.
- `DecisionsGet` does the same for the approval it embeds.
- `approvalSummary` maps `ApproverGroup` through a new `groupRef`, and `CanDecide` straight across.
- The Teams bot's approve and deny go through `decide`, so they need no change.

## Decisions

### 1. A boolean worked out by the registry, not a pool or a principal id

The pool is a list of people, and the rule (active person, in the pool, pending, unexpired) lives in the registry. Sending the pool would make the console repeat that rule and would put people's names in every list response. A principal id on `Me` would rule out the actor and the person acted for, but not an admin outside the group. One boolean covers all three, and the API stays the only place the rule is written.

### 2. Required, on every `ApprovalSummary`

Every producer sets it, so the console reads `canDecide` and never has to guess what a missing value means. It costs one viewer argument on `Reader.Get`, and fixture updates in the console and the bot.

### 3. An `EXISTS` per row, in the existing query

The inbox asks for up to 200 approvals, and with AURO-192 it asks every 10 seconds. One `IsApprover` call per row would be 200 round trips. The `EXISTS` in the select list adds two index probes per row in the same statement, with no join that could repeat rows. Task 2.3 checks the plan with `EXPLAIN ANALYZE` on 200 pending approvals, with 200,000 rows in `approvals.approver`.

### 4. Store the group's id, not its key or name

An id keeps the foreign key, and the summary reads the display name from `registry."group"` when it's read, so a renamed group shows its new name. The key is in the gate's text, but the gate can change after the approval opens, so the approval records which group it actually used.

### 5. Name the group, not the people

"Waiting for someone in Finance leads" is enough to know who to ask. Listing people would put names in a response that every admin, approver and auditor polls, and would show a pool frozen at open time as if it were current.

### 6. Two sub PRs, foundations first

`-Contract` carries the TypeSpec, the migration, `Open`'s column, the seed and the fixtures. With it alone, `canDecide` is always false. `-Registry` then works it out. Neither reaches 600 lines.

## Data changes

One column, `approvals.approval.approver_group_id`, nullable, set by `Open` on new approvals and by the seed. No backfill. Rollback drops the column. A summary read before the drop then has no `approverGroup`, which the contract allows.

## Test strategy

- **Locked** (the console-api and data-model deltas): the pool member, an admin outside the group, the actor, the person acted for, a decided approval, a pending one past its expiry, the group on the summary, an older approval with no group, the decision detail, and the approve response. The tests open their approvals through `approvals.Open`, so each pool is built by the real rule and not hand-written rows. They use the Northwind seed: Jordan Blake in Finance leads, and Maya Chen, an admin outside it.
- **Unit tests** (the implementer's): a retired pool member through `Reader.List`, since a retired principal's session answers 401 before any list (`internal/auth/auth.go`, `Resolve`), `approvalSummary`'s mapping, `groupRef`, `Viewer` threading through `Decide`'s read-back, and the no-session error.
- **Existing locked suites** still pass: AURO-28's and AURO-30's approvals, AURO-132's decide, AURO-161's and AURO-162's console API, and AURO-163's notices.
- **No walkthrough change here.** The console still uses its role check until AURO-197, so step 11 holds as it is.
- **On DAE** (task 3.4): one scripted call as Jordan and one as Maya, after the change lands.

## Non-functional requirements

- **Performance, the list:** `EXPLAIN ANALYZE` of `ListApprovals` with 200 pending approvals and 200,000 rows in `approvals.approver`, on Postgres 16 with the table analysed first, shows index scans on `approver_pkey` and `principal_pkey`, with no sequential scan on `approvals.approver` (task 2.3). On a smaller table the planner may hash the `EXISTS` from one scan, which is cheaper there.
- **Performance, the Authorizer:** `InsertApproval`'s group lookup is one read by `registry."group"`'s unique `key`, inside the pending-decision transaction that already reads the same group for `InsertPool`. It adds no round trip, so the open's latency doesn't move.
- **Security:** `canDecide` is a hint. Approve and deny still check the pool under the row lock. It's worked out for the session's own principal only, and never for an id a request can supply.
- **Privacy:** no new personal information. The group's key and display name are registry configuration. Nothing is logged that isn't logged today (ADR-022).
- **Accessibility:** N/A, as no UI changes.

## Rollout and rollback

The plan ships in one release with the registry and Authorizer images from the same frozen branch. The migration runs first, as every migration does. An Authorizer still on the old image inserts no group, which leaves the column null, and the summary omits `approverGroup`. A registry on the old image doesn't send the new fields, which the console tolerates until AURO-197 reads them. Rollback: redeploy the previous images, then run the migration's down.

## Observability

There are no new log lines or metrics. The `approvals.decided` line is unchanged. Nothing reads `canDecide` until AURO-197, so a wrong value wouldn't show in the console. Task 3.4 checks it on DAE once the change lands: scene 4 is true for Jordan Blake and false for Maya Chen. Until AURO-197 ships, that check is how we'd know. A 403 `not-an-approver` from the console after AURO-197 would mean the pool changed after the page loaded, and it's already counted in the registry's request log by status.

## Risks

- **A hint that's wrong for 10 seconds.** An approval decided elsewhere after the list was read still shows `canDecide` true until the next poll. Approve then answers 409, which the console already shows (AURO-132's locked scenario).
- **The pool is frozen, so the group can mislead.** Someone added to Finance leads after an approval opened sees "Waiting for someone in Finance leads" but `canDecide` false. See "I'm not sure about".
- **Clashes.** AURO-148's plan (`OneApproval-Plan`) changes `Open` and adds queries to `internal/approvals/queries.sql`. Whoever lands second reruns `make generate` and keeps `InsertApproval`'s new column. AURO-131 changes `InsertPool` only. AURO-207 adds to `ResourceRef`, in the same file but a different model. AURO-196 and AURO-197 edit the console fixtures this change touches. So does AURO-191: its feature branch, with all four sub PRs merged and its final PR still to come, changes `ApprovalInboxSection.test.tsx`, `ApprovalTable.test.tsx` and `e2e/direct-loads.spec.ts`, three of the files task 1.5 edits.

## Stop and amend, specific to this plan

- `EXPLAIN ANALYZE` in task 2.3, with 200 pending approvals and 200,000 rows in `approvals.approver`, analysed first, shows a sequential scan on `approvals.approver` or a nested loop over it. On a smaller table the planner may hash the `EXISTS` from one scan, which is cheaper there, so that isn't a stop.
- `auro_authorizer` can't write the new column, or can't read `registry."group"` in `InsertApproval`, so it needs a new grant.
- `canDecide` would need anything but the session's principal and the clock, such as a role.

## I'm not sure about

Kishon picked these on 3 Dec from the prompts plan-draft offered. Thahsan answered each on #529 the same day.

- **The cost of polling.** The list asks for up to 200 approvals every 10 seconds (AURO-192), and each row now runs an `EXISTS` over `approvals.approver`. The primary key should cover it, but the query plan hasn't been checked yet. Task 2.3 checks it. *Thahsan: task 2.3, with its stop-and-amend line, is the right check.*
- **Staleness after a group changes.** The pool is frozen when the approval opens. Someone added to the group afterwards gets `canDecide` false while the line names a group they're in. Someone retired afterwards has no session, so never sees the list. Is that the right behaviour, or should the line say "someone this approval asked" when the viewer is in the group but not in the pool? *Thahsan: keep it as planned. The line says who to ask, and the buttons follow `canDecide`. The frozen pool is ADR-032's rule, not this plan's.*
- **Pending, but past its expiry.** `ExpireDue` runs on the notifier's tick, so a row can be `pending` with `expiresAt` already past. `canDecide` is then false while `status` still says pending, until the next tick. AURO-197's panel will need to show that as expired, not as "waiting". *Thahsan: agreed, that's AURO-197's.*
