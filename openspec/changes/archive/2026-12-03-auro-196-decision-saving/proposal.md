Tier: T1

# AURO-196: Show that a decision is saving

Plane: AURO-196. Author: Kishon (`kishon`). Found in the same read-through as AURO-192, on `develop` at `dd941a13`. AURO-189 calls it "the disabled buttons (ticket 3)", which was never filed.

## Problem

An approver who presses Approve or "Deny with reason" in the approval panel sees nothing happen that they can read. The demo is Tue 8 Dec, and Thahsan cuts the next UAT version from `develop` on Thu 3 Dec.

1. **Both buttons just grey out.** Each gets `isDisabled` while the decision saves (`ApprovalDecideView.tsx:58-63`). They fade to 50%, with nothing to say which was pressed or that anything is happening. A disabled button can't hold focus, so a keyboard user's focus drops off the one they pressed.
2. **Saving takes longer than the request.** Success waits for the approvals lists, the decisions lists and the pending decision to refetch, so the row has gone by the time the panel closes (`use-decide-approval-mutation.ts:33-53`). On UAT that's the POST and several GETs, all shown as greyed-out buttons.
3. **Close and Escape do nothing while it saves, and nothing says so.** `close()` returns early on purpose, so a refusal has somewhere to show (`ApprovalPanel.tsx:49-54`).
4. **The Reason box stays editable while it saves.** Text typed after the press isn't sent, and nothing shows that. After a 409 or 404 the buttons go, and the box is still editable (issue 10 on the list, folded in here).

Tier T1: console only, with no contract, schema or request-path change. It isn't T0, because it adds a console requirement and a `Button` state that `console-primitives` doesn't cover. The decide scenarios in "Approvals inbox" aren't tagged "(unit test)", so they count as locked, and this adds a requirement of its own rather than changing that one.

## What changes

- **The pressed button is pending.** It uses React Aria's `isPending`: it keeps focus, can't be pressed again, is announced as busy, and shows a spinner beside its unchanged label. The other button is disabled.
- **The Reason box is read-only** while a decision saves, and once a 409 or 404 has taken the buttons away.
- **The panel's Close shows as disabled** while a decision saves. Escape is still ignored, as today.
- **The end is unchanged:** on success the panel closes and focus goes to the first row, and on a refusal the panel shows the Problem's title with the note kept.
- **`Button` gets a pending look** from `data-pending`, so any later screen gets the same one. `TextArea` gains `isReadOnly`, and `DetailPanel` gains `isCloseDisabled`.

## Against the mockup

The mockup draws no pending button and no read-only field, so both looks are new. No field in the console has a read-only state today, and decision 4 draws one on the canvas colour with muted text. Nabeel sees the spinner and the read-only note before they're built (tasks.md, 0.2). The disabled Close uses the look a disabled button already has.

## Non-goals

- Making saving faster. Closing the panel before the lists refetch would break "focus after a decision", which needs the row gone first.
- "Approving…" or "Denying…" in place of the label.
- Admins seeing Approve on approvals they can't decide (issue 8), which is AURO-197.
- Moving focus after a 409 or 404 takes the buttons away. That's today's behaviour, and it stays (design.md, "I'm not sure about").
- Any change to the API, the Teams card, or the panels on Audit trail and Policies.

## Blast radius

| Kind | Touched |
|---|---|
| Primitives | `console/src/shared/components/ui/`: `Button`, `Spinner`, `TextArea`, `DetailPanel`, and their tests |
| Views | `ApprovalDecideView`, `ApprovalPanel`, and the tests that hold a decision in flight, which change to the new hold: `ApprovalPanel.test.tsx`'s "holds while a decision is in flight", and `ApprovalInboxSection.test.tsx`'s "holds the panel while a decision is in flight, then shows a refusal in it", which waits for `toBeDisabled()` and so would time out on a pending button |
| Other screens | `LoadMoreTable`'s Load more already passes `isPending`, so it gains the spinner too, on Audit trail and Approvals |
| Specs | `console`: one requirement added. `console-primitives`: "The detail panel takes focus" modified, with its scenarios unchanged and two added, and two requirements added |
| Go, contracts, endpoints, tables, jobs, flags | None |

Clashes:

- **AURO-192** (Kishon) merged into `develop` as `c1cf8efb` (#501), so `useMinute` is already in `ApprovalPanel`. Task 0.3's merge brings it in.
- **AURO-191** (Piyal, plan #502 merged, first sub PR #507 open) changes `DetailPanel`'s heading to `Heading`. This change touches its Close button, a few lines below. It also changes the look of `LoadMoreTable`'s error, where this change adds a test. Whoever lands second keeps both.
- **AURO-197** (not started) will change `canDecide` in `ApprovalPanel`. This change leaves that line alone.
- AURO-213's plan uses `Button` and adds no state to it.
