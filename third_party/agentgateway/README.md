# agentgateway's ExtMCP contract

`ext_mcp.proto` is agentgateway's `crates/protos/proto/ext_mcp.proto`, copied byte for byte. Never edit it. To move to a new release, copy the file at that tag, update the table and run `make generate` (AURO-25).

| Field | Value |
|---|---|
| Source | <https://github.com/agentgateway/agentgateway/blob/v1.7.0/crates/protos/proto/ext_mcp.proto> |
| Release | `v1.7.0` |
| Last commit to the file | `1e0c75efc930187fb6048ac5c05fe7b62b787352` |
| sha256 | `4ba750cca44e9ba68de2ad04e6d507b67f44b1728f09840b78d9e32f3f563584` |

`buf.gen.yaml` overrides the file's `go_package`, so the copy stays verbatim and Go lands in `internal/generated/extmcppb`. Only `internal/extmcp` imports it (ADR-009). `buf.yaml` has no lint rules, because the file isn't ours to fix.
