# Design: AURO-158 seeded week and evidence pack

## Interfaces

No TypeSpec or `.proto` change.

## Data changes

All of them are seed rows and one file. There's no migration or backfill.

**The week's days.** The week has six working days, always Monday to Friday and one Saturday.
- Usually they're the 7 days before the clock's own Ottawa date, with its Sunday left out.
- On a Sunday reset, those 7 days start on a Sunday. So the working days are the 8th day back (a Saturday) and Monday to Friday, and the Saturday just before the reset stays empty.
- Either way, the oldest row is at least 6 days before the newest, which AURO-63 needs.

**The week's rows.** Each row is keyed to a weekday, not to a day number. So every reset holds the same rows, and only their dates move.

| Weekday | Rows |
|---|---|
| Monday to Friday | The intake agent's route to Model Y and its case search. Its held case update, Jordan's answer, and the retry when approved. Copilot's read, provisional then confirmed: an applicant file for Maya on Monday, Wednesday and Friday, the policy library for Jordan on Tuesday and Thursday. The Applicant helper's search through the hook. The Applicant helper's search for Maya through the gateway |
| Monday, Tuesday | Model X for internal data |
| Wednesday | Jordan denies the intake agent's update, so it has no retry |
| Thursday | The Applicant helper's held update for Maya, approved by Jordan, then retried. The Applicant helper stopped from sending Maya's case file, as the demo's live deny is |
| Friday | The Applicant helper stopped from exporting an applicant file |
| Saturday | Copilot's read of the policy library for Jordan, provisional then confirmed, and the Applicant helper's search for Maya through the gateway. Three rows |

**The week's clock.**
- A row's time is 09:00 Ottawa time on its weekday's date, plus its slot's base minutes, plus 0 to 25 minutes. The extra minutes come from `md5(weekday || ':' || slot)`. That gives the same times on every reset and on any Postgres version, which `hashtext` doesn't promise.
- It's converted with `AT TIME ZONE 'America/Toronto'`. Slots keep their order within a day, so a retry follows its hold.
- Each approval takes its times from its hold's, not from extra minutes of its own:
  - It's requested at the hold.
  - Its notification is sent 1 minute later.
  - Jordan answers 10 minutes after the hold.
  - The retry comes 15 minutes after the hold.

  So Jordan's answer always falls between the hold and the retry, for the intake agent's approvals and the Applicant helper's alike.
- Ids are `1000 + weekday × 100 + slot`, with Monday as 1 and Saturday as 6. No code or test reads them.
- The pack's `period_start` is the first working day's date, so it covers the oldest row.
- The seed makes partitions from its clock less 9 days, not 8, so a Sunday reset's Saturday has its month.

**The Applicant helper for Maya.** These are `gateway` rows by `applicant-helper` (`…0005`), on behalf of `maya.chen` (`…0001`), identification `signed`:
- Searches on `case-system.search-cases`, `allow` by `applicant-helper-uses-case-tools`.
- Thursday's `call` on `case-system.update-case`, `pending` under `case-updates-need-approval`.
- Its approval, `approved` by Jordan about 10 minutes later, with `on_behalf_of_id` and `context.reason` as a live one has.
- A `teams` notification already sent, so the notifier sends nothing after a reset.
- The `allow` retry, carrying the same `approval_id`.

The approval gets no `approvals.token` row. An approved approval with a live token for the same agent, person, action and resource lets a held call through without a new approval (`internal/approvals/queries.sql`, `FittingApprovals`). With a token, the demo's live update would pass without Jordan.

**The figures this gives** (the unit test pins them):

| | Allowed | Blocked | Sent for approval |
|---|---|---|---|
| Auro gateway | 24 | 1 | 7 |
| Live hook | 5 | 2 | 0 |
| Activity check | 3 | 4 | 0 |

Decisions count as `/decisions` lists them: a row the audit record superseded doesn't count, so Activity check counts 7 reads, not 14 rows (`ListDecisions`, `internal/decisionlog/queries.sql`). There are 53 rows in all. Approvals: 7 requested, 5 approved, 1 denied, 1 pending (scene 4's).

