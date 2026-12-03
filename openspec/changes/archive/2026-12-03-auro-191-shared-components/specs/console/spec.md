## ADDED Requirements

### Requirement: The heading outline starts at the page's title

The sidebar's group labels SHALL NOT be headings. Each group's list SHALL still be named by its label.

#### Scenario: the sidebar has no headings (unit test)

- **WHEN** an admin's session renders the frame
- **THEN** the sidebar holds no heading, and its four lists are named Platform, Govern, Catalogue and Spend and proof

#### Scenario: the first heading on a screen

- **WHEN** an admin opens `/overview`
- **THEN** the first heading in the document is the `h1` "Overview"

### Requirement: Times are marked up for what they are

Every timestamp from the API that the console shows SHALL be a `<time>` with the timestamp in `dateTime`. Fixed text that only reads as a time, such as a placeholder page's "Signed 1 Oct", has no timestamp behind it and stays text. A length of time, such as Approvals' Waiting, SHALL NOT be a `<time>` that names a point in time. An expiry line, such as "Expires in 23 hours", names a point in time, and MAY be a `<time>` with the expiry in `dateTime`.

#### Scenario: a decision's detail (unit test)

- **WHEN** the decision panel shows a decision made on 24 Nov at 10:39
- **THEN** "24 Nov, 10:39" is a `<time>` whose `dateTime` is the decision's `at`

#### Scenario: Waiting (unit test)

- **WHEN** Approvals lists scene 4's pending approval, asked 9 minutes ago, and an approved one that waited 2 minutes
- **THEN** Waiting reads "9 min" and "2 min", each in a `<span>` with the title it has today, and neither cell holds a `<time>`
