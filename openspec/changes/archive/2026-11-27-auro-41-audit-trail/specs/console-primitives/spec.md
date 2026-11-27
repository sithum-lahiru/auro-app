## ADDED Requirements

### Requirement: The segmented control is a labelled choice of one

`SegmentedControl` SHALL show a short list of options as one group with an accessible name, with exactly one chosen. It SHALL be controlled: the chosen option comes from `value`, and a choice calls `onChange` with the option's id. It SHALL be operable with the keyboard, and the chosen option SHALL be marked in more than colour.

#### Scenario: one of four (unit test)

- **WHEN** it renders four options with the second as its `value`
- **THEN** the group has its label as its name, the second option is the checked one, and no other is

#### Scenario: a choice by keyboard (unit test)

- **WHEN** a person tabs to the group and presses the right arrow
- **THEN** `onChange` is called once with the third option's id, and the checked option doesn't change until `value` does