**The hook and Copilot rows** are labelled (task 0.1, mthahzan on #412). Neither the hook nor Connect is live in this deployment. So every hook and Copilot row's `reason` starts with "Illustrative:", the week's and scenes 1's and 2's alike, and no `findings` key is added. The figures stay the same, and so does every locked suite, which compares a reason only with what's stored.

**The pack.**
- The PDF is rebuilt from the database after the final `make db-reset`, under a new name, `demo/northwind/evidence/northwind/privacy-act-starter.pdf`, and the old sample is removed from the repo.
- Its new name keeps both files side by side in an environment's volume. So each build's seed finds its own file, and rolling back stays the earlier build and a reset.
- It uses the console's labels: Auro gateway, Live hook, Activity check.
- It has no SAMPLE stamp.
- The Integrity section says the tamper check comes with V-001, or goes.
- The "Access review" line goes, because the seed writes no access review.
- Under the Live hook and Activity check figures: "Illustrative: Live hook and Activity check aren't live in this deployment."
- The period reads "the seeded week".
- The seed's `storage_key` and `sha256` change together, and so does `docs/DEPLOYMENT.md`'s statement for DAE.

The figures come from two counting queries, run in `psql -U postgres -d auro` right after `make db-reset`, so the whole log is the seed's:

```sql
-- Decisions by entry point and result, as /decisions lists them.
SELECT d.entry_point, d.result, count(*) FROM decisions.decision d
WHERE NOT EXISTS (SELECT FROM decisions.decision s WHERE s.supersedes_id = d.id)
GROUP BY 1, 2 ORDER BY 1, 2;

-- Approvals by status.
SELECT a.status, count(*) FROM approvals.approval a GROUP BY 1 ORDER BY 1;
```

A script makes the PDF (task 0.3, mthahzan on #412): `demo/northwind/evidence-pack.py`, beside the seed and outside `evidence/`, so it's never copied into a volume.
- It uses only Python's standard library and writes plain PDF objects in Helvetica, so it needs no package. It runs with `python3 -I`, with no uv project.
- Its figures are constants at the top, the ones the weekday unit test pins.
- It writes no creation date, so the same figures always give the same SHA-256.

## Test strategy

T1, so no locked tests.
- **New unit tests.** `internal/registry/northwind_test.go` checks the six `(unit test)` scenarios. It seeds on AURO-63's two clocks, on a Sunday, a Monday and a Friday, and twice on one clock.
- **Locked suites, run by hand.** AURO-63's and AURO-64's locked folders run with `go test -tags acceptance`, because CI doesn't run an archived change's suite.
- **The pack, by walkthrough.** After `make db-reset`, the PDF's figures are compared with the two counting queries, and its text is checked for "SAMPLE".
- **When the change archives.** `openspec/specs/demo-environment/spec.md`'s Purpose gains a line: scenarios marked "(unit test)" are unit tests, neither locked nor run on UAT.

## Non-functional requirements

- **Privacy:** seeded rows hold metadata only (ADR-022). The pack shows counts, never a person's name beyond the seeded staff.
- **Performance, security, accessibility:** N/A.

## Rollout and rollback

1. **The final PR into `develop`.**
2. **DAE.** Copy the new PDF into DAE's `evidence-packs` volume, as `docs/DEPLOYMENT.md` step 11 does, and check that the printed SHA-256 is the seed's. Then DAE needs the new pack row, one of two ways:
   - a rebuild of its database, with Thahsan's go-ahead, as "Adding the Authorizer to the running DAE" steps 3 to 5 do, or
   - the statement this change adds to "Adding evidence packs to the running DAE", which points the existing row at the new file and hash.
3. **UAT.** The frozen branch that carries this change needs AURO-63 (`f92ae3b`) first, because UAT's `hotfix-0.2.1` doesn't have it. Before the release's reset, copy the new PDF into UAT's volume, as step 13 does, and check the SHA-256. Then the tech lead releases it with a reset.
4. **Check.** `/evidence` downloads the new file in both environments.

Steps 11 and 13 say the copy runs once per VM. They change to say it runs again whenever the pack's file changes.

**Rollback.** Deploy the earlier build and reset. The old file is still in the volume under its own name, so the earlier seed's hash matches it. On DAE, put the row back with the earlier statement.

## Observability

The seed logs nothing. After a reset on DAE or UAT, three checks show within the hour whether something is wrong:
- The walkthrough's Frame query gives a span of at least 6 days.
- `/decisions` pages back to rows six days old, with the Applicant helper's rows for Maya among them.
- `/evidence` downloads the pack. A file that's missing or doesn't match answers 500, and the registry logs `evidence.file_failed` with the pack ID.

## Risks

- **The file isn't copied before a reset.** The evidence beat then answers 500. Rollout steps 2 and 3, and task 5.2, copy it first and check its hash.
- **A reset in the evening could fall before the pack's period.** Both come from the same Ottawa dates, and a unit test seeds at 2026-12-01T00:30:00Z, which is 19:30 in Ottawa.
- **The PDF goes stale.** The unit test pins the figures, so a later change to the seed's rows fails until the PDF and the test are updated together.
- **The decision on 0.1 comes late.** Groups 1, 2 and 4 don't wait for it.

## I'm not sure about

Settled:
- **The Applicant helper or AURO-150's intake agent.** It's the Applicant helper. Piyal ran AURO-122's tasks 5.6 and 5.7 on UAT on 23 Nov, with the helper acting for Maya, and both passed (mthahzan, #405).
- **Freezing the counts.** Yes. The weekday unit test pins both queries' results (mthahzan, #405, S1).

Answered by mthahzan on #412, 25 Nov, and agreed by Chamika:
- **The hook and Copilot rows.** Label them, scenes 1 and 2 included.
- **The illustrative label.** It also goes under the PDF's Live hook and Activity check figures, and the presenter says it at the Frame beat (AURO-123's walkthrough, task 4.4). The console doesn't change.
- **How the PDF is made.** By a standard-library script, as above.
- **Reads or rows.** Reads, as `/decisions` lists them.
- **The should-dos.** All four are out, and go on a post-demo ticket.
- **The browser's time zone.** The presenting machine is set to Ottawa's (`America/Toronto`) for the recording on Mon 30 Nov and for the demo (task 4.4).
- **When the reset runs.** On that day's Ottawa date, so after 00:00 in Ottawa, 10:30 in Colombo, and within a day of the demo, because scene 4's approval expires a day after the seed (task 4.4). The scenes stay where they are, because AURO-63's harness needs the newest row in the day before the clock.
- **A seeded deny for Maya.** Thursday's deny is the Applicant helper's, for Maya. The rule, the reason and the figures stay the same.
