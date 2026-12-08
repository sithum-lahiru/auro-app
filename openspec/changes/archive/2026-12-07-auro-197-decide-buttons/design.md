# Design: AURO-197 show Approve and Deny only to someone the approval asked

## Interfaces

No contract change. AURO-238's `ApprovalSummary.canDecide` and `approverGroup` are read as generated. No export is new, and no view's props change. `ApprovalPanelView`'s description list gains an Approver row, and `ApprovalPanel` works out `canDecide` from more than the roles.

## Decisions

1. **`canDecide` joins the role check.** `canDecide` is the pool, and knows nothing of roles, while approve and deny refuse a session without `admin` or `approver` before they look at the pool (`internal/api/roles.go:47-48`). So `ApprovalPanel` shows the note and buttons when the session has `admin` or `approver`, `approval.canDecide` is true, and `Date.parse(approval.expiresAt) > now`, with `now` from `useMinute`. The clock covers a panel left open past the expiry, which `canDecide` from the last poll can't. Roles still gate the identity line, as today.
2. **Who decides is an Approver row, as in the mockup.** Screen 02's panel lists Acting for, Action, Resource and then Approver, before the decision chain. `ApprovalPanelView` adds that row from `approverGroup`, reading its `displayName`, or its `key` without one, such as "Finance leads". Everyone who opens the panel sees it, approvers included, on every status. With no `approverGroup`, as on an approval opened before AURO-238, the row is left out. The mockup names a person, and this names a group: that's AURO-238's decision 5.
3. **Past its expiry, the box says so.** `ApprovalPanelView` already takes `now`. When a pending approval's `expiresAt` has passed, the box's first line reads "Expired" and its second "<time>. Nobody can decide it now. The next try opens a new approval." `formatExpiresIn`'s "Past its expiry" is unchanged for the banner.
4. **The buttons stay while a decision is saving, whatever the clock says.** `ApprovalDecideView` renders only the message once `canDecide` is false (`ApprovalDecideView.tsx:47`). A minute tick past `expiresAt` mid-save would otherwise remove the pressed button and drop the focus that "The approval panel while a decision saves" keeps on it. So while `decide.isPending`, `ApprovalPanel` keeps `canDecide` as it was when the button was pressed.
5. **Step 11's POST runs from the browser's DevTools console**, as `fetch` in the same window. A same-origin `fetch` passes the registry's cross-origin check (`internal/api/server.go:108`) and sends the session cookie, so it never has to be copied into a shell. With Maya's panel open on scene 4, step 11 runs:

   ```js
   const id = new URLSearchParams(location.search).get("approval");
   const res = await fetch(`/api/v1/approvals/${id}/approve`, {
     method: "POST",
     headers: { "Content-Type": "application/json" },
     body: "{}",
   });
   console.log(res.status, (await res.json()).type);
   ```

   The pass mark is `403 not-an-approver`. The API sends `type` as a bare string (`internal/api/problem.go:29-31`).

## Test strategy

T1, so no locked tests. Vitest covers each "(unit test)" scenario in the delta. Every test that opens a pending approval in a panel sets `canDecide`, and `approverGroup` where it checks the Approver row, rather than taking the mock's random value. `make e2e`'s approve flow runs with scene 4 as `canDecide: true`. By hand on `make up`: as Jordan, the buttons; as Maya, the Approver row and no buttons; as Priya, the Approver row; and a seeded approval past its expiry before the notifier's tick. Then steps 11, 12 and 15 on UAT after the cut.

## Non-functional requirements

- **Performance:** N/A. Nothing new is fetched.
- **Security:** hiding enforces nothing. The API still checks the role and then the pool under the row lock, and step 11 proves it.
- **Accessibility:** the Approver row is one more term and value in the panel's description list, in reading order. No focus change, and decision 4 keeps focus on a pressed button.
- **Privacy:** only the group's name is shown, which every reader of the approval may see. No person in the pool is named.

## Rollout and rollback

Console only, in the registry image, after AURO-238 is on `develop`. Against a registry without AURO-238, `canDecide` is missing, reads as false, and nobody sees the buttons, so it fails closed. Both ship from the same frozen branch, so that doesn't happen in a release. Rollback is reverting the commit, which brings back the role check alone.

## Observability

Nothing new is logged. It's wrong if Maya sees Approve on scene 4, or Jordan doesn't. Steps 11, 12 and 15 on UAT after the cut check both within the hour (task 3.3). Until then, a 403 `not-an-approver` from the console is counted in the registry's request log by status, as today.

## Risks

- **A hint up to 10 seconds old.** An approval decided elsewhere still shows the buttons until the next poll. Approve then answers 409, which the panel already handles.
- **A pool frozen at open.** Someone added to Finance leads after the approval opened sees Finance leads as its Approver, and no buttons. That's ADR-032's rule, and Thahsan kept it on #529.

## I'm not sure about

Thahsan answered Kishon's open points on #543:

- **Step 11's 403 check stays, as a `fetch` from DevTools (decision 5).** AURO-238's locked tests prove the refusal against a test database. Step 11 is the only check that UAT's deployed registry refuses a real Entra session, and today it does that through the Approve button, which this change removes.
- **The minute clock is close enough.** The notifier expires overdue approvals every 3 seconds (`cmd/registry/config.go:281`), and the inbox polls every 10 seconds while one page is loaded, so the row usually comes back expired, with `canDecide` false, before the clock matters. It matters only with a stuck notifier, more than one page loaded, or a hidden tab, and Approve then answers 409 `expired`, which the panel already shows. Decision 4 covers the one case the clock could break.
- **"Expired" beside Needs approval is fine.** With the notifier running, it lasts seconds. When the notifier is stuck, as with AURO-218's hung update pass that #541 fixes, "Expired" is the truer of the two, and the chip rightly follows the registry.
