## MODIFIED Requirements

### Requirement: The detail panel takes focus

The DetailPanel SHALL move focus to its heading when it mounts and when `itemKey` changes, however the record was opened. Escape and its close button SHALL call `onClose`.

#### Scenario: open, then switch decisions

- **WHEN** a DetailPanel mounts, and then rerenders with a different `itemKey`
- **THEN** its heading has focus after each of the two renders

#### Scenario: close with Escape

- **WHEN** focus is inside the panel and the user presses Escape
- **THEN** `onClose` is called once

#### Scenario: open with the mouse

- **WHEN** a person clicks a row on `/decisions` and then presses Escape
- **THEN** the panel's heading has focus after the click, and the panel closes on Escape

## ADDED Requirements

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
