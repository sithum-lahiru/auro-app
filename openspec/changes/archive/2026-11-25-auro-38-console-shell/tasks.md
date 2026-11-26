# Tasks: AURO-38 the console shell

## 0. Before code

- [x] 0.1 The tech lead confirms T1, and whether ADR-009 covers the "Microsoft" sidebar label (design.md, Risks). Check: the answer is on the plan PR, and the label follows it. Thahsan on #416: T1 confirmed, and "Microsoft" stays
- [x] 0.2 Attach `Auro_UI_Mockups.html` to AURO-38 on Plane, where a sub PR's reviewer finds it. Check: the attachment is on AURO-38. Kishon added it to AURO-38 on 26 Nov as the link "UI", to a Drive copy

## 1. Primitives and tokens (sub PR 1)

- [x] 1.1 `tokens.css`: `--color-sidebar` and `--color-sidebar-ink`, light and dark, with their contrast ratios in a comment, and "Added: `--color-sidebar` and `--color-sidebar-ink`, for the console's sidebar (AURO-38)" in the edits list at the top of the file (ADR-016). Check: the `console-design-system` scenarios still pass, and the "every token the primitives use exists" build check passes. Done in #424
- [x] 1.2 Restyle `Table`, `Chip`, `Card`, `Button` and `DetailPanel` to the mockup's layout, spacing and shapes, in existing tokens. Check: their unit tests pass, with only asserted class names updated, and the three screens look right by eye in light and dark on `make up`. Code in #424. Kishon checked the three screens by eye in light and dark on `make up`, in 4.1, as agreed on #424
- [x] 1.3 New `layout/PageHeader`, and the three screens' `h1`s moved into it, with their current text. Check: a `PageHeader` unit test, and `make check`. Done in #424

## 2. The sidebar (sub PR 2)

- [x] 2.1 `constants/screens.ts` as groups of live and disabled items. The role filter drops empty groups. Check: unit tests for the admin's and the approver's lists. Done in #425
- [x] 2.2 `Link` takes `isDisabled`, with `href` optional when it's set, and a `sidebar` variant that styles the disabled state through `data-disabled` (design.md, decision 3). The `Sidebar` view in `features/session` renders every item as that `Link`. `ScreenNavSection` renders it, and `SessionFrame` lays out sidebar and main, the header gone, with `CurrentUserSection` moved into the sidebar's footer so Sign out never leaves (design.md, Layers). Decisions' link and heading read "Audit trail". Check: `Link`'s unit tests, and the "admin's sidebar", "disabled item" and "approver's sidebar" unit tests pass. Done in #425
- [x] 2.3 `smoke.spec.ts`: the "Primary" navigation's live links, found with `getByRole("link", { disabled: false })`, for the admin and the approver, and the "Audit trail" heading. Check: `make e2e` passes. Done in #425

## 3. The count and the footer (sub PR 3)

- [x] 3.1 The waiting count: `hooks/use-waiting-count-query.ts` wraps `useGetSummary`, and `ScreenNavSection` enables it only for `admin` and `auditor` and passes `waiting` to the `Sidebar` view. `features/approvals/hooks/use-decide-approval-mutation.ts` invalidates the generated `getGetSummaryQueryKey()` in its `refresh`, so a 409 or 404 refreshes the count too. Check: the "waiting count", "no count to show" and "count after a decision" unit tests pass. Done in #426
- [x] 3.2 The footer: `shared/hooks/use-deployment-query.ts` wraps `useGetDeployment` with `retry: false`, and a new `OrganisationSection` reads it, and `SessionFrame` places it in the sidebar's footer, beside `CurrentUserSection`. Check: the "footer" and "no organisation name" unit tests pass, and `sign-in.spec.ts` still finds the name and role. Done in #426

## 4. Close

- [x] 4.1 By hand on `make up`: Maya, Jordan and Priya in light and dark, side by side with the mockup, and a keyboard and VoiceOver pass over the sidebar. Check: screenshots on the final PR. Kishon on `make up`, 25 Nov: Maya, Jordan and Priya in light and dark, keyboard and screen reader, all as the spec says. Without AURO-162, no count and no organisation name show, as decisions 4 and 5 expect
- [x] 4.2 `make check` and `make e2e`, then `/self-review` and the final PR into `develop`, with the `make e2e` result at the PR's head in its description. That PR archives this change, and rewords the `console` spec's Purpose from "the frame links the screens" to the sidebar, with Decisions labelled Audit trail. The final PR into `develop`
