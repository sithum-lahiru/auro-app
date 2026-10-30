# ADR-016: Use Tailwind and React Aria for UI Components

## Status

Accepted

## Date

2026-10-30

## Decision

Tailwind v4 is the only styling system. React Aria Components supplies behaviour and accessibility, and it ships no styles. We write our own small set of primitives.

1. **One token file.** Tailwind's theme lives in CSS, and its default palette is removed.
2. **React Aria stays in the primitives.** It is imported nowhere else.
3. **Variants live inside components.** Screens use a variant prop, not a raw class string.
4. **Lint enforces this.** The `style` prop is banned, and class validity and order are checked.
5. **The set stays small.** About fifteen primitives in total, and about eight for the demo console.

## Rationale

With one styling system, nothing else competes with it. Generated component kits leave many files to own, with a weak update path. Mantine would have meant dropping Tailwind, which last time led to inline style objects.

## Consequences

- The UI stays consistent and easy to change.
- We write and maintain our own primitives.
- The demo's primitives aren't covered by DM-003's points, so they are planned separately.

## Alternatives Considered

- shadcn: rejected because of its maintenance model.
- Mantine: rejected, because it would replace Tailwind.
- HeroUI: considered as a fallback and not chosen.
