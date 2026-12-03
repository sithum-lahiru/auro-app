## MODIFIED Requirements

### Requirement: The demo primitives

`console/src/shared/components/ui/` SHALL export `Table`, `Chip`, `Select`, `Card`, `DetailPanel`, `Link`, `RouterBridge`, `Spinner`, `DescriptionList`, `Tabs`, `SegmentedControl`, `TextArea`, `Heading`, `Text`, `Icon`, `StatTile` and `Time`, alongside `Button`. Each SHALL accept a `className`, appended after its own classes for layout, and none SHALL accept a `style` prop. A screen SHALL choose a variant for the look (ADR-016).

#### Scenario: layout classes from screens

- **WHEN** a View passes `className="w-full"` to a primitive
- **THEN** the rendered element has `w-full` as well as its variant's classes

#### Scenario: no inline styles from screens

- **WHEN** a View passes `style` to any primitive and `make check` runs
- **THEN** the type check fails

## ADDED Requirements

### Requirement: A heading's level and size are set apart

`Heading` SHALL render the element its `level` names, in the size its `size` names, and neither SHALL change the other.

#### Scenario: a small second-level heading (unit test)

- **WHEN** a `Heading` renders with `level={2}` and `size="base"`
- **THEN** it's an `h2` with `text-base`, and the same `size` with `level={3}` is an `h3` with `text-base`

### Requirement: A card is a region only with a title

`Card` SHALL render a `<section>` named by its title when it has one, and a `<div>` when it has none.

#### Scenario: an untitled card (unit test)

- **WHEN** a `Card` renders with no title
- **THEN** there is no `section` element, and no region role

#### Scenario: a titled card (unit test)

- **WHEN** a `Card` renders with the title "Recent decisions"
- **THEN** it's a region named "Recent decisions"

### Requirement: A timestamp is a time element

`Time` SHALL render a `<time>` whose `dateTime` is the timestamp it was given, with the console's own text for it.

#### Scenario: a full timestamp (unit test)

- **WHEN** `Time` renders a timestamp that is 24 Nov at 10:39 in the browser's own time zone
- **THEN** it's a `<time>` with that timestamp in `dateTime`, reading "24 Nov, 10:39"

#### Scenario: a recent timestamp (unit test)

- **WHEN** `Time` renders a timestamp from today with `format="recent"`
- **THEN** it reads the time alone, and its title is the full timestamp

### Requirement: Icons come from one set

`Icon` SHALL draw every line icon the console uses, by name, hidden from screen readers. No feature SHALL draw its own line-icon `<svg>`.

#### Scenario: an icon by name (unit test)

- **WHEN** `Icon` renders with `name="agents"`
- **THEN** it's an `svg` with `aria-hidden="true"`

#### Scenario: no copies (unit test)

- **WHEN** the console's source is searched for `<svg`
- **THEN** it's found only in `Icon.tsx` and `Brand.tsx`
