# Design: AURO-38 the console shell

See proposal.md for the why and the scope. This is the how, kept to what applies to a T1 console change.

## Decisions

1. **The mockup's layout, in Type B tokens.** The sidebar, its groups, the active item, the count pill, the footer, the page header, the card and row shapes and the spacing follow the mockup. The colours come from `tokens.css`, so light and dark still follow the OS and the `console-design-system` scenarios keep passing. The one addition is `--color-sidebar` and `--color-sidebar-ink`: a deep teal in both modes, as the mockup has it, from the Type B `tq` ramp. The package has no sidebar token, so this is the first addition to its `globals.css`, and it goes in the edits list at the top of `tokens.css`, so the next package version's diff keeps it (ADR-016). Their contrast is checked to 4.5:1 for the items' text and 3:1 for the disabled items' text against the sidebar. The alternative, the mockup's dark-only hex palette, would undo AURO-102's integration and need an ADR.
2. **One list drives the sidebar.** `constants/screens.ts` becomes groups of items. Each item has a label, roles, and either an `href` (live) or none (disabled). The filter that hides a screen by role stays as it is, and drops a group with no item left. Disabled items take `admin` and `auditor`, so an approver-only session sees just Approvals, as today. AURO-39 and AURO-42 each enable an item by giving it an `href`, a one-line change.
3. **A disabled item is our `Link` with `isDisabled` and no `href`.** React Aria then renders a `span` with `role="link"`, `aria-disabled="true"` and no `tabIndex` (react-aria-components 1.22.1). Screen readers announce it as an unavailable link, and it stays out of the tab order. `Link` takes `isDisabled`, with `href` optional when it's set, and the `sidebar` variant styles the disabled state through `data-disabled`, so the look stays in the primitive (ADR-016) and the View hand-rolls nothing. A disabled item still has the link role, so the spec and the tests tell the kinds apart by `href`: a live link has one, and a disabled item has `aria-disabled` instead.
4. **The count reads `/summary`, only for roles that can.** `features/session/hooks/use-waiting-count-query.ts` wraps the generated `useGetSummary()` with no range, selects `approvalsWaiting`, and takes an `enabled` flag that `ScreenNavSection` sets only for `admin` or `auditor`, so an approver never gets a 403. A failure, a 403 or 0 shows no pill, because the sidebar isn't the place for an error. `features/approvals/hooks/use-decide-approval-mutation.ts` invalidates the generated `getGetSummaryQueryKey()` in its `refresh`, not a key from `features/session`, so the count follows a decision made in the console, and a 409 or 404 refreshes it too. `SessionFrame` is mounted in the root route, so the sidebar never remounts: a decision made in Teams shows when the window regains focus. Until then the count and the Pending tab, which refetches when it mounts, can disagree.
5. **The organisation name reads `/deployment`.** `shared/hooks/use-deployment-query.ts` wraps the generated `useGetDeployment()` with `retry: false`. It's in `shared/`, beside `use-me-query.ts`, because AURO-39's Overview reads the same value for its subtitle. A failure or an absent name leaves the line out. Before AURO-162 merges, the operation answers 403 and the footer has no name, so this change doesn't wait for it.
6. **`PageHeader`** is a layout component with a title, an optional description and optional actions. The three screens' `h1`s move into it in sub PR 1, unchanged, and Decisions' becomes "Audit trail" in sub PR 2, with its sidebar link, so sub PR 1 is a pure restyle. The `Table`'s accessible name, "Decisions", stays, because it names what the table lists.

## Layers

Per ADR-017 and `console/CLAUDE.md`: one Section for each thing that loads or fails on its own, no Section inside a View, and the generated client imported only from `hooks`.

| Layer | Piece | Reads | On failure |
|---|---|---|---|
| Container | `SessionFrame` | Nothing. It places the three Sections in the sidebar, and the screen in `main` | N/A |
| Section | `ScreenNavSection` | `useMeQuery` and, for `admin` or `auditor`, `useWaitingCountQuery`. It passes the groups, the current path and `waiting` to the `Sidebar` view | The summary failing leaves `waiting` out. There's no error state |
| Section | `OrganisationSection` (new) | `useDeploymentQuery` | Renders nothing |
| Section | `CurrentUserSection` | `me`, as today | As today |
| View | `Sidebar` (new), `CurrentUser` | Props only | N/A |

## Interfaces

