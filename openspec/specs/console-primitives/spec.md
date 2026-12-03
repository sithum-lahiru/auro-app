# console-primitives Specification

## Purpose
The console's shared UI primitives (AURO-86, ADR-016): the only place React Aria is imported; each primitive takes a variant for its look and a `className` for layout, never a `style`; the table, select and detail panel work by keyboard alone; a result is always text, never colour alone; and links navigate through the router instead of reloading the page.

## Requirements

### Requirement: The demo primitives

`console/src/shared/components/ui/` SHALL export `Table`, `Chip`, `Select`, `Card`, `DetailPanel`, `Link`, `RouterBridge`, `Spinner`, `DescriptionList`, `Tabs`, `SegmentedControl`, `TextArea`, `Heading`, `Text`, `Icon`, `StatTile` and `Time`, alongside `Button`. Each SHALL accept a `className`, appended after its own classes for layout, and none SHALL accept a `style` prop. A screen SHALL choose a variant for the look (ADR-016).

#### Scenario: layout classes from screens

- **WHEN** a View passes `className="w-full"` to a primitive
- **THEN** the rendered element has `w-full` as well as its variant's classes

#### Scenario: no inline styles from screens

- **WHEN** a View passes `style` to any primitive and `make check` runs
- **THEN** the type check fails

### Requirement: The table is keyboard reachable

The Table SHALL let a keyboard user move between rows with the arrow keys and open a row with Enter. It SHALL show the row whose key equals `selectedKey` as selected.

#### Scenario: open a decision with the keyboard

- **WHEN** a user focuses a table of three Northwind decisions, presses Down once and then Enter
- **THEN** `onRowAction` is called once, with the second row's key

#### Scenario: the selected row comes from the URL

- **WHEN** the table renders with `selectedKey` set to the second row's key
- **THEN** that row has `aria-selected="true"`, and no other row does

### Requirement: Results are text, not colour alone

The Chip SHALL render its label as visible text in every tone.

#### Scenario: a blocked result

- **WHEN** a Chip renders with tone `danger` and the text "Blocked"
- **THEN** "Blocked" is visible text in the document

### Requirement: The filter select is controlled and keyboard operable

The Select SHALL take its value from props and report a choice through `onChange`. It SHALL be operable by keyboard alone. With `isDisabled`, its trigger SHALL be disabled, and it SHALL report no choice, and it SHALL look disabled, as a disabled `Button` does.

#### Scenario: choose a filter with the keyboard

- **WHEN** a user tabs to the "Result" select, opens it with Enter, moves to "Blocked" with the arrow keys and presses Enter
- **THEN** `onChange` is called with `"deny"`, and the select's shown value follows only when its `value` prop changes

#### Scenario: a disabled select (unit test)

- **WHEN** a Select renders with `isDisabled`, and a user clicks its trigger
- **THEN** the trigger is disabled and out of the tab order, it has `data-disabled:cursor-not-allowed` and `data-disabled:opacity-50`, no list opens, and `onChange` isn't called

### Requirement: The detail panel takes focus

The DetailPanel SHALL move focus to its heading when it mounts and when `itemKey` changes, however the record was opened. Escape and its close button SHALL call `onClose`. With `isCloseDisabled`, its close button SHALL show disabled and call nothing, and Escape SHALL still call `onClose`, so the host decides whether to close.

#### Scenario: open, then switch decisions

- **WHEN** a DetailPanel mounts, and then rerenders with a different `itemKey`
- **THEN** its heading has focus after each of the two renders

#### Scenario: close with Escape

- **WHEN** focus is inside the panel and the user presses Escape
- **THEN** `onClose` is called once

#### Scenario: open with the mouse

- **WHEN** a person clicks a row on `/decisions` and then presses Escape
- **THEN** the panel's heading has focus after the click, and the panel closes on Escape

#### Scenario: Close held (unit test)

- **WHEN** a `DetailPanel` renders with `isCloseDisabled`, and focus is inside it, and the user presses Escape
- **THEN** its Close button is disabled, and `onClose` is called once

#### Scenario: Close by default (unit test)

- **WHEN** a `DetailPanel` renders without `isCloseDisabled`
- **THEN** its Close button is enabled

### Requirement: Links navigate through the router

A `Link` inside `RouterBridge` SHALL navigate by calling the bridge's `navigate`, not by reloading the page. A `Link` with `download` SHALL render a plain anchor with the `download` attribute.

#### Scenario: a nav link

- **WHEN** a user clicks a `Link` to `/approvals` inside a `RouterBridge`
- **THEN** `navigate` is called with `/approvals`

#### Scenario: the evidence download

- **WHEN** a `Link` renders with `download` and the href `/api/v1/evidence-packs/<id>/file`
- **THEN** the anchor has the `download` attribute and that href

