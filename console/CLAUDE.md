# Console

A Vite React app, embedded in the Go registry binary. See ADR-015, ADR-016 and ADR-017.

Run commands from the repo root through `make`, or use `yarn` here for console-only work.

## Rules

- **No build-time config.** No `VITE_*` values and no image build args. Anything that varies by environment comes from the API at runtime.
- **The browser never holds a token.** The Go server handles login. Never add auth logic here, and never store a token in the browser.
- **The console never enforces permissions.** It hides what a role can't do, and the Go API refuses it.
- **Types come from the contract.** Never redeclare a generated type, and never edit `shared/api/`.
- **Lists and errors follow ADR-030.** A list uses its operation's generated `use<Op>Infinite` hook, with `nextCursor` as the next page. A Section reads a failure through `shared/services/api-error.ts`, and shows the Problem's `title`.

## Layers

| Layer | Owns | Never touches |
|---|---|---|
| Page | The route: role guard, search params, navigation, loader prefetch | Fetching for render, layout, business logic |
| Container | Composition, layout, UI state across Sections | The API, the router, domain logic |
| Section | Hooks, mutations, and the loading, empty, error and denied branches | The router, page layout |
| View | Rendering: props in, callbacks out | The API, Query, the router, any Section |

- Pages are thin route files, and only they import router hooks.
- There is one Section per thing that can load or fail on its own.
- `services` hold React-free network access, and `hooks` are the React face of a feature. The generated client is imported only from those two.
- Features never import each other. Something moves to `shared/` when a second feature needs it.
- PascalCase for component files, kebab-case with a role suffix for the rest. Network hooks end in `Query` or `Mutation`.

## State

Ask: if I sent this URL to a colleague, should they see the same thing? If yes, it belongs in the URL.

| State | Where it lives |
|---|---|
| Filters, search text, sort, tab, selected item, open panel | URL search params, owned by the Page. The cursor stays out, so a reload starts at the first page |
| Server data, and the current user from `/api/v1/me` | TanStack Query |
| Open dropdown, unsaved form text, toast | Local component or Container state |

- There is no global client store.
- Each route validates its search params. A bad value falls back to the default, and defaults stay out of the URL. `validateSearch` alone leaves a bad value in the URL and in `useSearch`, so drop it in `beforeLoad` with a `replace` redirect, as `routes/decisions.tsx` does.
- Changing a filter replaces the history entry, and opening a different item adds one.
- Search text a user typed can go in the URL. Anything the app writes itself is an ID or a fixed value, never a name, record content or a token.
- A link to something the viewer can't see shows the denied state with its plain reason.

## Session

- The signed-in person comes from `useMeQuery` in `shared/hooks/`. The root route loads it before any screen renders, so a Section can count on it.
- A query that answers 401 sends the browser to sign in and back. The `QueryClient` in `shared/services/query-client.ts` does it, so no Section handles it.
- A write that answers 401 keeps what the person typed. Its Section checks `isSessionEnded(error)` and shows `SessionEnded`.

## Styling

- Tailwind v4 is the only styling system, with tokens in one file.
- `react-aria-components` is imported only in `shared/components/ui/`.
- Variants live inside components. A primitive's `className` is for layout only, and the `style` prop is banned.
- Build a new primitive only when a screen needs it.
- The reduced-motion rule shortens animations to 1ms rather than stopping them, so a looping primitive adds `motion-reduce:animate-none`, as `Spinner` does.

## Tests

| Layer | Test |
|---|---|
| View | Vitest with Testing Library |
| Section | Vitest with Orval's MSW handlers |
| Page | Playwright, including a direct load of each screen's URL |
| Utils | Plain Vitest |
