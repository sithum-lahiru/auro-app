# API contract

TypeSpec in `typespec/` is the source for the Auro API, and `make generate` emits `openapi/` and `jsonschema/` from it (ADR-014). Every operation follows ADR-030.

## Rules

- **Change TypeSpec, then run `make generate`.** Never edit `openapi/`, `jsonschema/` or any generated client.
- **Routes are relative.** The `Auro` namespace carries `@route("/api/v1")`, and an operation's route is `@route("decisions")`. A collection's operations sit in one `interface` with an `@tag`.
- **Errors are the default response.** Every operation returns `X | ProblemResponse`. Never put `@statusCode` on `Problem`, and never list a 4xx or 5xx.
- **A list is a page.** Declare `model XPage is Page<X>;` and spread `...PageParams`. Never return a bare array, and never add a `total`.
- **Filters** are one `@query` per field. A filter that takes several values uses `@query(#{ explode: true })`. A time range is `from` and `to`.
- **Names:** camelCase fields and query parameters, `id` or `…Id` as the `uuid` scalar, `…At` as `utcDateTime`, and `…Ms` as `int32`. A vendor's own id is `externalId` or `…ExternalId`, a string.
- **The vocabulary is `vocab.tsp`,** value for value with `vocab.*` in `docs/data-model.md`. A new value is a migration first. `model` is a TypeSpec keyword, so it's escaped.
- **Wire-only shapes go in `http.tsp`,** in `AuroHttp`, so JSON Schema never emits them.
- **`v1` only grows.** Add fields, operations and enum values. Never rename, remove or retype one.
- **Policy YAML shapes are file contracts.** They keep their snake_case, and the conventions check doesn't judge them.

`make check` enforces these. `internal/api/contract_test.go` walks the contract from its paths and names each rule an operation breaks.
