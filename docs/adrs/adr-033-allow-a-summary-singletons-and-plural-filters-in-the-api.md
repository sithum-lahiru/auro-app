# ADR-033: Allow a Summary, Singletons and Plural Filters in the API

## Status

Accepted

## Date

2026-11-24

## Context

ADR-030 left three rules that Demo 1's console now runs into:

- `/me` is the one singleton.
- A screen that needs a count needs a new decision.
- A filter is one query parameter per field.

On 24 Nov the CEO asked for an Overview screen and a Policies screen, both with count tiles, plus Decided and All tabs on Approvals, and the organisation's name in the sidebar. AURO-161's plan has the detail.

## Decision

- **One summary operation may count.** `GET /api/v1/summary` returns counts for the console's tiles:
  - decisions over a range of at most 31 days
  - approvals, principals and policies as of now

  A page still never carries a total, and no other operation counts the rows of a collection or a time range. A count of a bounded relation on one item, such as how many rules a policy holds, is an ordinary field.
- **Two more singletons.** `/summary` and `/deployment` join `/me`. Each is one read-only object with no id, not a collection. Any other singleton still needs a decision.
- **A plural filter beside a singular one.** A filter already in `v1` may take only one value. Then the filter that takes several is named after the field in the plural, such as `statuses` beside `status` on the approvals list.
  - Sending both is refused with 400 `invalid-request`.
  - The singular filter has no default in the contract, because `validate` writes a default into every request that leaves the parameter out. The handler applies the default when neither filter is sent. So `status` on the approvals list loses its `pending` default, and still lists pending approvals when nothing is sent.
  - A new filter on a field that can usefully take several values, such as an enum or an id, takes several from the start, under the field's own name.

This amends ADR-030 in three places: its Decision, which named `/me` as the one singleton, and filters as one parameter per field, and its Consequences, which said a screen that needs a count needs a new decision.

## Rationale

- **A cost accepted once per screen.** ADR-030 judged a count over a 30-day window to cost more than the page, too much to pay on every page. This accepts a count over as much as 31 days, paid once when a screen loads, not on each page, and read through the decision table's `at` and `result` indexes. Overview needs one day, and the cap leaves room for a month's view. It's set now because `v1` can't tighten it later.
- **Singletons for what isn't a collection.** The summary is computed, and the deployment's values come from configuration. Neither has items or an id, so a page would be pretend.
- **A plural, not a new meaning.** Making `status` a list would retype it and break `v1`. A second name for the same field keeps one meaning, and refusing both together makes the clash explicit.

## Consequences

- Overview and Policies each get their tiles in one call.
- `internal/api/contract_test.go` doesn't change. It refuses a property named `total`, which the summary doesn't use, and it doesn't check singletons or other counts. `statuses` is camelCase.
- `api/CLAUDE.md` gets a line for each rule, so coding agents follow this ADR, not ADR-030's wording.
- A 31-day count on a busy month still reads that whole range. If it gets slow, a rollup table needs its own decision.

## Alternatives Considered

- **The console counts by paging through the range:** rejected, because it reads every row to show one number.
- **A `total` on each page:** rejected by ADR-030.
- **`view=waiting|decided|all` on the approvals list:** rejected, because it puts the UI's tabs in the contract.
- **The organisation's name on `Me`:** rejected. `Me` is the signed-in person, and the name is the same for everyone.
