# Design: AURO-191 shared components

## Interfaces

No contract change. New props, all in `console/src/shared/components/`:

```ts
// ui/Heading.tsx
export type HeadingProps = PropsWithChildren<{
  /** The element: h1, h2 or h3. It says nothing about the size. */
  level: 1 | 2 | 3;
  /** "page" is the screen's title, in the accent colour. The rest are in ink. */
  size: "page" | "lg" | "base" | "sm";
  id?: string;
  ref?: Ref<HTMLHeadingElement>;
  /** For a heading that takes focus from code. `Heading` then drops its own outline. */
  tabIndex?: number;
  className?: string;
}>;

// ui/Text.tsx
export type TextProps = PropsWithChildren<{
  variant?: "body" | "muted" | "caption" | "mono" | "number";
  /** The element. A span by default. */
  as?: "span" | "p" | "div";
  /** `number` only. */
  tone?: "plain" | "danger" | "brand";
  className?: string;
}>;

// ui/Icon.tsx
export type IconName = ScreenIconName | "clock" | "check" | "dot";
export type IconProps = {
  name: IconName;
  /** "current" takes the text's colour, and "muted" is `text-ink-muted`. */
  tone?: "current" | "muted";
  className?: string;
};

// ui/StatTile.tsx
export type StatTileProps = PropsWithChildren<{
  /** "—" when absent. */
  value?: number;
  tone?: "plain" | "danger" | "brand";
  className?: string;
}>;

// ui/Time.tsx
export type TimeProps = {
  /** An ISO timestamp from the API. */
  at: string;
  /** "full" is `formatTime`, and "recent" is `formatRecent` with the full time as its title. */
  format?: "full" | "recent";
  /** "mono" is `font-mono`, and "muted" is `text-ink-muted`. */
  variant?: "plain" | "mono" | "muted";
  className?: string;
};

// layout/ListWithPanel.tsx
export type ListWithPanelProps = PropsWithChildren<{
  /** The open panel. With none, the list takes the full width. */
  panel?: ReactNode;
  /** The Overview's portal slot: the panel's box always renders, and hides while it's empty. */
  panelRef?: Ref<HTMLDivElement>;
  /** Layout classes for the list's column. */
  className?: string;
}>;
```

`CardProps` and `DescriptionItem` don't change. `ScreenIconName` moves to `Icon.tsx`.

## Decisions

1. **`Heading` takes `level` and `size` apart.** Each call site passes the size it has today: `lg` in `Card` and `DetailPanel`, `base` in `EmptyState`, `sm` for the three `h3`s, `page` in `PageHeader`. Nothing is evened out. A heading with a `tabIndex` only takes focus from code, so `Heading` adds `outline-none` itself, and `DetailPanel`, `PageHeader` and `EmptyState` stop passing it.
2. **`Text` covers the repeated roles, not every class.** `muted` is `text-ink-muted`, `caption` is `text-sm text-ink-muted`, `mono` is `font-mono`, and `number` is the tile's number. A site moves to `Text` only when a variant gives exactly its classes. One-off class strings stay as they are.
3. **`Icon` holds one set.** The sidebar's fifteen paths, plus the panel's `clock`, `check` and `dot`. The 15px, 1.8-stroke `<svg>` is written once. It draws in the text's colour, as the sidebar's and the panel's icons do now, and `tone="muted"` is the agent mark in `ApprovalTable`. `ApprovalTable` uses `agents`, and its copy goes. The Brand mark and `Select`'s ▾ and ✓ stay.
4. **`StatTile` is the tile both screens draw.** A `Card`, the number, and the label as children, in one paragraph, so a screen reader still reads them together. Policies' "—" for a missing value moves into it.
5. **`Card` is a region only with a title.** Untitled, it's a `<div>`. `PendingBanner` keeps its own named `<section>`, and the `Card` inside is then a `<div>`. `EmptyState` is a `<div>` too: its `<section>` has no name, and its heading already says what it is.
6. **The sidebar's labels are `<p>`s** with the same id and classes. Each list keeps `aria-labelledby`.
7. **`Time` writes every timestamp.** It replaces the hand-written `<time>` in `DecisionTable`, with `variant="mono"`, and in the approval panel's expiry line, and wraps the eight plain ones, with `variant="muted"` for Earlier records. Two stay hand-written. `RecentDecisions`' time is `font-mono text-xs`, a size no variant has, and one cell doesn't earn a variant. `PendingBanner`'s "Expires in 23 hours" is a point in time that `Time` has no format for. A description list's value is already a node, so "Decided 24 Nov, 10:39 by Jordan Blake" holds a `Time` and text. Plain dates, such as a pack's period, stay text.
8. **Waiting is a `<span>`,** on a pending row and a closed one, with the title each has now, as the "—" row already is. A length isn't a point in time. Kasun raised it from the review of #479.
9. **`ListWithPanel` is the one list-and-panel layout:** `flex items-start gap-6`, a `min-w-0 flex-1` column, and a `sticky top-8 w-96 shrink-0` box. The Overview passes `panelRef` for its portal slot.
10. **`className` stays layout only** (ADR-016). Colour, font and the focus outline come from `tone`, `variant` and `tabIndex` above, never from a call site's `className`.
11. **`Dialog` goes.** No screen uses it, and a primitive is built only when a screen needs it (`console/CLAUDE.md`). Git keeps it.

