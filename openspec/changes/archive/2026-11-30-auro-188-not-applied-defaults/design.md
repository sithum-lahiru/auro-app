## Interfaces

No API change. `PolicyCounts.notApplied` keeps its type and contract text; the query now matches the text.

```sql
-       (SELECT count(*) FROM registry.policy WHERE status = 'not_applied')::int AS not_applied,
+       (SELECT count(*) FROM registry.policy WHERE status = 'not_applied' AND origin = 'auro_default')::int AS not_applied,
```

## Data changes

None. No migration and no backfill.

## Test strategy

- **Unit test, `internal/registry/counts_test.go`:** the "a custom policy not applied" scenario. Adding a custom `not_applied` policy leaves `notApplied` where it was. It fails without the `origin` filter.
- The existing "policy counts move" and "each field from its own count" tests add Auro defaults, so they still pass.
- No locked tests: T1. `tests/acceptance/auro-161-console-contract/summary_test.go` checks only the field names.

## Non-functional requirements

- **Performance:** one more predicate on a count over a small table. N/A.
- **Security, privacy, accessibility:** N/A. The response's shape and who can read it don't change.

## Observability

N/A: no runtime change on today's data, since the seed's count stays 0. A wrong filter would first show on the Policies tile when the apply job writes a `not_applied` Auro default.

## Rollout and rollback

Ships with the registry. Rollback is reverting the commit. No data to undo.

## Risks

- If the apply job later writes custom policies as `not_applied` on purpose, they'd vanish from this count. The contract says that's intended; a custom policy the client hasn't applied is a separate question for that job's plan.

## I'm not sure about

- **The tile's label.** Once `notApplied` counts only Auro defaults, the tile's "Not applied" no longer matches the table, which lists custom not-applied policies too. Settled: AURO-190's plan amendment #478 (merged 30 Nov, `8d8ff1bd`) puts "Defaults not applied" in "The Policies screen" and its tiles scenario, so only one plan rewrites that requirement. If AURO-190 drops it before it lands, it comes back here.
- **Settled: a custom policy that isn't applied is outside the contract.** `PolicyStatus` says `not_applied` is an Auro default the client hasn't adopted (`api/typespec/console.tsp:23`), and Thahsan ruled the same on #453 (archived AURO-42 `design.md:72`). What's left is enforcing it, the next bullet.
- **A database check.** A check that only Auro defaults can be `not_applied` would make the rule impossible to break, but it's a schema change, so T2. Not now: Thahsan raises it beside the policy key rule he owes the apply job's plan. If a check lands, `internal/registry/reader_test.go:90` and `internal/api/policies_test.go:147` add custom `not_applied` rows and would need Auro defaults instead; neither reads the counts, so neither changes here.
