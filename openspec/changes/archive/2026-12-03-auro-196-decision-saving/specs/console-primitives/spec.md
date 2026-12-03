## MODIFIED Requirements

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

## ADDED Requirements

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
