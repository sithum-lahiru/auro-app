# Deviations: AURO-162 the console API's policies, summary and approval tabs

## `-SummaryCounts`

- **Low: `registry.Reader.AIInUse` refuses a principal type it doesn't count.** The plan's query counts apps, agents and vendor agents, and its Go maps each to a field. Deleting the SQL's `type IN (...)` left every test green, because the Go ignored a `person` row anyway, so the filter had no test. The Go now returns an error for any other type, which the summary answers as a 500. Only a query that stopped filtering can reach it, so it changes nothing a caller sees, and deleting the SQL filter now fails `TestAIInUse`.
- **Low: group 2 is two sub PRs.** `-Summary` measured 946 changed lines as one, so tasks 2.1 and 2.2 are `-SummaryCounts` (541) and `-Summary`, as tasks.md's order table allows.

## `-Summary`

- **Low: "half-open" uses a microsecond, not a nanosecond.** The scenario puts a row "one nanosecond before `to`", but Postgres keeps timestamps to the microsecond, so that row would be stored at `to`. The decision log's reader test and the handler's test put it, and a row just before `from`, one microsecond away. The scenario's meaning, `[from, to)`, is unchanged.

## `-Policies`

- **Low: an empty key's cursor reads back.** Task 1.1 says `ParseKey` refuses an empty key. But `registry.policy.key` may be `''`, the `paged` flag already lists it on the first page, and a page that ends on it at `limit=1` handed out a cursor the next request refused with 400 (Thahsan, #427). `ParseKey` now accepts `key:` with nothing after it, a test pages past the empty key, and the `key:` prefix is still what tells the cursor apart.

## `-Tabs`

- **Low: the sub PRs' reviewers are Thahsan and Piyal (task 0.4).** The plan asked one peer to keep time for same-day reviews. Sabesan requested Thahsan as well as Piyal on each sub PR, and Thahsan reviewed and approved each one, with housekeeping points that the next sub PR carried.
- **Low: #431's handler values are tested here.** #431 was at 598 of 600 lines, so `TestPolicyFieldsOverHTTP`, which checks every field the policy handlers copy by value, came with this sub PR instead. Its tests had checked that the fields were present, so a field copied from the wrong one, such as the description from the Cedar source, passed.

## `-Seed`

- **Low: 3.3 and 3.4 went in a sixth sub PR, `-Seed` (#447).** tasks.md's order table put them in `-Tabs`. `-Tabs` reached 582 of 600 lines with #431's carried tests and fixes, and 3.3 and 3.4 needed 57 more, so they went in a sub PR of their own on top of it.

- **Low: right after a reset, the default 24 hours holds the seeded week's last day too.** design.md's walkthrough says it holds only the scenes' rows. AURO-158 (#412) rewrote the seeded week after this plan, and its last day now falls inside the first 24 hours: on 26 Nov, right after `make db-reset`, the default range held 12 rows, five scene rows and seven from the week's last day. The walkthrough still checked `from` 8 days back, which covers the whole week. Task 4.3's note for AURO-39's owner still holds: after the Fri 27 Nov reset, every seeded row is over a day old by Tue 1 Dec.
- **Low: task 0.2 had no answer when `-Seed` went up, on freeze day.** The plan asks Kishon and Kasun first, because AURO-123 lists both files as stop-and-amend. AURO-158 (Kishon) had merged as #412 and hadn't touched the policy or apply rows. AURO-123 (Kasun) shows Done on Plane, but Kasun reopened it on 24 Nov: its plan is still in flight on `AURO-123/kasun/UatBringUp`, with the acceptance run on Fri 27 Nov, and its stop-and-amend list (its design.md:77) still names `coolify.uat.yaml` and `seed.sql`. #447 said both tickets were Done and neither file was in flight. That was wrong for AURO-123, read from Plane's state alone, and is corrected here. So Kasun's yes is needed before this change merges to `develop`, and Kishon's is asked for too. Both said yes on 26 Nov, before the final PR. Kasun: "both are fine from AURO-123's side, so no need to wait", for the `coolify.uat.yaml` line and the seed `UPDATE`. Kishon: yes to the seed `UPDATE`.
- **Low: this change doesn't reach UAT on Friday.** design.md's rollout and task 0.2 said Thahsan picks this change into the next UAT cut, and Kasun's reset on Fri 27 Nov applies the seed. Kasun corrected that on 26 Nov. UAT runs `release-0.3.0`, and Friday's reset uses that branch's `seed.sql`, so neither the seed `UPDATE` nor the `coolify.uat.yaml` line reaches UAT on Friday. Both arrive with the next frozen branch, as does the rest of this change, which `release-0.3.0` doesn't hold. The compose default, `${AURO_ORGANISATION_NAME:-Northwind Housing Agency}`, means `auro-uat` needs no new Coolify value when they do.

## The final PR (#449)

- **Low: a key Postgres can't hold is a 400 or a 404, not a 500.** Thahsan found on #449 that a cursor decoding to `key:` plus invalid UTF-8 or a NUL, or a path like `GET /api/v1/policies/%FF`, reached Postgres, which refused the bytes (SQLSTATE 22021), so the caller got 500 `internal` and the log an ERROR. Only an admin or auditor sending a crafted value could reach it. `ParseKey` now refuses such a key as `ErrInvalid`, so the cursor gets `badCursor`'s 400, and `registry.Reader.Policy` returns `ErrNotFound` for it without a query, so the path gets the spec's 404 for an unknown key. No row can hold such a key, so no real page or policy is refused.
- **Low: the Coolify comment on `AURO_ORGANISATION_NAME` said an unset name shows none.** It shows Northwind Housing Agency, even when the Coolify value is blank, as decision 8 chose. The comment in both Coolify files now says so. `coolify.env.example` still doesn't list it, as decision 8 left it out.