## Test strategy

T1, so there are no locked tests. Vitest covers each new primitive and each "(unit test)" scenario. Existing View and Section tests must pass unchanged, apart from `Sidebar.test.tsx` and `ScreenNavSection.test.tsx`, which look for the sidebar's headings today, and `ApprovalInboxSection.test.tsx`, whose match for " by Jordan Blake" starts with a space that the `<time>` now sits before.

No visual change is checked by screenshot, not committed. A throwaway Playwright spec takes the five screens at 1280 and 1440, in light and dark, and the four that have a panel again with it open. It copies `stubApi` from `direct-loads.spec.ts`, which answers with data. `smoke.spec.ts`'s stub answers every list empty, so its screens would pass with nothing on them. The set also has `/approvals?tab=decided` with the decided approval open, for a closed row's Waiting and the panel's Decided line, which `-Screens` rewrites. It sets `page.clock` to one fixed time before each page loads, so "9 min" and "Expires in 23 hours" read the same on every run. It runs once on `develop` to write the baselines, then on each sub PR's branch with `toHaveScreenshot`. A difference is fixed, or goes to Nabeel. The Load more error isn't in the set, and neither are AURO-213's three placeholder pages: their untitled `Card`s change from `<section>` to `<div>` unseen, which is accepted, since the five screens cover `Card`, `PageHeader` and `Table`.

Playwright's `/overview` direct load gains one assertion: the first heading is the `h1` "Overview".

## Non-functional requirements

- **Performance:** N/A.
- **Security:** N/A.
- **Accessibility:** better. No unnamed regions, the heading outline starts at the page's `h1`, and timestamps are machine-readable. The sidebar's groups are still named lists.
- **Privacy:** N/A.

## Rollout and rollback

Console only, embedded in the registry image. It isn't needed for the 8 Dec demo, so it can land after Thahsan's UAT cut. Rollback is reverting the commit.

## Observability

Nothing new is logged. The check within the hour is the screenshot run on the merged `develop`.

## Risks

- **A screen reader user loses the sidebar's headings as jump points.** The lists are still named, and the page's own headings are what's left in the outline.
- **A class order change moves a pixel.** A primitive's classes come before `className`, so a moved class can change which rule wins. The screenshot run is the guard.
- **The screenshot run isn't in CI,** so a later change can break the look unseen, as today.

## Stop and amend

- Any change the screenshot run can see, other than the Load more error.
- A new dependency, such as an icon package.

## I'm not sure about

Piyal's open points, for Thahsan in the plan review:

- **How far `Text` goes.** Decision 2 moves only the sites a variant matches exactly, and leaves one-off class strings. The other way is to move every text class, about 60 sites in 30 files, which needs a `size` prop and more variants.
- **Due Fri 4 Dec.** A plan and three stacked sub PRs with a screenshot run each is tight for two days. If it slips, `-Primitives` and `-Shared` can land first and `-Screens` after the demo.
- **The overlap with AURO-192.** `-Screens` waits for #501. If #501 is late, `-Screens` is late too.
