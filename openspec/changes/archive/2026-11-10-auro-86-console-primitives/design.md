# Design: AURO-86 console UI primitives

## Interfaces

No TypeSpec or `.proto` change. Screens see the props below, exported from `shared/components/ui/index.ts`. Like `Button`, every primitive also takes `className?: string`, appended after its own classes for layout, and none takes `style`. Screens choose a variant for the look. Classes aren't merged, so a passed class can't reliably override a variant's.

```ts
// Single selection shown from selectedKey (the URL), never held inside. Enter or a click calls onRowAction.
type TableProps<T> = { "aria-label": string; columns: { id: string; name: string; isRowHeader?: boolean }[];
  rows: T[]; rowKey: (row: T) => string; renderCell: (row: T, columnId: string) => ReactNode;
  selectedKey?: string | null; onRowAction?: (key: string) => void; emptyState?: ReactNode };
// Controlled, for URL filters. "all" means no filter. React Aria 1.22's value/onChange.
type SelectProps = { label: string; options: { id: string; label: string }[]; value: string; onChange: (id: string) => void };
// Inline split pane, not modal. Focus moves to the heading on mount and when itemKey changes. Escape or close calls onClose.
type DetailPanelProps = PropsWithChildren<{ title: string; itemKey: string; onClose: () => void }>;
// href navigates through RouterBridge. `download` makes a plain browser download, as for evidence packs.
type LinkProps = PropsWithChildren<{ href: string; variant?: "inline" | "nav"; download?: boolean; isCurrent?: boolean }>;
// React Aria's RouterProvider, kept inside ui/ (ADR-016).
type RouterBridgeProps = PropsWithChildren<{ navigate: (href: string) => void; useHref?: (href: string) => string }>;
```

The static primitives are:
- `Chip`: `tone` is neutral, success, warning or danger, and its `children: string` always carries the meaning.
- `Card`: an optional `title`, and `padding` set to normal or none.
- `Spinner`: an indeterminate React Aria ProgressBar, with a `label`.
- `DescriptionList`: `items` of label and value pairs, each with an optional `mono`.

**The bridge.** `RootPage` in `routes/__root.tsx` wraps `SessionFrame` in `RouterBridge`. It passes `href => router.navigate({ to: href })`, and `useHref` from `router.buildLocation`. The file is a Page, it already calls `useRouter`, and ADR-017 lets only Pages import router hooks, so `app.tsx` stays as it is.

**Tokens.** `tokens.css` gains success and warning tones, each with an ink colour. Every chip tone meets WCAG AA at 4.5:1 for small text. Load more stays as DM-003's `Button` under the table, not `TableLoadMoreItem`.

## Test strategy

T1, so there are no locked tests. Each primitive has a Vitest file using Testing Library, run by `make check`, that covers its spec scenarios. Those are keyboard use on Table and Select, focus and Escape on DetailPanel, router and `download` links, and Chip text. Each primitive's test checks that a passed `className` is added, and has a `@ts-expect-error` line that passes `style`, so `make check`'s type check fails if a primitive ever accepts one.

The human walkthrough is keyboard only, after `make up`, on a scratch route in the Vite dev server. The route and the regenerated `routeTree.gen.ts` are reverted before committing. Tab through a Select, a Table and a DetailPanel, check the focus ring, and check the chip tones against a contrast checker. The result is noted on the final PR.

## Non-functional requirements

- **Performance:** N/A. The lists are paged at 50.
- **Security:** N/A. The primitives make no network call.
- **Accessibility:** behaviour comes from React Aria, every interactive primitive shows a focus ring, meaning is never carried by colour alone, and focus moves into the detail panel.
- **Privacy:** N/A. The tests use Northwind fixtures.

## Rollout, rollback and risks

The primitives ship with the registry image (ADR-015), and nothing uses them until DM-003 does. Rollback is reverting the PR.

- **Medium. DM-003 needs a prop this set lacks**, such as sorting. If the change is still open, the gap goes in `deviations.md`. If not, it becomes a small follow-up T1 change.
- **Low. The bridge is wired wrong, and links reload the page.** The Link test catches it.

## I'm not sure about

From Kishon, 5 November 2026:

- **New colour tokens.** The chip needs success and warning tones that `tokens.css` doesn't have yet. Which shades should they be, and do they pass contrast?
- **Load more in the table.** Should the table use React Aria's built-in load-more row, or keep DM-003's explicit Load more `Button` under the table? This plan keeps the button.
