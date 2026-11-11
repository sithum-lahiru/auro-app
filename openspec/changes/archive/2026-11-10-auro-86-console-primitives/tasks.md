# Tasks: AURO-86 console UI primitives

Two groups, each under 600 changed lines, as stacked sub PRs into `AURO-86/kishon/ConsolePrimitives`.

## 1. Tokens and static primitives

- [x] `tokens.css`: success and warning tones with ink colours, checked against AA contrast
- [x] `Chip`, `Card`, `DescriptionList`, `Spinner`, each with a test
- [x] `Button`: takes `className` for layout, with a test that it is added and a `@ts-expect-error` line that passes `style`
- [x] `Link` and `RouterBridge`, with the bridge wrapping `RootPage` in `routes/__root.tsx`, and a test for client-side navigation and `download`
- [x] Each primitive takes `className` for layout; each test checks it is added and has a `@ts-expect-error` line that passes `style`
- [x] `index.ts` exports them, and `make check` passes

## 2. Interactive primitives

- [x] `Table`: single selection driven by `selectedKey`, `onRowAction`, `emptyState`, with keyboard tests
- [x] `Select`: controlled through `value` and `onChange`, with a keyboard-only test
- [x] `DetailPanel`: focus on mount and when `itemKey` changes, Escape and close, with tests
- [x] Each primitive takes `className` for layout; each test checks it is added and has a `@ts-expect-error` line that passes `style`
- [x] `index.ts` exports them, and `make check` passes

## 3. Close

- [x] The keyboard and contrast walkthrough in `design.md`, noted on the final PR
- [x] `/self-review`, then the final PR into `develop` archives this change
- [x] AURO-64's plan (#52) names AURO-86 as its primitives ticket, in a commit before #52 merges
