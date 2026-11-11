# model-approval Specification

## Purpose
What a client's approved-model list guarantees (AURO-73, ADR-014, ADR-020, ADR-029): `models.yaml` has one shape, `ModelList` in `api/typespec/models.tsp`, and each entry names a pinned deployment of one model with its region, residency, status and the data classes it may receive; `internal/models.Parse` refuses a bad file as a whole, never loading part of it; a deployment has one key; an approved model's conditions hold for its own deployment; and the rule that allows or refuses a request lives in the Approved models pack, not in Go.

## Requirements

### Requirement: The approved-model list has one published shape

`api/typespec/models.tsp` SHALL define `ModelList`, and `make generate` SHALL emit `api/jsonschema/ModelList.json` from it. The schema SHALL reject unknown fields, and the Northwind file SHALL be valid against it.

#### Scenario: the Northwind file matches the schema

- **WHEN** `demo/northwind/resources/models.yaml` is validated against `api/jsonschema/ModelList.json`
- **THEN** it is valid

#### Scenario: the schema rejects an unknown field

- **WHEN** a copy of the Northwind file with a field `notes` on one model is validated against `api/jsonschema/ModelList.json`
- **THEN** it is invalid

#### Scenario: the generated schema is current

- **WHEN** `make generate` runs on a clean checkout
- **THEN** `git diff --exit-code api/` exits 0

### Requirement: A bad list fails to load as a whole

`models.Parse` SHALL return an error and no models for any file that breaks the rules in design.md. It SHALL never return part of a list.

#### Scenario: the Northwind file loads

- **WHEN** `Parse` reads `demo/northwind/resources/models.yaml`
- **THEN** it returns three models with no error, and `gpt-4.1-mini-canada-east` is pinned to `2025-04-14`

#### Scenario: an unknown field

- **WHEN** a model entry has a field `notes`
- **THEN** `Parse` returns an error naming `notes`

#### Scenario: a floating version

- **WHEN** a model's `version` is `latest`, `"*"` (quoted, because a bare `*` is YAML alias syntax) or `2024-latest`
- **THEN** `Parse` returns an error naming the model's key

#### Scenario: a repeated key

- **WHEN** two entries share the key `gpt-4o-canada-east`
- **THEN** `Parse` returns an error naming that key

#### Scenario: a repeated deployment

- **WHEN** two entries with different keys share `provider`, `family`, `version`, `region` and `deployment_kind`
- **THEN** `Parse` returns an error naming both keys

#### Scenario: another schema version

- **WHEN** the file has `schema_version: 2`
- **THEN** `Parse` returns an error naming `schema_version`, and no models

#### Scenario: an approval its own deployment breaks

- **WHEN** an `approved` model has `residency: US` and `conditions.residency: CA`
- **THEN** `Parse` returns an error naming the model's key and `residency`

#### Scenario: an approval its own deployment kind breaks

- **WHEN** an `approved` model has `deployment_kind: global` and `conditions.deployment_kinds: [standard]`
- **THEN** `Parse` returns an error naming the model's key and `deployment_kind`

#### Scenario: an unknown data class

- **WHEN** `allowed_data_classes` holds `secret`
- **THEN** `Parse` returns an error naming `secret`

#### Scenario: a repeated data class

- **WHEN** `allowed_data_classes` is `[pii, pii]`
- **THEN** `Parse` returns an error naming the model's key and `pii`

#### Scenario: a file over 1 MiB

- **WHEN** `Parse` is given 1 MiB and one byte of otherwise valid YAML
- **THEN** it returns an error saying the file is over 1 MiB, and no models
