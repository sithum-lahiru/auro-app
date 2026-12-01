## MODIFIED Requirements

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
