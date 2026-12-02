# Design: AURO-192 live refresh

## Interfaces

No contract change. New console modules:

```ts
// console/src/shared/constants/refresh.ts
/** How often a visible, in-use console asks again. */
export const refreshEvery = 10_000;
/** No input for this long pauses refresh until the next input. */
export const idleAfter = 15 * 60_000;

// console/src/shared/utils/activity.ts (no React)
export function isIdle(): boolean;
export function subscribe(listener: () => void): () => void;

// console/src/shared/hooks/use-refresh-interval.ts
/** `refreshEvery`, or false while idle. Hooks pass it to `refetchInterval`. */
export function useRefreshInterval(): number | false;
/** `refetchInterval` for an infinite list: false once a second page is loaded. */
export function onePageOnly(interval: number | false): (query: Query) => number | false;

// console/src/shared/hooks/use-minute.ts
/** The clock reading, in ms. A new reading is taken at each minute boundary. */
export function useMinute(): number;
```

`use-focus-clock.ts` becomes `use-refresh-clock.ts`, with the same signature.

## Decisions

1. **TanStack's `refetchInterval`, not a timer of our own.** Each polled hook passes `useRefreshInterval()`. TanStack already skips a hidden tab, because `refetchIntervalInBackground` defaults to false, and it already keeps the last data when a refetch fails. It schedules the interval per observer, so every hook whose key should move polls itself. That includes `useWaitingTabCountQuery`, which on Decided or All watches a key no list polls.
2. **Idle pauses refresh in the browser.** The registry touches `last_seen_at` on any request (`internal/auth/auth.go:220`), so a console that polls forever would never meet the one-hour idle rule. `activity.ts` notes the last `pointerdown`, `pointermove`, `keydown` and `wheel`, throttled to once a second, and reports idle after `idleAfter`. The hook reads it with `useSyncExternalStore`. On the next input, the polled queries refetch once at once, picked by `meta: { refresh: true }`, and the interval resumes. Nothing on the server changes.
3. **One page only.** `onePageOnly` stops a list's polling while `pages.length > 1`. That covers long Decided and All tabs after Load more. TanStack keeps a tab's cached pages when someone switches away, so `useApprovalsListQuery` cuts the tab it leaves back to its first page, in a `useEffect` cleanup keyed on the tab. The cleanup first cancels any fetch on that key (`cancelQueries({ queryKey, exact: true })`), because a Load more or refetch still in flight would write its later pages back over the cut. Then `setQueryData` slices `pages` and `pageParams`. Coming back to a tab then reads like a reload, which starts at the first page, and its polling resumes. `usePendingApprovalsQuery` follows every page, so it stops polling above 200 pending, which Northwind never reaches.
4. **Audit trail doesn't poll.** `useRangeStart` moves `from` only on focus, back online or a new filter, and the list sends no `to`. A poll with `from` held still would widen "Last hour" until it covers everything since the range was picked. Recent decisions on the Overview has no range, so it polls.
5. **The Overview's `now` moves on each refresh.** `use-refresh-clock` takes a reading on mount, on focus as today, and on a `refreshEvery` timer while `useRefreshInterval()` isn't false and the tab is visible. It also takes one on resume from idle, when `useRefreshInterval()` turns from false to a number, so the tiles don't trail the banner by a tick. The rule is the one focus follows today: a later minute takes a new reading, and the same minute calls `onSameMinute`, which refetches both spans. The summaries keep `refetchOnWindowFocus: false` and get no interval of their own.
6. **Times are passed in.** The four Sections that show a moving time call `useMinute()`. Three pass `now` to their View, and the View passes it to the age or expiry helper. `SummaryTilesSection` formats the tile's oldest age from `useMinute()`, not the refresh clock, so it moves with the other ages. A View stays props-in. `useMinute()` returns the clock reading, not the start of the minute, so the first render reads as it does today. The time moves once a minute even when a poll returns the same data and nothing else re-renders.

## Test strategy