None. `getSummary` and `getDeployment` are in AURO-161's contract, and the console's generated client already has their hooks. No TypeSpec or `.proto` changes.

## Test strategy

No locked tests, as for T1. AURO-64's locked folder is Go and doesn't read the frame.

- **Vitest with MSW** for each "(unit test)" scenario in the spec delta: the order, the disabled items' focus and attributes, the approver's sidebar and its missing `/summary` request, the count's states, the refresh after a decision, and the footer's two states. The primitives' existing tests are updated where a class name they assert changes, not where behaviour does.
- **Playwright** (`make e2e`): `smoke.spec.ts` checks the "frame" scenario as modified. Its "Screens" navigation and "Decisions" heading become the sidebar's navigation, "Primary", and "Audit trail". It finds the live links with `getByRole("link", { disabled: false })`, because Playwright counts `aria-disabled` links as disabled. `direct-loads.spec.ts` keeps its grid name, and `sign-in.spec.ts` finds the name and role by text, so it survives the move to the footer. Playwright runs locally, not in CI, so the final PR's description carries the `make e2e` result at its head.
- **By hand**, before the final PR: the console in light and dark next to the mockup, signed in as Maya (admin), Jordan (approver) and Priya (auditor) on `make up`, plus a keyboard and VoiceOver pass over the sidebar.

## Non-functional requirements

- **Accessibility:** one `nav` landmark named "Primary", one list per group under its visible heading, `aria-current="page"` on the active item, a count spoken as part of the link's name, and focus rings from the focus token.
- **Performance:** one more request on the first load and on each window focus for an admin or auditor (`/summary`), and one for everyone (`/deployment`). The sidebar doesn't remount between screens, so moving between them asks for neither.
- **Security:** nothing new. Go checks roles, and the console only hides (ADR-017). `/deployment` is open to any session.
- **Privacy:** no change. The footer shows the signed-in person's own name, as the header does today.

## Rollout and rollback

It ships in the console image with the next release from `develop`, and reaches UAT, where the demo runs, through Thahsan's next UAT cut, with AURO-161 and AURO-162. No flag, data or config. Rollback is a revert of the squash commit.

**If it's wrong, how we'd know within an hour.** Within the hour after DAE's next deploy from `develop`, and again after the UAT cut, the deployer signs in as Maya (admin), Jordan (approver) and Priya (auditor). Pass: each sees the items the spec gives their roles, Approvals' count matches the Pending tab for Maya and Priya after refocusing the window (decision 4), and, once AURO-162 is in, the footer shows "Northwind Housing Agency". A failure is a revert of the squash commit.

## Observability

N/A, console only. A failing `/summary` or `/deployment` shows in `api.request`'s logs as before.

## Risks

- **The restyle touches every screen at once.** Mitigation: the primitives go in their own sub PR, before the sidebar, checked by eye on the three screens in both modes.
- **"Microsoft" is a vendor's name in the sidebar.** ADR-009 keeps vendors out of core packages and rules, and the console spec keeps them out of a decision's source label. The tech lead decided on #416 to keep it, as the ticket and the mockup have it: it's a disabled label in the console, not a rule or a core package. If AURO-164 is taken up, its display names can replace it.
- **AURO-39 to AURO-42 start on this shell on Thursday.** If this change slips, they branch from `develop` without it and merge `develop` in later.

## Stop and amend

- Any change to `api/`, to Go code, or to the roles `/summary` or `/deployment` accept.
- A new npm dependency.
- A token in `tokens.css` beyond the sidebar pair, or a change to an existing token's value.

## I'm not sure about

- **AURO-162's timing.** `/deployment` and `/summary` are only served from Thursday, so until then the footer has no organisation name and Approvals no count. The Thursday-morning target leaves little room to see both working on `develop` before the freeze.
- **Disabled items and screen readers.** Whether `Link`'s disabled markup, `role="link"` with `aria-disabled="true"` and no `href`, reads well in VoiceOver and NVDA, or whether plain text with a "not available yet" description would read better.
- **The restyle's size.** Restyling Table, Chip, Card, Button and DetailPanel touches every screen and their unit tests. It may pass 600 lines and need splitting further than tasks.md's three sub PRs.
- **The e2e rewrites.** `smoke.spec.ts` asserts the "Screens" navigation with Decisions, Approvals and Evidence links. That changes along with the spec, so for a while the e2e tests check less than before.
