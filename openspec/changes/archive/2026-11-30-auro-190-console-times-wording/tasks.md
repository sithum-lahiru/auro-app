# Tasks: AURO-190 one format for times, and plainer request wording

Two sub PRs, times first, because the wording's tests read the new times. Each is estimated under 600 changed lines, and the largest part is tests. Sub PR 1 is the heavier: the helpers' rewrite and its tests, and five views and theirs. If it nears 600, tasks 1.4 and 1.5 move into sub PR 2.

## 0. Before code

- [x] 0.1 The plan's reviewer confirms T1, and each point beyond the ticket's words. Piyal answered on #473 on 30 Nov. T1 is agreed. `formatDate` stays in. Audit trail's Time reads "10:39" for today's rows, with the date in its title. The banner's title is the sentence. A call's tool goes in Action, with no Resource row. The banner's second line drops "Asked by …". Check: the plan PR is approved

## 1. Times (sub PR 1)

- [x] 1.1 `shared/utils/format.ts`: `formatTime`, `formatRecent`, `formatSpan` and `formatDate`, with no locale, `formatExpiresIn`'s unit from a fixed list, and `formatWaited` goes (design.md, decision 1). Check: `format.test.ts`, with fixed clocks, the turn of a year, and runs with `Intl` stubbed to en-GB, en-US and fr; "a span" and "a French browser"
- [x] 1.2 `ApprovalTable`'s Waiting: the end by status, "—" with none, the title, and the mono font (decision 4). Check: "the table's columns", "a decided row's wait", "an expired row's wait" and "a cancelled row"
- [x] 1.3 Time on Recent decisions and Audit trail: `formatRecent` in a mono `<time>`, with the timestamp as its title. `features/overview/utils/recent-time.ts` goes. Check: "a recent time", "a timestamp", "an en-GB browser" and "an en-US browser"
- [x] 1.4 The Overview tile's age: `formatSpan`, in the mono font, and `waitingAge` goes. It moves into sub PR 2, as the note above allows, because sub PR 1 reached 539 changed lines without it. Check: "the oldest age" and "the oldest is shown"
- [x] 1.5 Evidence's period through the new `formatDate`. `EvidencePackTable.test.tsx` stops building its expected text with `Intl`. Check: "a date"

## 2. Wording (sub PR 2)

- [x] 2.1 `shared/utils/asked.ts`: `askedLabel` and `askedSentence` (decision 3). The fixtures' tool takes the seed's name, "Update a case", in the Vitest files and in `e2e/approvals.spec.ts` and `direct-loads.spec.ts`. Check: `asked.test.ts`, "the table's columns", "a write's request" and `make e2e`
- [x] 2.2 `ApprovalPanelView`: a call's Action reads "Call · " and the name, with no Resource row (decision 5). Check: "scene 4 in the panel" and "a write in the panel"
- [x] 2.3 `PendingBanner`'s title: `askedSentence`. Its second line drops "Asked by …" (design.md, decision 3), so `PendingBannerSection.test.tsx` and `routes/-overview.test.tsx` change. Check: "the banner's title" and "an acronym in the request"
- [x] 2.4 `PolicyTiles`: each label with its detail after " · ", and the not-applied tile's label "Defaults not applied" (decision 6). `PolicyTiles.test.tsx`, `PolicyTilesSection.test.tsx` and `PoliciesScreen.test.tsx` find that tile by its new label, and the status chip keeps "Not applied". Check: "the tiles" and "no shared rules"
- [x] 2.5 `DecisionDetailView` reads `approvalStatusLabels`, and its own map goes. Check: "the decision panel"

## 3. Close

- [x] 3.1 By hand, on `make up` after `make db-reset`, beside the prototype's screens 01 to 04, in light and dark: Overview, Approvals' Waiting and Decided tabs, Audit trail and Policies. Then again with Chrome's language set to English (United Kingdom). Check: screenshots on the final PR, and each decided seeded approval reads "10 min"
- [x] 3.2 `make check` and `make e2e`, then `/self-review` and the final PR into `develop`, which archives this change. Check: the archive's `console` spec has the four added requirements
