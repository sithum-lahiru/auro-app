# OpenTelemetry's OTLP logs contract

The four files under `opentelemetry/` are `opentelemetry-proto`'s, copied byte for byte at one release. They keep their paths, because each imports the others by path. Never edit them. Each keeps its own Apache 2.0 licence header, and upstream's line endings, which `.gitattributes` (`third_party/** -text`) stops Git from converting. To move to a new release, copy the four files at that tag, update both tables and run `make generate` (AURO-336).

| Field | Value |
|---|---|
| Source | <https://github.com/open-telemetry/opentelemetry-proto/tree/v1.12.0/opentelemetry/proto> |
| Release | `v1.12.0` |
| The release's commit | `ecc4a208ffff407fe3d29740ae7cc7f998e4a9d0` |

| File | Last commit to the file | sha256 |
|---|---|---|
| `opentelemetry/proto/collector/logs/v1/logs_service.proto` | `a46b66e47a8ca53ae2ac60b9d1b9828c1d5faea4` | `0252687fc8f59d139ced709d383e83678e9bd4957bdbe76077242f1c32363fa5` |
| `opentelemetry/proto/logs/v1/logs.proto` | `bb8796bff67cf6e1c7f218e21de6eaec0841871e` | `0c9d0c45eea723d38ef28ee13135ff61c037387f41cacc476ccac3485d6c138a` |
| `opentelemetry/proto/common/v1/common.proto` | `ac022ea9db505eefb480699573e7263491e774ad` | `4c8c143ac8c190544a3d31dcd5719d6fbc943b89037faa1cef6015c76cbdefc1` |
| `opentelemetry/proto/resource/v1/resource.proto` | `bb8796bff67cf6e1c7f218e21de6eaec0841871e` | `34fe1c26b8959f09d97656348ae03b105d15a5f07ada0f8f1614ef5dff7d1569` |

`buf.gen.yaml` overrides each file's `go_package`, so the copies stay verbatim and Go lands in `internal/generated/otlp/`. Only `internal/gatewaylog` imports it, which depguard's `otlp-in-gatewaylog-only` enforces. `buf.yaml` has no lint rules, because the files aren't ours to fix.

Nothing may also link `go.opentelemetry.io/proto/otlp`, OpenTelemetry's own generated Go. Both register the same file names, and Go's protobuf runtime panics at start-up on a conflict. A dependency that brings it in, such as an OTLP exporter, means removing these copies and using that module.