T1, so there are no locked tests. Vitest with `vi.useFakeTimers()` covers each "(unit test)" scenario, on the Section tests' MSW handlers. Visibility is driven by `focusManager.setFocused`. The existing Overview tiles tests stay, and "the spans stay equal" runs before the first tick. Playwright adds one check to `approvals.spec.ts`. It calls `page.clock.install()` before `page.goto`, so TanStack's `setInterval` is the fake one, and the stubbed API drops the row on its second answer. `make check` and `make e2e` run them.

By hand on `make up`, with no Ollama: two browsers, Maya on `/overview` and Jordan on `/approvals`. Jordan decides scene 4's approval. Within 10 s Maya's banner, tiles and badge change with no input.

## Non-functional requirements

- **Performance:** a visible, in-use Overview makes 5 requests every 10 s: pending approvals, the waiting count, Recent decisions, and two summary spans. Approvals makes 2 on Waiting, and 3 on Decided or All, where the Waiting tab's count has its own key. A hidden or idle console makes none.
- **Security:** the idle rule still ends a session left open. Polling runs for 15 minutes after the last input, and then the registry's hour starts, so a visible console left open ends about 75 minutes after the last input, not 60. The absolute 8-hour limit is unchanged.
- **Accessibility:** updates aren't announced, as today. What happens to keyboard focus when a poll removes the focused row isn't known yet (see Risks).
- **Privacy:** N/A. The same data is asked for more often.

## Rollout and rollback

Console only, embedded in the registry image. It reaches UAT in Thahsan's cut from `develop` after Thu 3 Dec. Rollback is reverting the commit.

- The console beside Teams pauses after 15 minutes with no input on it. The demo's cue cards get a line to move the pointer over the console just before the beside-Teams scene.
- If `-Polling` ships alone, the Overview's waiting tile stays at 1 after the banner has gone, because 2.1 does the tile. Then `/approvals` sits beside Teams for the demo, not `/overview`.

## Observability

Nothing new is logged, but each poll writes one `api.request` line (`internal/api/middleware.go:151`), so an open Overview adds about 1,800 an hour. The check within the hour is the by-hand pass above on UAT after the cut.

## Risks

- **More load on `/summary`:** two counts per visible Overview every 10 s. 10 s stays for now, and it's one constant to change once there are real `/summary` timings after the demo.
- **A refreshed list moves under a reader:** new rows land at the top of the Decided and All tabs and Recent decisions. The open panel stays, and it's keyed by id.
- **Focus on a removed row, unverified.** `Table` doesn't handle a focused row leaving the collection, and nobody has checked what React Aria does then. If focus drops to `body`, a keyboard user on the Waiting tab loses their place when someone else decides. Task 3.1 checks it. A fix in `Table` is a deviation.
- **A note left in the panel is lost when the session ends, accepted.** Any query's 401 sends the browser to sign in (`query-client.ts:18-23`), and the note lives only in the panel's state. Today a visible tab asks nothing on its own, so the decide mutation sees the 401 first and keeps the note. With polling, an approver who half-types a reason and steps away for over 75 minutes comes back, moves the mouse, and the resume refetch leaves the page before they can press Approve. Nothing is decided wrongly, and `return_to` reopens the same approval. The "session ended" scenario now only covers a decision sent before any poll or resume sees the 401.
- **Clash with AURO-190:** see the proposal. `-Overview` is built on top of #486.

## Stop and amend

- Any registry change, such as not touching `last_seen_at` for polls. That's auth, and T2.
- Server push in place of polling.

## I'm not sure about

Kishon's open points, answered by Thahsan in the plan review:

- **The load from 10 s polling.** Keep 10 s for now, and revisit with real `/summary` timings after the demo.
- **Should Audit trail poll?** No, not in this ticket (decision 4).
- **The 15-minute idle limit.** 15 minutes and pointer movement are both fine. The 75-minute effect is under Security.
- **Playwright with a fake clock.** It should work with `page.clock.install()` before `page.goto`, unrun. If it doesn't, the check moves to the by-hand pass, and that's a deviation.
- **`activity.ts` in `shared/utils/`.** Fine: it's React-free and isn't network access.
- **`-Polling` alone if Thu 3 Dec slips.** Yes, with the rollout note on the waiting tile.
