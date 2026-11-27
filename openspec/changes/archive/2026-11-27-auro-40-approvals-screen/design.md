# Design: AURO-40 the Approvals screen

See proposal.md for the why and the scope. This is the how, kept to what applies to a T1 console change.

## Decisions

1. **The tabs are a primitive in four parts, `Tabs`, `TabList`, `Tab` and `TabPanel`,** on React Aria's, controlled by `?tab=`. Screens never import React Aria (`console-primitives`), and the mockup's segmented control behaves as tabs: three views of one list. React Aria links a tab to its panel only inside one `Tabs`, so `ApprovalsScreen` wraps both the page header and the list in `Tabs`. The `TabList` sits in the page header's actions, and the inbox sits in the `TabPanel`.
2. **The URL holds the tab and the open approval:** `?tab=decided|all` and `?approval=<uuid>`. Waiting and no selection are the defaults, so they stay out (ADR-017). A tab change replaces the history entry, as the status select does today, and drops `?approval=`, because the new tab may not have that row. Opening a row adds a history entry, and closing the panel adds another, keeping the scroll position, as `/decisions` does (`routes/decisions.tsx`), so Back reopens or closes the panel. The close after a decision replaces its entry instead (decision 9). `?status=` is no longer a known parameter, so the route drops it and the screen opens on Waiting. Only tests link with it, and the Teams card's `inboxUrl` is the plain inbox. The acceptance run's Proof beat uses `?status=approved` today, which is why group 5 waits for AURO-162 (Risks).
3. **The Waiting count has its own Section, `ApprovalTabsSection`.** It reads the pending page and renders `ApprovalTabs`, the `TabList` with the count on Waiting. `use-approvals-list-query.ts` takes the tab. Waiting asks for the pending list with `limit=200` and no status, so on Waiting the tabs and the inbox share one query key and one request. Decided and All send `statuses`, never with `status`, which would be a 400. Opening Decided or All directly makes two requests: the pending page for the count, and the tab's own. The count is the first page's length, or "200+" when that page has a `nextCursor`. While the count loads, or when it fails, Waiting shows no count and no error, as AURO-38's sidebar count does.
4. **Each tab has its own empty state.** Waiting keeps today's "No pending approvals" and "Nothing is waiting for an approver." Decided reads "No decided approvals" and "None has been approved, denied, expired or cancelled yet." All reads "No approvals" and "Nothing has asked for approval yet."
5. **The inbox Section finds the open approval, and keeps it.** There's no `GET /approvals/{id}`, and only `ApprovalInboxSection` holds the list. `ApprovalsScreen` passes it `?approval=` and the callbacks that change it. The Section looks for the id among the tab's loaded rows, and renders `ApprovalPanel` beside the table, keyed by the approval's id, as `/decisions` places its panel. Once it has found the row, it keeps that copy, and keeps passing it until `?approval=` changes or is dropped, whatever takes the row out of the list. That can be the decide mutation's refresh after a success, a 409 or a 404, or a refetch when the window regains focus after the approval was decided elsewhere. The panel and its note stay. An approval decided elsewhere still shows Needs approval with its buttons, and Approve then gets the 409 `already-decided` that "decided elsewhere first" describes. The not-found state, a `DetailPanel` with Close as `/decisions` has for a 404, is only for an id the Section never found, such as a shared link to an approval that isn't on the first page.
6. **The panel is `shared/components/domain/ApprovalPanel`,** a Section with `ApprovalPanelView` beside it. AURO-39's Overview opens approvals in it, and features never import each other, so it starts in `shared/` (`console/CLAUDE.md`). Thahsan confirmed it as the first Section in `shared/` on 25 Nov. Its props are under Interfaces. The status and action labels, `askedLabel` and `approval-types.ts` move with it, because the table and the panel both use them. Biome refuses `shared/api` imports outside `services` and `hooks`, so the View and the labels take `ApprovalSummary` and `ApprovalStatus` from `shared/services/approval-types.ts`, as `ref-types.ts` gives `PrincipalRef`. The panel holds the deciding, as `ApprovalInboxSection` does today: the note, the decide mutation, and the problem and session-ended states. Its host keys it by the approval's id, so the note belongs to the open approval, and another row starts with an empty note. It never closes itself: it calls `onClose` or `onDecided`, and the host closes it. It reads the roles from `useMeQuery`. The buttons show for `admin` or `approver` on a pending approval, and hide after a 409 or 404. The note is optional, as in the mockup and the API, so "Deny with reason" is only a label. The field reads "Note (optional)", because the note is kept on the approval, not in the evidence log.
7. **The decide mutation moves to `shared/hooks/`, with its `refresh`.** After a success, and after a 409 or 404, that `refresh` invalidates the approvals list, the decisions list and the pending decision. From AURO-38's task 2.3 it also invalidates the summary through `getGetSummaryQueryKey()`, so a decision made on Overview updates the sidebar's count too. AURO-38's "the count after a decision" unit test is the check, as Thahsan asked on 25 Nov.
8. **The identity check reads the pending decision, for `admin` and `auditor` only.** `shared/hooks/use-identification-query.ts` wraps the generated `useDecisionsGet(pendingDecisionId)`, with `enabled` set from the roles and a `select` that picks `identification`. It uses the same key as `/decisions`' panel, so the two share a cache, and the decide mutation already invalidates it. An approver-only session makes no request. While loading, on a failure, or with no `pendingDecisionId`, the line is left out with no error. The labels are neutral: `signed` reads "Identity verified · signed token", `asserted` "Identity asserted by the calling app", and `observed` "Identity observed".
9. **The host moves focus after a decision,** because only it knows the rows. On `onDecided`, which comes after a success, or on Close after a 409 or 404, `ApprovalInboxSection` closes the panel and drops `?approval=` from the URL. That close replaces the history entry, rather than adding one. The kept copy goes with the selection, so if Back put `?approval=` back, the panel would say the approval isn't in this list. With the entry replaced, Back after a decision shows the list with no panel. A Close with nothing decided still adds an entry, as on `/decisions`. Focus goes to the row now at the decided row's index, or to the last row, or to the empty state's title, as AURO-132 does with each row's Approve button. Rows are the targets now, so each row carries its index in a `data-` attribute. Overview's host does its own.
10. **Waiting** is the time since `requestedAt`: "just now" under a minute, then minutes, hours or days, in a `<time>` with the full timestamp as its title. The expiry line is "Expires in", with the same rounding, then the time itself. Neither counts down live: each render reads the clock, and the list refetches on focus.

