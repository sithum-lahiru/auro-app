# Design: AURO-196 show that a decision is saving

## Interfaces

No contract change. Three primitives' props and one view's props change:

```ts
// console/src/shared/components/ui/TextArea.tsx
export type TextAreaProps = {
  // ...as today
  /** Shown and focusable, but not editable. */
  isReadOnly?: boolean;
};

// console/src/shared/components/ui/DetailPanel.tsx
export type DetailPanelProps = PropsWithChildren<{
  // ...as today
  /** Shows Close disabled. Escape still calls onClose, and the host decides. */
  isCloseDisabled?: boolean;
}>;

// console/src/shared/components/ui/Spinner.tsx
export type SpinnerProps = {
  label: string;
  /** Sized to the text and drawn in its colour, for inside a button. */
  inline?: boolean;
  className?: string;
};

// console/src/shared/components/domain/ApprovalDecideView.tsx
export type ApprovalDecideViewProps = {
  // ...as today, except:
  /** The answer being saved, if one is. Replaces isPending: boolean. */
  pendingChoice?: DecisionChoice;
};
```

`Button`'s props don't change: `isPending` already comes from React Aria's `ButtonProps`.

## Decisions

1. **`Button` draws the pending look.** With `isPending`, it renders its children and then `<Spinner inline label="In progress" />`. React Aria 1.22.1 sets `data-pending` and `aria-disabled="true"`, drops press handlers, and keeps focus. It sets no `data-disabled`, so the button keeps full opacity. `data-pending:cursor-wait` joins the base classes. React Aria gives a `ProgressBar` inside a pending button its id, and announces the button's label when pending starts and ends, if it has focus.
2. **The spinner draws in the text's colour.** Today's `Spinner` is `size-5` with an accent top border, which is invisible on a primary button. `inline` makes it `size-4`, with `border-current/30 border-t-current`.
3. **`ApprovalPanel` names the pressed answer.** It passes `pendingChoice={decide.isPending ? decide.variables?.choice : undefined}`. In `ApprovalDecideView`, the pressed button gets `isPending`, and the other gets `isDisabled`.
4. **The note is read-only while saving, and once stale.** `TextArea`'s `isReadOnly` goes to React Aria's `TextField`. `read-only:` classes draw it on the canvas colour, in muted text. No field has a read-only look today, so this one is new, and Nabeel sees it in task 0.2. `ApprovalDecideView` passes `isReadOnly={pendingChoice !== undefined || stale}`.
5. **Only the approval panel holds Close.** `ApprovalPanel` passes `isCloseDisabled={decide.isPending}`. Audit trail and Policies pass nothing, so their Close doesn't change. Escape still reaches `onClose`, as `console-primitives`' locked "close with Escape" requires, and `close()` still ignores it while a decision saves.
6. **Load more takes the same look.** It already passes `isPending`, and decision 1 gives every pending `Button` the spinner. That's what the ticket asks: "any later screen gets the same look".

## Test strategy

T1, so there are no locked tests. Vitest covers each "(unit test)" scenario. `ApprovalPanel.test.tsx`'s "holds while a decision is in flight" test changes: Approve has `data-pending` and `aria-disabled`, and keeps focus, and Deny and Close are disabled. `ApprovalInboxSection.test.tsx`'s "holds the panel while a decision is in flight" test waits for `toBeDisabled()`, which only checks the `disabled` attribute, so it waits for `aria-disabled` instead. One new test presses Approve twice and counts one POST. `LoadMoreTable.test.tsx` checks that Load more shows the spinner while loading. `make check` runs them, and `make e2e`'s approve check runs unchanged.

By hand on `make up`, in light and dark: approve and deny with the mouse and the keyboard, with network throttled to Slow 4G so the hold shows. Check a 409 by deciding in a second tab first. Check Load more on Audit trail. One pass with VoiceOver confirms the busy announcement.

## Non-functional requirements

- **Performance:** N/A. Nothing new is fetched.
- **Security:** N/A. The API still enforces who may decide, and its row lock still stops a second decision.
- **Accessibility:** the pressed button keeps focus and is announced as busy. Close stays visible as disabled. The note is read-only, not disabled, so it can still be focused and read.
- **Privacy:** N/A. The note's text stays in the field, as today.

## Rollout and rollback

Console only, embedded in the registry image. It reaches UAT in the cut Thahsan makes from `develop` on Thu 3 Dec if it lands by then, and in the first cut after it otherwise. Rollback is reverting the commit.

## Observability

Nothing new is logged. On UAT, the check is by hand within the hour: approve a seeded approval and see the spinner, the disabled Close, and the panel close.

## Risks

- **A second press.** React Aria drops press events while `isPending`, so nothing posts twice. The double-press test checks it, and the server's row lock is the backstop.
- **Nabeel may change the look.** A change to the label or the spinner's place is a deviation if it fits these props. If it needs new ones, it's a plan amendment.
- **AURO-191 edits the same files.** It changes `DetailPanel`'s heading and `LoadMoreTable`'s error, a few lines from this change's edits.

## I'm not sure about

Kishon's open points, with Thahsan's answers from the plan PR:

- **Load more changes too.** Decision 6 gives it the spinner, but the mockup draws neither. Answer: keep it. One pending look for every `Button` is what the ticket asks for, and Load more goes in Nabeel's screenshot in task 0.2.
- **Focus on a 409 or 404.** The pressed button unmounts when the buttons go, so focus drops to the body, as it does today. Answer: leave it. Moving it is a change to a flow the locked "decided elsewhere first" scenario spells out, so it would need its own ticket.
- **Nabeel against Thu 3 Dec.** Answer: don't split the look from the behaviour. If Nabeel hasn't answered by the cut, this goes in the first cut after it.
- **The spinner's label.** `Button` passes a fixed "In progress". Answer: keep it. React Aria announces the button's own name when pending starts and ends, and a label per button can come when a screen needs one. Task 3.1's VoiceOver pass tells us if it reads badly.
