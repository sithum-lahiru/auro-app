# ADR-017: Console Component Architecture Pattern

## Status

Accepted

## Date

2026-10-30

## Decision

The console uses four layers.

| Layer | Owns | Never touches |
|---|---|---|
| **Page** | The route: role guard, search params, navigation, loader prefetch | Fetching for render, layout, business logic |
| **Container** | Composition: which Sections render, the layout, UI state that spans Sections | The API, the router, domain logic |
| **Section** | Data and logic: hooks, mutations, and the loading, empty, error and denied branches | The router, page layout |
| **View** | Rendering: props in, callbacks out | The API, Query, the router, any Section |

### Folders

```
console/src/
  routes/                 Page layer, one file per route
  features/
    approvals/
      index.ts            the feature's public surface
      containers/  sections/  views/
      services/    hooks/     constants/  utils/  types/
    decisions/  evidence/
  shared/
    components/  ui/ domain/ layout/
    api/         model/ client/ mocks/, generated, never edited
    services/  hooks/  constants/  utils/  types/  styles/
```

### Rules

- **Pages** are thin route files, and only they import router hooks.
- **Sections** are one per thing that can load or fail on its own. The denied branch is a first-class state that shows the plain reason and rule ID.
- **Services** are React-free network access. **Hooks** are the React face of a feature.
- **Features never import each other.** Something moves to `shared/` when a second feature needs it, and nothing starts there on a guess.
- **Roles:** the UI hides what you can't do, and the Go API refuses it. Nothing in the console enforces permissions.
- **The generated client** is imported only from `services` and `hooks`. Lint enforces these import rules.
- **Naming:** PascalCase for component files, kebab-case with a role suffix for the rest. Network hooks end in `Query` or `Mutation`.

### State

The test is: if I sent this URL to a colleague, should they see the same thing? If yes, the state belongs in the URL.

| State | Where it lives | Examples |
|---|---|---|
| View state | URL search params, owned by the Page | Filters, search text, sort, page number, tab, selected item, open detail panel |
| Server data | TanStack Query | Decisions, approvals |
| Current user | `/api/me`, through TanStack Query | Name, roles |
| Temporary UI | Local component or Container state | Open dropdown, unsaved form text, toast |

We use no global client store.

- Each route validates its search params with TanStack Router. A bad value falls back to the default, and defaults stay out of the URL.
- Changing a filter replaces the history entry, and opening a different item adds one.
- Search text a user typed can go in the URL. Anything the app writes itself is an ID or a fixed value, never a name, record content or a token.
- Access logs record the path without the query string, and the console sends `Referrer-Policy: no-referrer`.
- A link to something the viewer can't see shows the denied state, with its plain reason.

### Tests

| Layer | Test |
|---|---|
| View | Vitest with Testing Library |
| Section | Vitest with Orval's generated MSW handlers |
| Page | Playwright over the demo moments, plus a direct load of each screen's URL to check the same view appears |
| Utils | Plain Vitest |

## Rationale

Each layer has one job, so a reviewer can tell where code belongs, and so can a coding agent. Feature folders let two developers work on separate features without colliding. Keeping data in Sections means one failing endpoint never blanks a page. State in the URL means people can share an exact view, such as a filtered audit trail, and a refresh loses nothing.

## Consequences

- Structure is predictable, and it's enforced by lint.
- Small screens have more files than they strictly need.
- New developers need time to learn the layers.
- A person's name typed into search stays in that user's browser history. We accept that, because the decision log holds metadata, not applicant records.
- Lint can't catch view state kept in `useState`, so the self-review skill and the Playwright tests have to.