### Requirement: The tabs are controlled and keyboard operable

`console/src/shared/components/ui/` SHALL export the tabs in four parts: `Tabs`, `TabList`, `Tab` and `TabPanel`. `Tabs` SHALL take the selected key from its caller and report a change, and SHALL NOT hold the selection itself. The arrow keys SHALL move between tabs, and the selected tab SHALL have `aria-selected="true"`. Each part SHALL accept a `className`, and no `style`, as the other primitives do.

#### Scenario: arrow keys (unit test)

- **WHEN** focus is on the first of three tabs and the right arrow key is pressed
- **THEN** focus moves to the second tab, and `onSelectionChange` is called with its key

#### Scenario: controlled (unit test)

- **WHEN** the caller passes a selected key and keeps it after `onSelectionChange`
- **THEN** the same tab stays selected

#### Scenario: a tab names its panel (unit test)

- **WHEN** a `TabList` and a `TabPanel` sit in different places inside one `Tabs`
- **THEN** the selected tab's `aria-controls` names the `TabPanel`, and the `TabPanel` is labelled by that tab

### Requirement: The segmented control is a labelled choice of one

`SegmentedControl` SHALL show a short list of options as one group with an accessible name, with exactly one chosen. It SHALL be controlled: the chosen option comes from `value`, and a choice calls `onChange` with the option's id. It SHALL be operable with the keyboard, and the chosen option SHALL be marked in more than colour.

#### Scenario: one of four (unit test)

- **WHEN** it renders four options with the second as its `value`
- **THEN** the group has its label as its name, the second option is the checked one, and no other is

#### Scenario: a choice by keyboard (unit test)

- **WHEN** a person tabs to the group and presses the right arrow
- **THEN** `onChange` is called once with the third option's id, and the checked option doesn't change until `value` does

### Requirement: A chip stays on one line

`Chip` SHALL keep its text on one line, however narrow its container.

#### Scenario: a long result (unit test)

- **WHEN** a `Chip` renders "Sent for approval"
- **THEN** it has `whitespace-nowrap`

### Requirement: Enabled controls show a pointer

An enabled `Button`, `Tab`, `SegmentedControl` option, `Select` trigger and option SHALL show the pointer cursor. A `Table` row SHALL show it only when the table has `onRowAction`. A disabled `Button` SHALL keep `cursor-not-allowed`.

#### Scenario: an enabled control (unit test)

- **WHEN** a `Button`, a `Tab`, a segment, a `Select`'s trigger and option, and a row of a table with `onRowAction` render enabled
- **THEN** each has `cursor-pointer`

#### Scenario: a disabled button (unit test)

- **WHEN** a `Button` renders with `isDisabled`
- **THEN** it has both `cursor-pointer` and `data-disabled:cursor-not-allowed`

#### Scenario: a disabled button in the browser (walkthrough)

- **WHEN** a person hovers the disabled "Export to SIEM" on `/decisions`
- **THEN** the cursor is not-allowed, not the pointer

#### Scenario: a read-only table (unit test)

- **WHEN** a table renders without `onRowAction`
- **THEN** no row has `cursor-pointer`

### Requirement: A table column can be kept on one line

A `TableColumn` SHALL accept `noWrap`. The Table SHALL keep a `noWrap` column's header and cells on one line.

#### Scenario: a column on one line (unit test)

- **WHEN** a column has `noWrap`
- **THEN** its header and each of its cells have `whitespace-nowrap`, and no other column's do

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

### Requirement: A button shows it's pending

A `Button` with `isPending` SHALL show a spinner after its label, drawn in the label's colour, and SHALL keep its full opacity. It SHALL keep focus, and a press SHALL do nothing. It SHALL show the wait cursor, not the pointer.

#### Scenario: a pending button (unit test)

- **WHEN** a `Button` renders with `isPending`
- **THEN** it has `data-pending` and `aria-disabled="true"`, no `data-disabled`, a `progressbar` inside it after its label, and `data-pending:cursor-wait`

#### Scenario: a pending press (unit test)

- **WHEN** a pending `Button` with focus is pressed with the mouse and with Enter
- **THEN** its `onPress` isn't called, and it still has focus

#### Scenario: Load more while loading (unit test)

- **WHEN** a `LoadMoreTable` is loading more
- **THEN** its Load more button has `data-pending` and a `progressbar`

### Requirement: A text area can be read-only

A `TextArea` with `isReadOnly` SHALL show its value and take focus, and SHALL not change when typed in.

#### Scenario: typing in a read-only field (unit test)

- **WHEN** a `TextArea` renders "Add the case number first." with `isReadOnly`, and a user focuses it and types
- **THEN** it has focus, its value is unchanged, and `onChange` isn't called
