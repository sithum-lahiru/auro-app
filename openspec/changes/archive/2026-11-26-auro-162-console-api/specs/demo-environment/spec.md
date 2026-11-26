## ADDED Requirements

### Requirement: The seeded policies name the apply that wrote them

The seed SHALL set `last_apply_id` of Northwind's three policies, `privacy-act-starter`, `approved-models` and `northwind-access`, to the apply it seeds, so the console's Policies screen can show the commit.

#### Scenario: the three policies (unit test)

- **WHEN** the seed has run
- **THEN** each of the three policies' `last_apply_id` is the seeded apply, whose repo is `northwind/policy` and whose status is `applied`, and `registry.Reader.Policy` for each, in `internal/registry`'s tests, has a `LastApply` with that commit
