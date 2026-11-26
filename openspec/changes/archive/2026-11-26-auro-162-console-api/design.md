# Design: AURO-162 the console API's policies, summary and approval tabs

## Context

AURO-161 settles the contract and what each field means, in its TypeSpec doc comments and its design.md, decision 1 (#409, merged as `b096360`). This change serves it. The data exists: `registry.policy`, `policy_rule`, `rule`, `apply` and `principal`, `decisions.decision` and `approvals.approval`. `auro_registry` reads all of them already (the grants migration's default privileges), so there's no migration, index or grant.

ADR-028 puts a table with its area, so no area reads another's. The summary is four reads, one per area, and the handler composes them, as `DecisionsGet` does for a decision's approval.

## Interfaces

AURO-161's TypeSpec is the contract, so there's no TypeSpec diff here. What this adds is Go, one `Reader` per area:

```diff
 // internal/page
+// KeyCursor is the position after the last item of a list ordered by key.
+type KeyCursor struct{ Key string }
+func (c KeyCursor) String() string          // base64url of "key:" + Key
+func ParseKey(s string) (KeyCursor, error) // ErrInvalid for anything String didn't write, a time cursor included
```

```diff
 // internal/registry (new reader.go; its SQL goes in queries.sql)
+var ErrNotFound = errors.New("registry: no such policy")
+type Reader struct{ q *queries.Queries }
+func NewReader(pool *pgxpool.Pool) *Reader
+func (r *Reader) Policies(ctx context.Context, statuses []string, after *page.KeyCursor, limit int) ([]PolicySummary, *page.KeyCursor, error)
+func (r *Reader) Policy(ctx context.Context, key string) (PolicyDetail, error) // ErrNotFound
+func (r *Reader) AIInUse(ctx context.Context) (AIInUse, error)
+func (r *Reader) PolicyCounts(ctx context.Context) (PolicyCounts, error)
```

```diff
 // internal/decisionlog
+func (r *Reader) Counts(ctx context.Context, from, to time.Time) (Counts, error)
 // internal/approvals
-func (r *Reader) List(ctx context.Context, status string, after *page.Cursor, limit int) (...)
+func (r *Reader) List(ctx context.Context, statuses []string, after *page.Cursor, limit int) (...)
+func (r *Reader) CountPending(ctx context.Context) (int32, error)
 // internal/api
 type Server struct {
+	Registry *registry.Reader
+	// OrganisationName is AURO_ORGANISATION_NAME, "" when unset.
+	OrganisationName string
+	now func() time.Time // a test's clock; nil is time.Now
+	summaryTimeout time.Duration // a test's deadline on the summary's reads; zero is 5 seconds
 }
```

The SQL that isn't a plain read of the list's shape:

```sql
-- name: CountDecisions :one  (decisionlog; the list's chain rule, without its filters)
SELECT count(*)::int AS "all",
  count(*) FILTER (WHERE d.kind = 'decision' AND d.result = 'deny')::int AS blocked,
  count(*) FILTER (WHERE d.kind = 'decision' AND d.routed_to_id IS NOT NULL)::int AS rerouted,
  count(*) FILTER (WHERE d.kind = 'observation' AND d.result = 'deny')::int AS flagged,
  count(*) FILTER (WHERE d.kind = 'decision' AND d.result = 'pending')::int AS pending
FROM decisions.decision d
WHERE d.at >= @from_at AND d.at < @to_at
  AND NOT EXISTS (SELECT 1 FROM decisions.decision s WHERE s.supersedes_id = d.id);

-- name: AIInUse :many  (registry, beside InsertConnect and InsertTeamsBot)
-- An observed principal has no key, so key <> ALL(...) alone would drop it: NULL.
SELECT type::text AS type, count(*)::int AS n FROM registry.principal
WHERE status = 'active' AND type IN ('app', 'agent', 'vendor_agent')
  AND (key IS NULL OR key NOT IN ('connect', 'teams-bot'))
GROUP BY type;

-- name: PolicyCounts :one  (registry)
-- held: active rules in active policies, as RulesetRules loads them.
WITH held AS (
  SELECT pr.rule_id, count(*) AS holders
  FROM registry.policy_rule pr
  JOIN registry.policy p ON p.id = pr.policy_id AND p.status = 'active'
  JOIN registry.rule ru ON ru.id = pr.rule_id AND ru.status = 'active'
  GROUP BY pr.rule_id
)
SELECT (SELECT count(*) FROM registry.policy WHERE status = 'active' AND origin = 'auro_default')::int AS active_auro_default,
       (SELECT count(*) FROM registry.policy WHERE status = 'active' AND origin = 'custom')::int AS active_custom,
       (SELECT count(*) FROM registry.policy WHERE status = 'not_applied')::int AS not_applied,
       (SELECT count(*) FROM held)::int AS rules_in_use,
       (SELECT count(*) FROM held WHERE holders >= 2)::int AS rules_shared;
```

The list and detail queries are `ORDER BY key` with `key > @after_key`, and a detail's rules `ORDER BY position NULLS LAST, key`. They're written in task 1.2, from AURO-161's field list.

## Decisions

1. **Meaning is AURO-161's, not redefined here.** The specs delta turns decision 1's list into scenarios and doesn't restate the contract. Where the doc comments are silent, the choice is here and logged below.
2. **The policy list pages by key.** `page.Cursor` is `(at, id)`, and its comment says a list ordered by something else adds its own type. `KeyCursor` is that. `String` writes `key:` before the key, so a decisions cursor, which has no such prefix, is refused with the same 400 as any foreign cursor (`badCursor`). It sets no length limit, because `registry.policy.key` has none, and a limit would break paging past a long key.
3. **The summary's range** (state table below). `now` is read once per request. A bad range is a 400 `invalid-request` Problem written by the handler, since no single parameter is wrong, with a title that names no value.
4. **AI in use leaves out Auro's two apps by key**, in SQL beside where the registry makes them, with a comment on each insert pointing at the query, so a third made later is added in one place. `key IS NULL OR ...` is the trap above. `connect` and `teams-bot` are `seeded`, so a test with another seeded app proves the exclusion is by key, not by source.
5. **Approvals** (state table below). `status` and `statuses` together are a 400 from the handler. With neither, pending. The reader takes a list, and one `status` becomes a list of one.
6. **`approvalsWaiting` is `status = 'pending'`,** the Pending tab's predicate. An approval past its expiry stays pending until the approvals notifier's next step calls `Service.Expire` (`internal/approvals/notifier.go:155`). So tile and tab agree, and both may show it for that moment.
7. **Policy edge cases the doc comments don't settle.** `rulesInUse` and `rulesShared` count only active rules in active policies, which is what the Authorizer loads (`RulesetRules`, `internal/registry/queries.sql:177`). The doc comment says "distinct rules held by at least one active policy" and is silent on a rule's own status, so a retired rule left in an active policy would otherwise show as "in use" while nothing enforces it. A policy's `ruleCount` and `rules` show every rule it holds, whatever the rule's status, because a detail screen should show what the policy holds. `notApplied` counts `status = 'not_applied'`, whatever the origin. `mapsTo` is `[]` when `maps_to` is NULL, and `rules` is `[]` for a policy with none, never `null`. `lastApply.commitSha` is passed through as stored. A rule's `activePolicyCount` counts the active policies that hold it, whatever the rule's own status, as the doc comment reads, so a retired rule held by two active policies shows 2 in the detail while `rulesShared` leaves it out.
8. **The organisation name** is `AURO_ORGANISATION_NAME`, optional, trimmed, and an empty value is absent. Both Coolify files set `${AURO_ORGANISATION_NAME:-Northwind Housing Agency}`, so a deployment can override it without editing the file. Neither env example gets a line, because the default is in the file. `scripts/check-coolify-files.sh` needs the two files equal.
9. **Roles:** `PoliciesList`, `PoliciesGet` and `GetSummary` take `readers` (`admin`, `auditor`), `GetDeployment` is `anySession`. The mux's `requireAnyRole` still refuses a session with no role first.
10. **The seed.** One `UPDATE registry.policy SET last_apply_id = '5eed0b00-…0001' WHERE key IN (the three)`, after the apply row, because `policy` is inserted before `apply`, and the foreign key needs the apply first. Only after task 0.2.
11. **The three "before AURO-162" scenarios** ("statuses before AURO-162", "closed until served", "unbuilt handlers") go by REMOVED, with their two requirements, "The approvals list takes several statuses" and "The new operations need a session and a role". OpenSpec 1.16 has no way to remove one scenario: a MODIFIED block that leaves one out is refused at archive, and one name can't be both ADDED and REMOVED. So two ADDED requirements replace them under new names, "The approvals tabs" and "Who reads the new operations", carrying AURO-161's three locked scenarios word for word. Checked on 24 Nov by archiving this change on a copy of AURO-161's branch at `578be82`: it archives, and no "until AURO-162" text is left. AURO-161's locked `approvals_test.go` and `access_test.go` name the old requirements in a comment, which `check-locked-tests.sh` doesn't read, so they still pass. Their unit tests, `unbuilt.go` and the four closed entries go with them, each operation in the group that serves it (tasks 1.3, 2.2, 3.1 and 3.2), so every sub PR's `make check` passes.
12. **A deadline on the summary** (Thahsan's S1 on #411). `GetSummary` runs its four reads under one `context.WithTimeout` of 5 seconds.
    - **Why it needs one.** Unlike the list, a count can't stop at a `LIMIT`: it reads up to 31 days, and its `NOT EXISTS` on `supersedes_id` has no `at` bound, so it probes every month's partition. Nothing else ends a slow one: the public server sets only `ReadHeaderTimeout` (`cmd/registry/main.go:70`), `internal/api` puts no deadline on a request, and the registry's pool is a default `pgxpool.New` with `statement_timeout` 0 (`cmd/registry/config.go:237`). A running query holds one of that pool's few connections, which also resolve every session and run the approvals notifier.
    - **Why 5 seconds.** The server's deadline has to be shorter than the console's, and the console has none: its fetches carry only React Query's `signal`, which aborts when a query is no longer needed (`console/src/shared/api/client/index.ts`), and no timeout is set anywhere in `console/src`. `query-client.ts` retries a 5xx up to three times, so a summary that keeps running out costs four reads of 5 seconds before the screen shows its error.
    - **What running out answers.** 503 `unavailable`, titled "Auro took too long to count this. Try again in a minute.", not the database title `errUnavailable` gives. A sentinel beside `errAuthorizer` picks the title in the `ResponseErrorHandlerFunc`, which logs `api.failed` with the request id (`internal/api/server.go:150-157`). `Server.summaryTimeout` lets a test set a short one.
    - **Not here.** A registry-wide timeout is a separate ticket. A rollup table for slow months stays ADR-033's later decision.

### The approvals list: every input

| `status` | `statuses` | Result |
|---|---|---|
| absent | absent | pending |
| one value | absent | that status |
| absent | one or more | those statuses, each once, whatever the repeats |
| one value | one or more | 400 `invalid-request`, even when they agree |
| unknown value in either | | 400 from `validate`, before the handler |

### The summary's range: every input

| `from` | `to` | Range | Result |
|---|---|---|---|
| absent | absent | [now − 24 h, now) | 200 |
| absent | given | [to − 24 h, to) | 200, however far back `to` is |
| given | absent | [from, now) | 400 if `from` is not before now, or is over 31 days back |
| given | given | [from, to) | 400 if `from` is not before `to`, or `to − from` is over 31 days. Exactly 31 days is 200 |

A row at `from` is in, and a row at `to` is out. A chain whose latest row is at or after `to` has its earlier rows out of the count, as in the list.

## Data changes

None, but the seed's `UPDATE` (decision 10). There's no migration, backfill or rollback beyond reverting it. A reset applies it.

## Test strategy

Go tests on the seeded database through `dbtest`, as `northwind_test.go` does, in two layers:

- **Readers** (`internal/registry`, `decisionlog`, `approvals`): SQL meaning. Each test reads the count, inserts its own rows, and reads again, so the test holds when AURO-158 rewrites the seeded week. The seeded week is the 7 days before each reset, so it moves with the date the tests run. Every decision-count test therefore pins the fake clock and its ranges to fixed dates in January 2026, which land in `decision_default` and are years before any seeded week a run could make. Where a test must read the seeded rows too, it asserts a before-and-after delta, never an exact count. Each guard, filter and part of a compound condition is deleted once to see a test fail (sub-pr-checks).
- **Handlers** (`internal/api`, with a fake clock): what the table below puts there.
- **Config** (`cmd/registry`): the value is read, trimmed, and blank means absent.
- **`make check`**, and `scripts/check-coolify-files.sh`.
- **AURO-161's locked suite** (`tests/acceptance/auro-161-console-contract/`, `3a92ba7`) keeps passing unchanged. It builds `api.NewHandler` on an empty `api.Server{}` and checks only 401 with no session and 403 for an approver, both of which the role table answers before a handler runs. Run with `-tags acceptance` in each group.

The seeded structure is asserted against the pack files, not as fixed numbers: three policies in key order, each `ruleCount` and `rulesInUse` and `rulesShared` computed by `packRules` in `northwind_test.go`, which the reader tests share as `package registry_test`. Today that's 2, 11 and 6 rules, 19 in use and none shared. AURO-158 changes no policy or rule rows: its "pack" is the evidence pack's PDF (its proposal.md:30), but if any change does, these tests follow it. These run in `internal/registry`'s tests, because `packRules` is in `package registry_test` and `internal/api` can't reach it. Handler tests assert no seeded count: they cover the JSON shape, the 400s, the 404, paging, the deadline and the roles.

Each requirement's scenarios run at one layer, and each scenario's WHEN names it where it isn't an HTTP call:

| Requirement | Reader tests | Handler tests (`internal/api`) |
|---|---|---|
| The policy list | `internal/registry`: seeded order, paging, status filter, fields, last apply | JSON shape, a foreign cursor |
| One policy by key | `internal/registry`: rule order, no position, `activePolicyCount`, no rules, retired rule, unknown and retired key | the 404, absent properties, `rules: []` |
| The summary's range | | every scenario, the deadline included |
| Decision counts | `internal/decisionlog`: every scenario | |
| Approvals waiting | `internal/approvals` | |
| AI in use, Policy counts | `internal/registry` | |
| The organisation name | `cmd/registry`: the environment value | set and unset. The compose files: `scripts/check-coolify-files.sh` |
| The approvals tabs, Who reads the new operations | | every scenario, with AURO-161's locked ones in its suite |
| The seeded policies' apply (`demo-environment`) | `internal/registry` | |

**Walkthrough.** On the local stack after `make db-reset`, signed in as the admin: `/api/v1/policies`, the three details, `/api/v1/summary`, and the approvals list with `statuses`, from the browser. Each count is compared with a `psql` query on the same range, written in the PR. The seeded week is placed relative to the last reset, and its last row is more than a day old (`seed.sql:493-495`), so the default 24 hours right after a reset holds only the scenes' rows. The summary is therefore also checked with `from` 8 days back, which puts the week's corrected rows through the chain rule, and a 31-day summary is timed against the 5-second deadline. It's not locked: the console's screens are AURO-39, 40 and 42's.

## Non-functional requirements

- **Performance:** one query per read, none per row. A decision count reads at most 31 days, as the list does, through `at` and the `supersedes_id` index (ADR-033). The summary's four reads run one after another. Expected in milliseconds on a seeded week, and timed in the walkthrough (task 4.1), not yet measured. The four reads share one 5-second deadline, after which the summary answers 503 (decision 12). A slow month is ADR-033's open rollup question.
- **Security:** admin and auditor read policies, including Cedar source (AURO-161, decision 7). Go checks the role, and the console only hides. Every refusal is a Problem with a type, and none names a value the caller sent.
- **Accessibility:** N/A, no UI.
- **Privacy:** metadata only. No `refs`, `findings`, `usage`, `matched`, `context` or `note`, and nothing new logged. The organisation's name isn't personal information.

## Rollout and rollback

Merges to `develop`, and deploys nowhere by itself. DAE gets it at its next deploy from `develop`, by hand. UAT gets the whole change, the handlers with the compose line and the seed `UPDATE`, when Thahsan picks its squash commit, after #410's, into the next UAT cut with the screens. Kasun's acceptance reset on Fri 27 Nov applies the seed. There's no PR to the frozen branch and no twin (Thahsan, #411). After that reset, the default 24 hours on Tue 1 Dec holds none of the seeded week, only the demo's live rows (task 4.3). Rollback is a revert of the squash commit: the screens fall back to AURO-161's closed responses and their error states.

## Observability

The four paths log `api.request` like every operation. A 400 or 404 is logged as one. A summary that runs out of time logs `api.failed` with the request id, as every 5xx does. Nothing else is added.

**If it's wrong, how we'd know within an hour.** A wrong role or a failing query shows at once: the screen shows its error state, and `api.request` logs a 403 or 500 on that path. A wrong count doesn't fail, so it's checked by hand after each deploy. On DAE after its next deploy from `develop`, and on UAT after the next UAT cut and Kasun's reset, the deployer signs in as the auditor and compares `/api/v1/summary` and `/api/v1/policies` with the walkthrough's `psql` queries (task 4.1), within the hour. A mismatch is a revert of the squash commit, and the screens go back to their error states.

## Risks

- **[Schedule]** AURO-161 merged on 24 Nov as #410, a day early, the freeze is Thu 26, and AURO-39, 40 and 42 wait for this. Mitigation: group 1 was built on AURO-161's branch before it merged, four stacked sub PRs each under 600 lines, Summary first, reviewed by peers as each lands, and Thahsan can take a group.
- **[161's text moves before it merges]** → the scenarios here copy its wording. Mitigation: task 1.0 re-reads its final design.md and TypeSpec once it's on `develop`, and the diff goes in `deviations.md`.
- **[Counts drift between the tile and the list]** → the same predicates: the chain rule, and `status = 'pending'`. A scenario per count pins each.
- **[The seed or UAT edit isn't agreed in time]** → `lastApply` is absent in the demo, and the Policies detail can't show a commit. Nothing else depends on it. The scenarios for the seed are separate, so dropping it drops only them.
- **[A summary isn't one snapshot]** → four reads in four transactions, so a row written between them can show in one count and not another. Tiles for a demo, not an audit total.

## Stop and amend, specific to this plan

- Any change to a shape in AURO-161's contract. That's its plan's.
- A migration, an index, or a new grant. The 31-day count is believed to need none.
- Any edit to `demo/northwind/seed.sql` or `coolify.uat.yaml` that Kishon and Kasun haven't agreed.

## I'm not sure about

Sabesan's, from the risks Claude raised while drafting, 24 Nov, with Thahsan's answers on #411 the same evening.

- **Tier.** T1. T2 is for a contract, schema or request-path change, and this has none. AURO-161's locked suite already pins the shapes and both refusals, and each count here has its own scenario (Thahsan).
- **Order.** Summary first, then Policies, then the tabs (Thahsan). Overview is the console's first screen and the CEO asked for it by name, Policies is the biggest group, and the Pending tab already works without `statuses`.
- **`rulesInUse` and retired rules.** Active rules in active policies, as `RulesetRules` loads them (Thahsan). He'll tighten the doc comment the next time the contract changes.
- **Renamed requirements.** Fine (Thahsan). The locked harness's "each Test is one requirement" points at AURO-161's archived delta, which keeps the old names.
- **Seed and UAT.** No PR to the frozen branch and no twin: the squash commit goes into the next UAT cut, and the reset on Fri 27 Nov applies the seed (Thahsan). Kishon and Kasun still hear first (task 0.2).
- **The compose default.** `Northwind Housing Agency` as the default in both Coolify files, so no Coolify value has to be set before the freeze. The cost is one client's name in files that serve only DAE and UAT. A client's own deployment sets its own value.
- **Laptop values.** Not added. The ticket names only DAE and UAT, and a laptop's console leaves the name out.
- **A key cursor.** `page.KeyCursor`, so the list keeps the contract's `cursor` and `limit`, rather than one page that refuses a cursor.
- **`rulesShared` in practice** (Thahsan's F1, his to take). The loader refuses a ruleset that holds one rule in two active policies (`internal/policy/build.go:321-323`), so `rulesShared` is 0 in any deployment the Authorizer can load. This plan counts what the doc comment asks, and the tile's future is AURO-42's and the contract's.
