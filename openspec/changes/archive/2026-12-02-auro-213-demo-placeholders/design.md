# Design: AURO-213 demo placeholders

## Interfaces

No contract change. Three routes are added, `/rules`, `/microsoft` and `/agents`, with no search params.

## Decisions

1. **One feature, deleted piece by piece.** `features/placeholders/` holds `RulesScreen`, `MicrosoftScreen` and `AgentsScreen` containers, their views, and `constants/placeholder-rows.ts`. Its `index.ts` says the content is the mockup's and is replaced by AURO-165, AURO-209 and the Microsoft screen. Keeping the pages in one folder means the real screens never import a placeholder, and deleting the folder removes every placeholder row.
2. **No Sections.** A Section owns a load that can fail (`console/CLAUDE.md`), and these pages load nothing. A container renders its views straight from the constants.
3. **Pages guard roles as `/policies` does.** Each route shows the denied `EmptyState` without admin or auditor, naming the roles, and the sidebar already hides the items from other roles.
4. **Shared primitives only.** `PageHeader`, `Table`, `Card`, `Chip`, `DescriptionList`, `Button` and `Select` from `shared/components/`. No new primitive. `Select` gains an optional `isDisabled`, passed to React Aria's `Select`, because today it takes none, and its trigger is a button. A mockup detail a primitive can't draw is dropped, and the PR names it.
5. **Rules shows Rule 2 in a card, always.** The mockup draws the library with Rule 2 open. A `Card` beside the table draws it, not a `DetailPanel`, whose close button would have to work. There's no selection and no URL state, and rows have no `onRowAction`.
6. **Inert controls are disabled.** Register, Block, Open in Git, Add to review, and the Policy and Source filters render with `isDisabled`, as Export to SIEM and Generate privacy pack already do. `Select` is controlled, so each filter passes a fixed `value` of `all` and an `onChange` that does nothing.
7. **Text as the mockup has it.** The rows, names and figures are the mockup's, all fictional Northwind. The mockup's own vendor and product names, such as Copilot and SharePoint, stay as placeholder copy on these pages only. No rule key or label in Go or a policy pack changes.

## Test strategy

T1, so there are no locked tests. Vitest covers each "(unit test)" scenario: a container test per page checks its heading, its rows and that each button is disabled, under an MSW handler that fails any request, so the page makes none of its own. `Sidebar.test.tsx` and Playwright's smoke test check the live links in each sub PR, six after the first and eight after the second, and the smoke test loads each of the three URLs directly. `make check` and `make e2e` run them.

By hand on `make up`, at 1280 and 1440, in light and dark: each page beside the mockup, as an admin and as an approver.

## Non-functional requirements

- **Performance:** N/A. Static pages.
- **Security:** N/A. No request, and the pages are hidden from roles that couldn't read the real screens.
- **Accessibility:** disabled buttons are out of the tab order and say so to a screen reader. Each table has a row header.
- **Privacy:** fictional Northwind content only.

## Rollout and rollback

Console only, embedded in the registry image. It reaches UAT when Thahsan cuts a version from `develop`, which must happen after the final PR merges for Nabeel's demo. Rollback is reverting the commit.

## Observability

Nothing new is logged. The check is by hand on the build Nabeel uses: the three items open from the sidebar.

## Risks

- **The deadline.** The demo is Thu 3 Dec, so the plan, two sub PRs and the final PR all merge on 2 and 3 Dec, and the UAT cut follows them. If the final PR can't merge in time, Nabeel demos from the feature branch on `make up`.
- **The pages look real on `develop`** until the real screens land, with no marking (Kishon's decision on 2 Dec).
- **Placeholder rows outlive the demo** if a real screen forgets to delete its placeholder. Decision 1 keeps them in one folder to make that visible.

## I'm not sure about

Kishon's open points, with Thahsan's answers on #503 (2 Dec):

- **The mockup names vendors.** All three pages do, such as Claude, Copilot, Copilot Studio, Outlook, SharePoint and Agent 365. ADR-009 says rules never name a vendor, and `/decisions` keeps its labels vendor-neutral. This is placeholder copy, not a rule or a label, but it still names them on `develop`. Thahsan: keep the mockup's copy. ADR-009 covers rules and core code, none of the mockup's rule sentences names a vendor, and neutral copy would change what Nabeel signed off.
- **Disabled or enabled and inert.** Decision 6 disables every control. Enabled buttons that do nothing look more like the mockup in a demo, but they mislead anyone else using `develop`. Thahsan: disabled, as Generate privacy pack, Export to SIEM and New policy already are.
- **Fidelity by Thursday.** "Looks like the mockup" may not fit three pages in a day. If something has to go, the first cuts are Rules' Tests list and Microsoft's four tiles. No scenario checks either, but "Placeholder screens" says the pages show the mockup's layout, so a cut is a difference from it. Thahsan: the order is fine. Log any cut in `deviations.md` and tell him the same day, so Nabeel isn't surprised.
- **Policy names.** The Rules page's "Used in" uses the mockup's names, not the seed's. Thahsan: keep the mockup's. The Policies panel lists the seed's rule keys, so the pages won't agree whatever names are used, and he'll tell Nabeel not to go from one to the other.
