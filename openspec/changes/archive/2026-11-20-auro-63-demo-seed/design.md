# Design: AURO-63 the demo's seeded week

## Shape

The seed gives the console a week of Northwind's history that survives a reset on any date, 1 Dec included. It creates the partition for the month the week starts in, stamps each row by an offset from the seed clock with no clamp, and keeps the five scene rows as the newest.

## Interfaces

No TypeSpec or `.proto` change, and no new endpoint. The only new interface is the `auro.seed_now` setting, read only by the seed and set only by tests.

## Data changes

All in `demo/northwind/seed.sql`. No migration.

0. **The seed's clock.** Every seeded time is taken from `coalesce(nullif(current_setting('auro.seed_now', true), '')::timestamptz, now())`, as the seed already reads `auro.seed_issuer`. That covers every time column it writes: the decisions' `at`, the approvals' `requested_at`, `expires_at` and `decided_at`, every `created_at`, the notifications' `sent_at`, and the evidence pack's period. Nothing sets it outside tests, so the locked tests can seed on 1 Dec or in March.
1. **Last month's partition.** Before any decision, a `DO` block creates `decisions.decision_YYYY_MM` for each UTC month from the seed clock less 8 days to the seed clock, if it doesn't exist. That's one month or two. The seed runs as `auro_migrate`, which owns the parent, so it needs no new grant. It runs the same two statements as `ensure_partitions` (`20261103143207_decisions.sql`), `CREATE TABLE decisions.%I (LIKE decisions.decision INCLUDING ALL)` and then `ATTACH PARTITION … FOR VALUES FROM (<month> 00:00:00+00) TO (<next month> 00:00:00+00)`, with the same `decision_YYYY_MM` name, so the parent's append-only trigger, indexes and constraints hold on it as on any other partition. On 1 Dec that month is November, which the migration already creates, so it's a no-op. On 3 Jun 2027 it creates May and June.
2. **The clamp goes.** Each decision is the seed clock less an interval. The five scene rows keep their offsets, 2 hours to 15 minutes, and stay the newest.
3. **The seeded week.** About 40 decisions over the 7 days before the scene rows, oldest first so `seq` follows time, written with `generate_series`:
   - the intake agent's model calls, most routed to Model Y and a few allowed on Model X;
   - its `search_cases` calls, allowed, and one `send_case_file`, denied;
   - case updates, pending then approved, each with a decided `approvals.approval`;
   - Microsoft 365 Copilot's reads for Maya and Jordan, through `connect.interaction` rows, each provisional then confirmed, for the Connect close;
   - the Applicant helper's hook decisions.
   These are seed rows, and nothing runs as the intake agent. Each row holds metadata only (ADR-022): keys, rule, outcome and fixed `refs`, never a prompt or a case's content. The week's rows point at each other, since approvals name their pending decisions and retries share an `approval_id`, so each takes a fixed id, `format('5eed0e00-0000-4000-8000-%s', lpad(n::text, 12, '0'))` from 100 up, and likewise for its approvals and interactions. That keeps each reset the same, and leaves room below for the scene rows.
4. **The one pending approval** stays scene 4's. Each case update in the week is a `pending` decision, linked to an approval that is `approved` or `denied` with `decided_at` and `decided_by_id`, and an approved one is followed by its `allow` retry with the same `approval_id`, as AURO-64's detail view expects. So the notifier sends no card, and the inbox shows only scene 4's approval.
5. **Northwind's data.** `applicant-files` stays the applications data, and the week's rows and cases keep naming it. New `data_source` resources: case decisions in the case system (`{pii,internal}`), and a new `system`, HR payroll, with a payroll data source (`{pii,internal}`), which no agent may read. The staff policies library stays `policy-library` with only its display name changed, since `registry.resource` has no description column, so AURO-76's seed test still finds its key.
6. **Model Y** gets region `canadaeast` in `registry.model`.
7. **The evidence pack.** Still exactly one ready pack. Its period runs from the week's first day to the seed clock's date, so its rows cover the seeded week. The sample PDF's "Period: the current month" stays, since the file is marked as a sample and V-003's generator replaces it, so its `sha256` and `docs/DEPLOYMENT.md`'s insert don't change.

Backfill: none, since every environment is rebuilt by `make db-reset` or `scripts/uat-reset.sh`. Rollback: revert the commit and reset.

## Test strategy

Locked tests, written by the reviewer from `specs/`:

- The seed loads with `auro.seed_now` at 2026-12-01T00:30Z and at 2027-06-03T09:00Z. In both, `decision_default` is empty and the oldest seeded decision is at least 6 days old.
- The seed's decisions span at least 6 days, and `seq` follows `at`.
- Exactly one seeded decision is `pending`, and exactly one evidence pack is `ready`.
- Model Y's approval is in `canadaeast`.
- No seeded `refs` or `findings` holds a key from a fixed list of content words (prompt, body, text, content, answer).

Walkthrough: the Frame and Proof beats on a reset laptop. The Frame check reads `min(at)` and `max(at)` of the decisions, so a squashed week shows. The UAT run is AURO-123's.

AURO-67's, AURO-64's and AURO-76's locked seed tests must keep passing unchanged.

## Non-functional requirements

- **Performance.** The seed stays under 2 seconds on a laptop, which matters for every test that seeds.
- **Security.** No change. The seed adds no principal, grant or secret.
- **Accessibility.** N/A. No UI change.
- **Privacy.** All data is fictional Northwind. The decision log keeps metadata only (ADR-022).

## Rollout and rollback

The sub PRs merge into `AURO-63/kishon/Demo-Seed`, and the final PR into `develop` by Wed 25 Nov, before the freeze on Thu 26 Nov. Each environment picks the seed up on its next reset. Rollback is a revert and a reset. After the freeze, a fix goes by PR to the frozen branch with a twin into `develop` (ADR-003).

## Observability

The UAT reset prints the row count for each seeded table (`scripts/uat-reset.sh`), so a short week shows. The Frame check's `min(at)` and `max(at)` show a squashed one. The walkthrough's query lists the run's rows.

## Risks

- **AURO-107 lands late or changes its ids.** Groups 2 and 3 rebase on it. If it's not on `develop` by Mon 23 Nov, this change takes ids from the end of the range and the seeded week's case calls wait.
- **A week of rows crowds the console.** AURO-64's list pages. The walkthrough checks the run's rows sit above the week.
- **The seed grows slow.** 40 rows is small, but the time is checked.
- **Group 3 nears 600 lines.** The Connect rows split off into their own sub PR if it does.

## Stop and amend, specific to this plan

- Any migration, including a change to `ensure_partitions`.
- Any new table or schema.
- Any edit to AURO-107's seed ids or rules.

## I'm not sure about

From Kishon, 17 Nov, with the tech lead's answers from 18 Nov.

1. **Tables or data sources.** Answered: data sources. Auro governs Northwind's data and doesn't hold it, and the cases themselves live in AURO-117's MCP server. No new schema, and AURO-67's contract test stays as it is.
2. **AURO-107's timing** (Sabesan). Will it reach `develop` by Fri 20 Nov? Groups 2 and 3 rebase on its seed ids and the apply's rule count. On 17 Nov Sabesan said AURO-107 and AURO-117 land by Thu 19 Nov, which he's to confirm on the PR.
3. **Where last month's partition comes from.** Answered: the seed creates it. A months-behind `ensure_partitions` would be a migration, and would touch AURO-67's locked "current month and the next three" scenarios to save about ten lines. The "behaves like the others" scenario keeps the copy honest.
