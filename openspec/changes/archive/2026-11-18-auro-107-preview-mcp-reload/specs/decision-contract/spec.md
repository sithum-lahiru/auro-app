# decision-contract

## MODIFIED Requirements

### Requirement: Northwind's demo cases match the demo registry

`demo/northwind/cases.yaml` SHALL be a valid case file that covers every demo scene's way in, using only keys the seed declares. Its scenarios are unit tests, not locked tests, so AURO-89's locked copy of "every name is the seed's", whose list of the seed's keys has no tools, is out of date.

#### Scenario: the file decodes

- **WHEN** `demo/northwind/cases.yaml` is decoded with unknown fields refused
- **THEN** `schema_version` is 1, there are at least 8 cases, names are unique, and every `entry_point`, `action`, data class and `expect` is a value of its `vocab.*` enum

#### Scenario: every name is the seed's

- **WHEN** every `principal`, `on_behalf_of`, `resource` and `routed_to` value is compared with the keys of the principals and resources the seed registers, declared or seeded and active, read from a seeded database, which include `tool:case-system.update-case`, `tool:case-system.search-cases` and `tool:case-system.send-case-file`
- **THEN** each is one of them, except in cases whose `reason_code` is `unknown_principal` or `unknown_resource`

#### Scenario: every scene is covered

- **WHEN** the cases are read
- **THEN** there is at least one gateway `allow` with `routed_to: model:model-y`, one gateway `pending`, one `hook` `deny`, one `connect` `deny`, one `deny` with `reason_code: unknown_principal`, and one with `reason_code: unknown_resource`
