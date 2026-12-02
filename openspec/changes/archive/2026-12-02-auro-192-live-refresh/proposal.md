Tier: T1

# AURO-192: Show new and decided approvals without a refresh

Plane: AURO-192. Author: Kishon (`kishon`). Found in a console and demo-path read-through on 1 Dec, on `develop` at `dd941a13`.

## Problem

Nothing in the console updates on its own. A query refetches only on mount, when the tab becomes visible again, or when this tab's own decide mutation invalidates it. Anything that happens somewhere else doesn't show:

- Jordan approves on the Teams card.
- Maya's agent opens a new approval.

On 8 Dec the console sits beside Teams. A window that's already visible never fires `visibilitychange`, so the audience watches the card turn Approved while the console beside it still says "Needs approval". The walkthrough's pass marks still pass, because each one is checked after going to the screen, and going there remounts the query.

Two smaller faults show the same thing:

- **The Overview's today tiles are fixed when the page loads.** Their span ends at the minute after a `now` that moves only on focus.
- **Times on screen never move.** "9 min" on Waiting and "Expires in 23 hours" are worked out when they render, and nothing renders them again.

Thahsan cuts the next UAT version from `develop` on Thu 3 Dec.

Tier T1: console only, with no contract, schema or request-path change. It isn't T0, because it adds a refresh rule to the console spec and changes when the Overview's tiles take their `now`.

## What changes

- **Polling.** While the tab is visible and someone has used it in the last 15 minutes, every 10 seconds the console asks again for:
  - each Approvals tab, and the Waiting tab's count
  - the sidebar's waiting count
  - the Overview's pending approvals
  - Recent decisions
- **One page only.** A list with a second page loaded stops polling until it's back to one page. Leaving an Approvals tab cuts it back to its first page, as a reload would.
- **Pause and resume.** With no pointer, key or wheel input for 15 minutes, polling pauses, and the next input asks once at once and resumes it. So the registry's one-hour idle rule still ends a session left open.
- **The Overview's `now`** also moves on each refresh, by the rule it already follows on focus, so both spans stay equal.
- **Times on screen** move each minute: a pending approval's Waiting, the waiting tile's oldest age, and the expiry line in the panel and the banner.

## Non-goals

- Server push, such as SSE or a websocket.
- Any change to the registry, including how a session's `last_seen_at` is touched.
- Changing what any screen shows, beyond the numbers updating. The one exception: an Approvals tab someone comes back to shows its first page only, as after a reload.
- The open approval panel's copy of its approval. If someone else decides first, Approve already gets the 409 and the "decided elsewhere" title.
- Audit trail. Polling it with `from` held still widens "Last hour" past an hour, and the ticket is about approvals.
- Evidence and Policies, which don't change during a demo, and a decision's detail.

## Blast radius

| Kind | Touched |
|---|---|
| Shared | New: `shared/constants/refresh.ts` (the interval and the idle limit), `shared/utils/activity.ts` (React-free input tracker), `shared/hooks/use-refresh-interval.ts`, `shared/hooks/use-minute.ts` |
| Hooks | `use-approvals-list-query`, `use-waiting-tab-count-query`, `use-waiting-count-query`, `use-pending-approvals-query`, `use-recent-decisions-query`, and `use-focus-clock`, which becomes `use-refresh-clock` |
| Sections | `ApprovalInboxSection`, `ApprovalPanel`, `PendingBannerSection` and `SummaryTilesSection` call `useMinute()`. `SummaryTilesSection` formats the oldest age from it, in place of the refresh clock |
| Views | `ApprovalTable`, `ApprovalPanelView` and `PendingBanner` take a `now` prop and pass it to the age or expiry helper. `SummaryTiles` is unchanged, since it takes `oldestAge` already formatted |
| Tests | Vitest with fake timers for each "(unit test)" scenario. `console/e2e/approvals.spec.ts`: one check with Playwright's clock |
| Specs | `console`: three requirements added, one modified (the Overview's tiles) |
| Go, contracts, endpoints, tables, jobs, flags | None |

Clashes:

- **AURO-190** (Kasun, final PR #486) renames the age helper to `formatSpan`, rewrites `ApprovalTable` and `ApprovalPanelView`, changes `SummaryTilesSection`, `SummaryTiles` and `PendingBanner`, and removes `tile-labels.ts`'s `waitingAge`. `-Overview` touches all of those, so it's built on top of #486, which will probably land first. AURO-190 also edits the console spec, but not the Overview's tiles requirement this plan modifies.
- **AURO-189** (Piyal, final PR #487) changes `Table` and `RecentDecisions`'s columns, not the hooks.
- **AURO-193** (Kasun, plan #489) updates the approver's Teams card when an approval is decided elsewhere. It's registry, bot and contract only, so no files are shared. It isn't in the 3 Dec cut, so on 8 Dec the approval is decided on the card, not in the console.
- **AURO-191** (unassigned) moves the stat tile and layout, and starts after this.
