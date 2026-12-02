# Tasks: AURO-192 live refresh

About 550 changed lines with tests, so two sub PRs into the feature branch, `-Polling` then `-Overview`, and one final PR. `-Polling` came to over 600 lines, so the tab cut in 1.4 is its own sub PR, `-Tabs`. AURO-190 (#486) was still open, so `-Overview` became `-Clock` (2.1 and 2.3) now and `-Times` (2.2) on top of #486.

## 0. Before code

- [x] 0.1 Thahsan approves the plan PR, and answers "I'm not sure about". Check: his approval is on the PR
- [x] 0.2 Merge `develop`, and see whether AURO-189 (#487) and AURO-190 (#486) have landed. `-Overview` waits for #486. Check: `make check` passes on the feature branch

## 1. Polling (first, `-Polling`)

- [x] 1.1 `shared/constants/refresh.ts`, `shared/utils/activity.ts` and `shared/hooks/use-refresh-interval.ts`, with `onePageOnly`. Check: unit tests for idle after 15 minutes, resuming on a key press, and false once a second page is loaded
- [x] 1.2 `useApprovalsListQuery`, `useWaitingTabCountQuery` and `useWaitingCountQuery` take the interval and `meta: { refresh: true }`. Check: "a decision made elsewhere", "Waiting's count on another tab", "a hidden tab doesn't ask", "idle pauses refresh" and "a failed refresh keeps the list" pass
- [x] 1.3 `usePendingApprovalsQuery`, with `onePageOnly`, and `useRecentDecisionsQuery`. Check: "a new approval" passes, apart from the tile, which 2.1 does, and a unit test shows the pending list stops polling once it follows a second page
- [x] 1.4 `onePageOnly` on `useApprovalsListQuery`, and the cleanup that cancels the tab's fetches and cuts it back to its first page when it's left. Check: "a second page stops refresh" and "leaving a tab drops its later pages" pass, with a Load more still in flight at the switch
- [x] 1.5 On resume, refetch the queries with `meta.refresh` once. Check: "idle pauses refresh" asks once at the key press
- [x] 1.6 Check each polled Section shows its data, not its error, when a refresh fails after a good load. Check: a test per Section, and any Section changed is named on the PR

## 2. The Overview and times (second, `-Overview`, on top of #486)

- [x] 2.1 `use-focus-clock` becomes `use-refresh-clock`, ticking on `refreshEvery` while in use and visible. Check: the tiles requirement's scenarios all pass, the three new ones included: on refresh, while idle and on resume
- [x] 2.2 `shared/hooks/use-minute.ts`, called in `ApprovalInboxSection`, `ApprovalPanel`, `PendingBannerSection` and `SummaryTilesSection`. `now` goes to `ApprovalTable`, `ApprovalPanelView` and `PendingBanner`, and `SummaryTilesSection` formats the oldest age from it. Check: "a minute passes", "the oldest age moves" and "an expiry counts down" pass
- [x] 2.3 Playwright: "the approval leaves the inbox in the browser", in `approvals.spec.ts` with `page.clock` installed before `page.goto`. Check: it passes in `make e2e`, or it's logged as a deviation and moved to 3.1

## 3. Close

- [ ] 3.1 By hand on `make up`, with no Ollama: Maya on `/overview` and Jordan on `/approvals` in two browsers. Jordan decides scene 4's approval, and Maya's banner, tiles and badge change within 10 s with no input. Then a hidden tab and a 15-minute idle, in DevTools' Network panel. Then, with keyboard focus on scene 4's row on Maya's Waiting tab, Jordan decides it, and note where focus lands. Check: a short screen recording on the final PR, and where focus landed, named on it
- [ ] 3.2 Thahsan gives the cue cards the beside-Teams pointer line (design, Rollout). Check: he confirms it on the final PR
- [ ] 3.3 `/self-review`, then the final PR into `develop`, to Thahsan, which archives this change
