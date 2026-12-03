## MODIFIED Requirements

### Requirement: The filter select is controlled and keyboard operable

The Select SHALL take its value from props and report a choice through `onChange`. It SHALL be operable by keyboard alone. With `isDisabled`, its trigger SHALL be disabled, and it SHALL report no choice, and it SHALL look disabled, as a disabled `Button` does.

#### Scenario: choose a filter with the keyboard

- **WHEN** a user tabs to the "Result" select, opens it with Enter, moves to "Blocked" with the arrow keys and presses Enter
- **THEN** `onChange` is called with `"deny"`, and the select's shown value follows only when its `value` prop changes

#### Scenario: a disabled select (unit test)

- **WHEN** a Select renders with `isDisabled`, and a user clicks its trigger
- **THEN** the trigger is disabled and out of the tab order, it has `data-disabled:cursor-not-allowed` and `data-disabled:opacity-50`, no list opens, and `onChange` isn't called