## Layers

Per ADR-017 and `console/CLAUDE.md`.

| Layer | Piece | Reads | On failure |
|---|---|---|---|
| Container | `ApprovalsScreen` | Nothing. It wraps the page header and the inbox in `Tabs`, and passes `?approval=` and its callbacks to the inbox | N/A |
| Section | `ApprovalTabsSection` (new) | `useApprovalsListQuery` for Waiting, the pending page. It renders `ApprovalTabs` with the count | Waiting shows no count, and no error |
| Section | `ApprovalInboxSection` | `useApprovalsListQuery(tab)`. It finds `?approval=` among its rows, keeps that copy until the selection changes, and renders `ApprovalPanel` beside the table | `LoadProblem` with the Problem's title and a retry, as today. The 503 before AURO-162 shows this way. An id it never found gets the not-found state |
| Section | `ApprovalPanel` (new, in `shared/components/domain/`) | The approval as a prop, `useMeQuery`, `useDecideApprovalMutation`, `useIdentificationQuery` | A refusal shows in the panel. A failed identity check leaves its line out |
| View | `ApprovalTabs`, `ApprovalTable`, and `ApprovalPanelView` in `shared/` | Props only | N/A |

## Interfaces

None in the contract. `statuses` and `limit` on `approvalsList`, and `decisionsGet`, are in it already, and the generated client has them. No TypeSpec or `.proto` changes.

The panel's props, which AURO-39's Overview builds against:

```ts
// console/src/shared/components/domain/ApprovalPanel.tsx
export type ApprovalPanelProps = {
  /** From the host's own list. Once the host has found it, it keeps passing this copy until it drops the selection, whatever takes the row out of the list. */
  approval: ApprovalSummary;
  /** Close or Escape, with nothing decided. The host drops its selection. */
  onClose: () => void;
  /** A decision went through, or the panel was closed after a 409 or 404 showed the row was stale. The lists have refreshed by then, so the row may already have left them, and the host's kept copy covers that. The host drops its selection and moves focus. */
  onDecided: () => void;
};
```

The host renders it as `<ApprovalPanel key={approval.id} … />`.

## Test strategy

No locked tests, as for T1.

- **Vitest with MSW** for each "(unit test)" scenario in the deltas, replacing the dialog's cases in `ApprovalInboxSection.test.tsx` and `ApprovalTable.test.tsx`, with a fixed clock for Waiting and the expiry line. The "Approvals inbox" scenarios keep AURO-132's names, so they're unmarked, and each gets a Vitest case too.
- **Playwright** (`make e2e`): `approvals.spec.ts` approves scene 4 from the panel. `direct-loads.spec.ts` opens `?tab=decided`, `?approval=<id>`, a bad tab and an old `?status=`. Its pending approval takes action `call`, as scene 4 has it and `approvals.spec.ts` already does.
- **By hand**, before the final PR, once AURO-158 is on `develop`, on `make up` after `make db-reset`: walkthrough steps 11, 12 and 15, and the Proof beat, as Maya, Jordan and Priya, in light and dark, beside the mockup's screen 02, and once with the keyboard only. On `make up` and UAT, Request reads the seed's tool name, "Call Update a case", not the fixtures' `update_case`. That's expected in the side-by-side.

