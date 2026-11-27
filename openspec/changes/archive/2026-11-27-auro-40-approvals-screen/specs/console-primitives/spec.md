## ADDED Requirements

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
