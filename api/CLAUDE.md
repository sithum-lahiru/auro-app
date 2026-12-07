# API contract

TypeSpec in `typespec/` is the source for the Auro API, and `make generate` emits `openapi/` and `jsonschema/` from it (ADR-014). Every operation follows ADR-030.

## Rules

- **Change TypeSpec, then run `make generate`.** Never edit `openapi/`, `jsonschema/` or any generated client. The one hand-written file there is `jsonschema/jsonschema.go`, which embeds the schemas for Go code that reads a file contract.
- **Routes are relative.** The `Auro` namespace carries `@route("/api/v1")`, and an operation's route is `@route("decisions")`. A collection's operations sit in one `interface` with an `@tag`.
- **Singletons are `/me`, `/summary` and `/deployment`.** Each is one read-only object with no id. Any other singleton needs a decision (ADR-033).
- **Errors are the default response.** Every operation returns `X | ProblemResponse`. Never put `@statusCode` on `Problem`, and never list a 4xx or 5xx.
- **A list is a page.** Declare `model XPage is Page<X>;` and spread `...PageParams`. Never return a bare array, and never add a `total`.
- **Only `/summary` counts rows** of a collection or a time range, over at most 31 days (ADR-033). A count of a bounded relation on one item, such as a policy's `ruleCount`, is an ordinary field.
- **Filters** are one `@query` per field. A filter on an enum or an id takes several values from the start, with `@query(#{ explode: true })` (ADR-033). A time range is `from` and `to`.
- **A plural filter beside a singular one.** When `v1` already has a single-value filter, the one that takes several is the field's plural, such as `statuses` beside `status`. Sending both is a 400, and the singular has no default in the contract, because `validate` writes a default into every request that leaves the parameter out (ADR-033).
- **Names:** camelCase fields and query parameters, `id` or `…Id` as the `uuid` scalar, `…At` as `utcDateTime`, and `…Ms` as `int32`. A vendor's own id is `externalId` or `…ExternalId`, a string.
- **The vocabulary is `vocab.tsp`,** value for value with `vocab.*` in `docs/data-model.md`. A new value is a migration first. `model` is a TypeSpec keyword, so it's escaped.
- **Wire-only shapes go in `http.tsp`,** in `AuroHttp`, so JSON Schema never emits them.
- **`v1` only grows.** Add fields, operations and enum values. Never rename, remove or retype one.
- **Policy YAML shapes are file contracts.** They keep their snake_case, and the conventions check doesn't judge them.

`make check` enforces these. `internal/api/contract_test.go` walks the contract from its paths and names each rule an operation breaks.