## Non-functional requirements

- **Accessibility:** tabs with `role="tab"`, linked to their panel, arrow keys between them, and the count in the tab's name ("Waiting, 2"). The panel takes focus when it opens, as `DetailPanel` does. Status is text, not colour alone.
- **Performance:** the Waiting tab's page grows from the default to 200 rows. That's still one request, at the contract's maximum. An admin or auditor makes one cached `/decisions/{id}` request for each approval they open.
- **Security:** nothing new. Go checks the roles and the pool, and the console only hides (ADR-017).
- **Privacy:** no change. The panel shows the metadata the list already returns (ADR-022).

## Rollout and rollback

It ships in the console image with the next release from `develop`. It reaches UAT in Thahsan's next UAT cut, with AURO-38, AURO-161 and AURO-162. No flag, data or config. Rollback is a revert of the squash commit.

**If it's wrong, how we'd know within an hour.** After DAE's next deploy from `develop`, and again on UAT after the cut that carries this, run walkthrough steps 11, 12 and 15. Pass: Maya opens scene 4's approval and sees its identity check, and Approve shows "Only someone this approval asked can decide it."; Jordan sees Approve and "Deny with reason" in the panel, and no identity line; Priya opens the seeded row, and its panel has no note and no buttons. A failure is a revert of the squash commit.

## Observability

N/A, console only. The requests show in `api.request`'s logs as before.

## Risks

- **AURO-40's code starts on top of AURO-38,** as Thahsan asked on 25 Nov. Group 1 starts once AURO-38 is on `develop`, due Thu 26 Nov in the morning, and `develop` is merged into the feature branch. To start sooner, `AURO-38/kishon/ConsoleShell` can be merged in once its sub PR 2 has merged into it. Its task 2.3, in that sub PR, adds the summary invalidation and the test that task 3.1 keeps, and edits the file 3.1 moves. Tell Thahsan first, because merging `develop` after AURO-38's squash merge then needs care. The primitives are taken as AURO-38 leaves them. If its `DetailPanel` has no place for the status chip in its header, the chip goes on the panel's first line.
- **The tabs wait for AURO-162.** Group 5 drops `?status=`, and until AURO-162 any `statuses` answers 503 (`internal/api/approvals.go`). With group 5 and without AURO-162, the console couldn't list an approved approval at all, so the acceptance run's Proof beat ("`/approvals` filtered to Approved") couldn't pass. So group 5 merges only once AURO-162's `statuses` is on `develop` and merged into the feature branch, and the final PR waits for it (Thahsan, 25 Nov). Until then, task 3.1's `?status=` checks stand. If AURO-162's tabs miss Friday, the final PR goes without group 5, and "The approval tabs" moves out of this change into a follow-up, with a deviation.
- **Thursday.** Groups 1 to 4, the table and the panel, are the Thursday part.
- **AURO-158 reseeds the approvals** (Kishon). It rebuilds the seeded `approvals.approval` rows around the Applicant helper acting for Maya, with Jordan approving. The scenarios use mocked rows, so they don't depend on it, but walkthrough steps 11, 12 and 15, the Proof beat and the by-hand check (task 6.1) read the seed, so they run after it lands.

## Stop and amend

- Any change to `api/`, to Go, or to the roles an operation accepts.
- A new npm dependency.
- A change to any existing primitive, since AURO-38 owns their restyle. The new tabs parts are the only addition to `shared/components/ui/`.
- Dropping `getGetSummaryQueryKey()` from the decide mutation's `refresh`.
- Group 5 merging before AURO-162's `statuses` is on `develop`.

## I'm not sure about

- **AURO-38 slipping.** This change's code starts on top of AURO-38's restyled `DetailPanel`, `Table`, `Chip` and `PageHeader`, and AURO-38's code hadn't started on 25 Nov. If it slips past Thursday morning, group 1 slips with it, and so does Thursday's date for the panel. The fallback is merging its branch once its sub PR 2 is in, after telling Thahsan.
- **AURO-162 not served.** Decided and All answer 503 until AURO-162 lands. Should the final PR wait for the tabs on Friday, or go on Thursday without group 5? Thahsan answered on 25 Nov: it waits, and group 5 waits for AURO-162's `statuses` on `develop` (Risks).
- **Focus after deciding.** The dialog moved focus to the next row's Approve button. With an inline panel, focus has to go to a row in React Aria's table, and that may not carry over cleanly.
- **Walkthrough edits.** Steps 11, 12 and 15, and the Proof beat, describe the dialog or the status filter and need rewording, and AURO-163 and #407 edit `WALKTHROUGH.md` nearby.
