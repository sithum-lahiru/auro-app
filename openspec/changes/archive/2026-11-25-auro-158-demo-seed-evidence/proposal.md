Tier: T1

# AURO-158: seeded week and evidence pack for the demo

Plane: AURO-158, "Seeded week and evidence pack: make them right for the demo". Author: Kishon (`kishon`). Found by Chamika on a local run, 23 Nov. Due Wed 25 Nov, before the code freeze on Thu 26 Nov.

## Problem

The demo opens on Northwind's seeded week and ends with the evidence pack, and Priya reads both. Three things give it away:

- **The week isn't the live demo's shape.** Every seeded gateway row is the intake agent with no person. The live beats are the Applicant helper acting for Maya: a search allowed, an update held and approved by Jordan.
- **The week looks generated.** `pg_temp.week_at` counts from the reset, less 7 days, plus 4 hours. So every day repeats the same slots at the same minutes, and a 10:00 reset puts them between 14:00 and 23:00 in Ottawa.
- **The pack doesn't match the seed.** Every page says "SAMPLE, NOT GENERATED". Its gateway line is 42 / 3 / 1 where the seed has 21 / 1 / 7. The ticket's 23 / 2 / 8 is the seed plus one live run.

Thahsan, 23 Nov, chose to rebuild the pack from the seed (option 1).

Tier T1: rows in the seed and one static file. No contract, schema, migration or request-path change. It isn't T0, because AURO-63's locked scenarios check these rows. They aren't changed, and the new scenarios are unit tests.

## Non-goals

- V-003's generator. The pack stays a file the seed points at.
- Any new column or table, such as one to mark a row as illustrative.
- The hook's or Connect's code. Their seeded rows are only kept, labelled or dropped, as task 0.1 decides.
- The ticket's should-dos (more staff, a seeded deny of an unapproved model, the Model X to Model Y wording, more Copilot variety), unless task 0.1 brings them in.

## Blast radius

| Kind | Touched |
|---|---|
| Seed | `demo/northwind/seed.sql`: the week's functions and rows, the Applicant helper's rows, the pack's `storage_key`, `sha256` and comment |
| Files | `demo/northwind/evidence/northwind/privacy-act-starter.pdf`, new, replacing `privacy-act-starter-sample.pdf` in the repo |
| Docs | `docs/DEPLOYMENT.md`: steps 11 and 13, which copy the file, and "Adding evidence packs to the running DAE", with its key and hash |
| Environments | A copy of the new file into DAE's and UAT's `evidence-packs` volumes, before each one's reset |
| Tests | `internal/registry/northwind_test.go`, new unit tests |
| Rows | `decisions.decision`, `approvals.approval`, `approvals.approver`, `approvals.notification`, as seeded. No schema change |
| Specs | `demo-environment`: two added requirements |
| Contracts, endpoints, jobs, flags | None |

Clashes:
- **AURO-123** (Kasun) rewords `demo/northwind/WALKTHROUGH.md` step 15, which calls the pack "the sample evidence pack". This plan leaves the walkthrough to AURO-123 and asks Kasun to drop "sample" there. AURO-123 also edits `docs/DEPLOYMENT.md`'s UAT sections, where step 13 is, so the two changes agree that wording first.
- **AURO-149** adds `arguments_hmac` to live tool calls' `findings`. The seeded calls won't carry it.
- **AURO-150**, the intake agent fallback, isn't needed. The Applicant helper passed on UAT on 23 Nov.
