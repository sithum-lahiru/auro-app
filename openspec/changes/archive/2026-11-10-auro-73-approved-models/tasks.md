# Tasks: AURO-73 approved-model list

Two groups, each under 600 changed lines excluding generated files. Either stacked sub PRs into `AURO-73/kishon/ApprovedModels`, or direct commits if they come in small.

## 1. Contract and demo file

- [x] `api/typespec/models.tsp` with its models sealed, in the `@jsonSchema` namespace `AuroFiles` with its own `using JsonSchema;`, using `DataClass` from `vocab.tsp`, imported from `main.tsp`, then `make generate`; `openapi.yaml` and the generated API types don't change
- [x] `demo/northwind/resources/models.yaml`, valid against `ModelList.json`
- [x] `make check` is green

## 2. The `internal/models` area

- [x] `Parse`, with every refusal in design.md
- [x] `go.mod`: `github.com/santhosh-tekuri/jsonschema/v6` becomes direct
- [x] Unit tests and the schema agreement test
- [x] The locked tests under `tests/acceptance/auro-73-approved-models/` pass

## 3. Close

- [x] `/self-review`, then the final PR into `develop`, which archives this change
