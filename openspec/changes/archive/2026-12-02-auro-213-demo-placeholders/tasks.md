# Tasks: AURO-213 demo placeholders

About 750 changed lines, so two stacked sub PRs into `AURO-213/kishon/DemoPlaceholders`, then the final PR. If group 2 runs over 600, Agents goes in a third sub PR, and only these headings change.

## 0. Before code

- [x] 0.1 Thahsan approves the plan PR and sets the tier, and answers "I'm not sure about". Check: his approval is on the PR

## 1. Rules (`-Rules`)

- [x] 1.0 `Select`: an optional `isDisabled`, passed to React Aria, and `data-disabled:cursor-not-allowed data-disabled:opacity-50` on the trigger, as `Button` has. Check: the "a disabled select" test passes
- [x] 1.1 `features/placeholders/`: `index.ts`, `constants/placeholder-rows.ts` with the Rules rows, `RulesScreen` and its views. Check: the "the Rules page" and "no request" tests pass
- [x] 1.2 `routes/rules.tsx` with the role guard, `make generate`, and the Rules `href` in `screens.ts`. `Sidebar.test.tsx` and the frame's check in `console/e2e/smoke.spec.ts` take six live links, and the smoke test loads `/rules` directly. Check: both pass, `make e2e` included, and the "an approver opens a placeholder" test passes for `/rules`

## 2. Microsoft (`-Microsoft`), then Agents and MCP servers (`-Agents`)

Group 2 came to 637 lines, so it's two sub PRs. `-Microsoft` takes 2.1 and the Microsoft half of 2.3, and `-Agents` takes 2.2 and the rest of 2.3.

- [x] 2.1 `MicrosoftScreen` and its views, with its rows. Check: the "the Microsoft page" and "no request" tests pass
- [x] 2.2 `AgentsScreen` and its views, with its rows. Check: the "the Agents and MCP servers page" and "no request" tests pass
- [x] 2.3 `routes/microsoft.tsx` and `routes/agents.tsx`, `make generate`, and both `href`s in `screens.ts`. `Sidebar.test.tsx` and the frame's check in `smoke.spec.ts` take eight live links, and the smoke test loads `/microsoft` and `/agents` directly. Check: both pass, `make e2e` included, and the "a disabled item" test passes, as does the "an approver opens a placeholder" test for `/microsoft` and `/agents`

## 3. Close

- [x] 3.1 By hand on `make up`, at 1280 and 1440, in light and dark, as an admin and an approver. Check: a screenshot of each page beside its mockup on the final PR
- [x] 3.2 `/self-review`, then the final PR into `develop`, to Thahsan, which archives this change. Update the `console` spec's Purpose by hand, since the archive doesn't touch it: eight screens, three of them placeholders. Check: it merges before Thahsan's UAT cut for the demo, and any cut from the mockup is in `deviations.md` and was told to Thahsan the same day
