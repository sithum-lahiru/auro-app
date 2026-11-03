Tier: T1

# AURO-82: scope locked tests to their change

Plane: AURO-82, "Run only a T2 change's own locked tests on its final PR".

## Problem

The `locked-tests` job runs every suite under `tests/acceptance/` on every T2 final PR. A locked suite pins what its own change promised, and nobody may edit it afterwards (ADR-008). AURO-67's suite asserts that the eight Postgres schemas hold exactly `contract.sql`'s tables and columns "and nothing else", and it pins the enum values. Once AURO-67 merges, the next T2 change that adds a table, a column or an enum value fails a test it can't edit, so its only way out is a deviation against a plan that isn't its own.

Who has it: whoever owns the next T2 schema ticket, and the tech lead who would have to resolve the deviation. Why now: AURO-67 is the first T2 change with a locked suite, so this has to land on `develop` before the next T2 final PR opens.

Tier T1: CI and docs only. No contract, schema or request-path change.

## Non-goals

- Changing which PRs run locked tests. It stays T2 final PRs only.
- Running older suites as regression tests, whether nightly or on `develop`.
- Editing, moving or retiring any locked test or `tests.lock`.
- Giving the suites a database or containers. That belongs to each change that needs one.

## Blast radius

| Kind | Touched |
|---|---|
| Workflows | `.github/workflows/ci.yml`, the `locked-tests` job only |
| Docs | ADR-008: the locked-tests bullet, one consequence and one alternative |
| Specs | `ci-gates`: the requirement "Locked tests are checked where the change lives" |
| Modules, tables, endpoints, jobs | None |

Clashes: AURO-67 (plan merged, implementing) touches none of these files. Its final PR passes under either version of the job, because its suite is the only one in the tree.
