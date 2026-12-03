## ADDED Requirements

### Requirement: The approval panel while a decision saves

While a decision saves, the pressed answer SHALL be pending: it keeps focus, posts only once, and shows a spinner. The other answer and Close SHALL be disabled, Escape SHALL do nothing, and the note SHALL be read-only. When it ends, the panel SHALL behave as "Approvals inbox" says. After a 409 or 404, the note SHALL stay read-only.

#### Scenario: the pressed answer is pending (unit test)

- **WHEN** an approver presses Approve, and the API hasn't answered
- **THEN** Approve has focus, `data-pending`, `aria-disabled="true"` and a spinner, and "Deny with reason" is disabled

#### Scenario: Deny is pending (unit test)

- **WHEN** an approver presses "Deny with reason", and the API hasn't answered
- **THEN** "Deny with reason" has focus, `data-pending` and a spinner, and Approve is disabled

#### Scenario: one press, one post (unit test)

- **WHEN** an approver presses Approve, and presses it again before the API answers
- **THEN** the console posts once

#### Scenario: the note is held (unit test)

- **WHEN** an approver types "Add the case number first.", presses "Deny with reason", and types more before the API answers
- **THEN** the note is read-only and still reads "Add the case number first."

#### Scenario: Close is held (unit test)

- **WHEN** a decision is saving, and the approver presses Close or Escape
- **THEN** Close is disabled, and the panel calls neither `onClose` nor `onDecided`

#### Scenario: it ends on success (unit test)

- **WHEN** the API answers 200 to a pending Approve
- **THEN** the panel calls `onDecided` once

#### Scenario: it ends on a refusal (unit test)

- **WHEN** the API answers 403 `not-an-approver` to a pending Approve
- **THEN** the panel shows that Problem's `title`, both answers and Close are enabled, the note is editable with its text kept, and Approve still has focus

#### Scenario: decided elsewhere, the note stays read-only (unit test)

- **WHEN** the API answers 409 `already-decided` to a pending Approve
- **THEN** the answers have gone, and the note is read-only with its text kept

#### Scenario: the presenter sees it save (walkthrough)

- **WHEN** Jordan Blake approves scene 4's approval on `make up`, with the network throttled to Slow 4G
- **THEN** Approve shows a spinner, the note and Close are held until the panel closes, and focus lands on the first row
