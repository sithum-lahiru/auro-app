# Proto contract

`auro/` holds the one `.proto` Auro owns, the Authorizer's decision contract (ADR-004, ADR-029). buf builds it into `internal/generated/`. Vendor contracts such as `ext_authz` stay out.

## Rules

- **Change the `.proto`, then run `make generate`.** Never edit `internal/generated/`.
- **`v1` only grows.** Add files, messages, fields, RPCs and enum values. Never rename, renumber, retype or delete one, and never move a file.
- **The check is against `develop`.** `make check-breaking` runs buf's FILE rules against where your branch left `develop`, so a field your branch added can still change until it merges.
- **A deliberate break is declared.** Add the narrowest `ignore_only` entry to `buf.yaml` in the same PR, naming the rule and the file. The tech lead reviews `proto/`.

`make check` enforces these: `buf lint` through `make generate`, and `buf breaking` through `make check-breaking`.

## Printing a message

protobuf-go ignores `debug_redact`, so `approval_token` prints in full through `%v`, `String()`, `protojson`, `encoding/json` and `slog`. Never log or format an `authorizerpb` message, including in a gRPC interceptor or an error that wraps one. Convert it to `policy.Request` first, whose `Token` prints as `[redacted]`. Nothing checks this yet.
