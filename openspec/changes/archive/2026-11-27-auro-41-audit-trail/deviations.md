# Deviations: AURO-41 the Audit trail screen

## The change goes as two sub PRs

- **Severity:** Low
- **Plan:** tasks.md estimates about 500 changed lines for the whole change, and names two sub PRs, groups 1 and 2, if it passes 600.
- **What happened:** group 1 alone came to 605 lines by `scripts/check-pr-size.sh`, which counts the plan's files too, so it was over the cap as well. Task 1.4, the header, moved to the second sub PR to bring it under. Group 1 goes as `-Range` with tasks 1.1 to 1.3, and `-Panel` follows with task 1.4 and group 2.
- **Effect:** the final PR has two sub PRs behind it, and the header lands with the panel. Nothing else changes.

## The filter's two e2e checks were renamed in group 1

- **Severity:** Low
- **Plan:** task 2.3, in group 2, renames the two checks in `console/e2e/direct-loads.spec.ts` that find the filter by the name Source.
- **What happened:** task 1.3 renames the label to Entry point, which would leave `make e2e` failing between the two sub PRs. The two checks were renamed with it. The new direct load of `/decisions?range=24h&result=deny` stays in task 2.3.
- **Effect:** `make e2e` passes on each sub PR.

## Kept rows are dimmed, and an empty list waits

- **Severity:** Low
- **Plan:** design.md, decision 3, keeps the old rows on screen with `placeholderData: keepPreviousData` until the new ones arrive, and says no more.
- **What happened:** the placeholder also applies when the range or a filter changes, not only on focus. Two things were added so it never misleads. When the placeholder is an empty list, the Section shows the spinner, so it doesn't say "Nothing in the last 24 hours." before that answer is in. While the rows are a placeholder, the table is dimmed and marked `aria-busy`, which lands in the second sub PR to keep the first under the cap.
- **Effect:** a filter change keeps the last rows, dimmed, where it used to show the spinner. Each has a unit test.

## The identity labels live in the decisions feature

- **Severity:** Low
- **Plan:** task 0.2 has the two Views import the identity labels from wherever they live on `develop`, expecting AURO-40's `shared/constants/approval-labels.ts`.
- **What happened:** AURO-40's panel hadn't reached `develop` when the build started, so `identificationLabels` is in `features/decisions/constants/labels.ts`, with AURO-40's wording.
- **Effect:** whichever of AURO-40 and AURO-41 reaches `develop` second moves the labels to `shared/` and drops its copy. AURO-40 landed first (#462), so after merging `develop` the panel imports `shared/constants/approval-labels.ts` and this feature's copy is gone.

## The clock is also read on a filter change and a reconnect

- **Severity:** Low
- **Plan:** design.md, decision 3, reads the clock on mount, on a range change and on focus.
- **What happened:** Thahsan's review of #457 showed two more ways to ask a list from an old reading. A filter change makes a new list, and a reconnect refetches the one on screen, and with no `to` either would cover more than its range. The reading is now retaken on any change to the range or a filter, and when the network comes back.
- **Effect:** "1 h" never lists more than about an hour. Each has a unit test. A change in the same minute keeps the same `from`.

## The Answer row drops the result when the reason opens with it

- **Severity:** Low
- **Plan:** design.md, decision 7, lists Answer as the result in text and the reason.
- **What happened:** the engine's reasons open with the result, as "Blocked by …" and "Allowed by …" do, so the row read "Blocked · Blocked by …" on the by-hand pass. When the reason already opens with this row's result, the row shows the reason alone. Thahsan agreed on #458.
- **Effect:** most rows have no "result ·" prefix. The row still opens with the result word, and the chip above shows it. The seed's reasons that open "Illustrative:" don't match, so they keep both.
