# ADR-016: Use Tailwind and React Aria for UI Components

## Status

Accepted

## Date

2026-10-30

## Decision

Tailwind v4 is the only styling system. React Aria Components supplies behaviour and accessibility, and it ships no styles. We write our own small set of primitives.

1. **One token file.** Tailwind's theme lives in CSS, and its default palette is removed.
2. **React Aria stays in the primitives.** It is imported nowhere else.
3. **Variants live inside components.** A primitive's look comes from its variant prop. Every primitive also takes a `className`, appended after its own classes, for layout such as width, margin or grid placement. A different look is a new variant, not a class override.
4. **Lint enforces this.** The `style` prop is banned, and class validity and order are checked.
5. **The set stays small.** About fifteen primitives in total, and about eight for the demo console.
6. **The tokens are Type B's.** The token file is the `globals.css` of `@typeb/auro-design-system`, with its version and SHA-256 in a comment at the top. Fonts are bundled from `@fontsource`, so nothing loads from another origin. Dark mode follows the operating system. A new package version is diffed against that comment and lands as its own change.

## Overrides

- Ticket U-001: tokens per mockups.

## Rationale

With one styling system, nothing else competes with it. Generated component kits leave many files to own, with a weak update path. Mantine would have meant dropping Tailwind, which last time led to inline style objects.

Type B's design system is the look the console should have, and it records the contrast of each role, so the tokens don't need choosing screen by screen. The package isn't in any registry and ships its own components, so we take its tokens and fonts and keep our primitives, which this ADR already owns.

Layout depends on where a primitive sits, so it can't be a variant. Without `className`, every one-off placement would need a wrapper element or a new variant. We don't merge classes, so a passed class can't reliably override a variant's class, which keeps the look in the primitive.

## Consequences

- The UI stays consistent and easy to change.
- We write and maintain our own primitives.
- Colour, type and radius values come from the package, and the console doesn't invent its own. A console-side change, such as a larger scale for a demo, is logged as a deviation and offered back to the package.
- The demo's primitives aren't covered by DM-003's points, so they are planned separately.

## Alternatives Considered

- shadcn: rejected because of its maintenance model.
- Mantine: rejected, because it would replace Tailwind.
- HeroUI: considered as a fallback and not chosen.
- No `className` on primitives: rejected, because a special case would need a new variant or primitive.
- `className` merged with `tailwind-merge`, so screens can override anything: rejected, because screens could then restyle a primitive, and it adds a dependency.
