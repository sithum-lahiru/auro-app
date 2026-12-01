# console-design-system Specification

## Purpose
The console's look (AURO-102, ADR-016): its tokens and fonts are Type B's design system, bundled and served from the console's own origin; dark mode follows the operating system; and the shared primitives take their colour, radius and focus ring from those tokens.

## Requirements

### Requirement: Type B tokens, light and dark

The console SHALL use the tokens of `@typeb/auro-design-system` 0.1.0 from `shared/styles/tokens.css`, keeping the nine existing token names. It SHALL use the dark values when the operating system prefers a dark colour scheme.

#### Scenario: light mode

- **WHEN** the console loads in a browser with a light colour scheme
- **THEN** the body's background is `#F5F7F7` and its text is `#021518`

#### Scenario: dark mode follows the OS

- **WHEN** the console loads in a browser with a dark colour scheme
- **THEN** the body's background is `#021518`, its text is `#E7EBEB`, and the root's computed `color-scheme` is `light dark`

### Requirement: Fonts from the console's own origin

The console SHALL render in Funnel Sans and DM Mono, bundled from `@fontsource`. It SHALL fetch nothing from outside its own origin.

#### Scenario: the fonts load locally

- **WHEN** the console loads
- **THEN** the body's font is Funnel Sans, `document.fonts` reports it loaded, and every request the page made went to the console's own origin

#### Scenario: the built bundle carries its fonts

- **WHEN** the console is built into a temporary directory
- **THEN** the build output contains the twelve `.woff2` files named in `design.md`, and none of its CSS has a `url()` or `@import` pointing at `http://`, `https://` or `//`

#### Scenario: every token the primitives use exists

- **WHEN** the console is built into a temporary directory
- **THEN** the built CSS defines every `--color-*`, `--radius-*` and `--shadow-*` variable that a class in `shared/components/` uses, and has a rule for each class this spec names

### Requirement: Status tones map onto Type B roles

`Chip` SHALL keep its tones, `neutral`, `success`, `warning` and `danger`. `success`, `warning` and `danger` SHALL render as the package's soft tint with its text colour, and `neutral` as `surface-2` with `ink-muted`. The label SHALL always be visible text.

#### Scenario: an allowed decision

- **WHEN** a Chip renders with tone `success` and the text "Allowed"
- **THEN** "Allowed" is visible text, and the chip has `bg-accent-soft` and `text-accent-text`

#### Scenario: a blocked decision

- **WHEN** a Chip renders with tone `danger` and the text "Blocked"
- **THEN** "Blocked" is visible text, and the chip has `bg-danger-soft` and `text-danger-text`

#### Scenario: a neutral chip

- **WHEN** a Chip renders with tone `neutral` and the text "Logged"
- **THEN** "Logged" is visible text, and the chip has `bg-surface-2` and `text-ink-muted`

### Requirement: Keyboard focus uses the focus token

Every interactive primitive SHALL show its keyboard focus ring in the `focus` token. A `Table` SHALL draw the ring on the row, whether the row or one of its cells has focus, and never on one cell. The row's ring SHALL be an outline, which Chromium and WebKit paint on a table row.

#### Scenario: tabbing to a button

- **WHEN** a keyboard user tabs to a `Button`
- **THEN** it has `data-focus-visible:ring-focus`

#### Scenario: tabbing to the other interactive primitives

- **WHEN** a keyboard user tabs to a `Link`, a `Select`'s trigger and option, and a `Table`'s header
- **THEN** each has `data-focus-visible:ring-focus`

#### Scenario: tabbing to a table's row (unit test)

- **WHEN** a keyboard user tabs to a `Table`
- **THEN** the row has `data-focus-visible:outline-focus`

#### Scenario: focus on a cell (unit test)

- **WHEN** a keyboard user tabs to a `Table` and presses the right arrow
- **THEN** the cell has focus and no ring class of its own, and its row has `data-focus-visible-within:outline-focus`
