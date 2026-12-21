# Authorizer

The one decision engine (ADR-004, ADR-018, ADR-029). On one port, over plain gRPC, it serves `Decide`, `auro.authorizer.v1` in [authorizer.proto](../../proto/auro/authorizer/v1/authorizer.proto), the gateway's `ext_authz` check, `envoy.service.auth.v3.Authorization`, and the MCP routes' ExtMcp, `agentgateway.dev.ext_mcp.ExtMcp`, which filters each `tools/list` through `Preview` and decides each `tools/call` through `Decide` (AURO-25, AURO-107). It also serves OTLP's `opentelemetry.proto.collector.logs.v1.LogsService`, which takes the gateway's report of each allowed model call after its response, and keeps the model ids it names in `decisions.model_response` (AURO-336). It writes each decision to the log before it answers. It decides with D-002's rules, which it builds from the registry when it starts and every 5 minutes after, and every 5 seconds while it holds none. Until the first build, and once the rules in force are over 24 hours old, every `Decide` answers `UNAVAILABLE`, and the check blocks every call. `-cases` answers a case file with the registry's rules, and exits (see [Case files](#case-files)).

## Run

Run this from the repo root with mise active ([Getting started](../../README.md#getting-started)), with the local stack up and its database built.

```bash
make up
make db-reset
DATABASE_URL=<Postgres as auro_authorizer_login> go run ./cmd/authorizer
```

`make db-reset` creates `auro_authorizer_login`, with the password `.env` holds as `AURO_AUTHORIZER_LOGIN_PASSWORD`. Its URL is the registry's `DATABASE_URL` with that login and password.

| Check | Expect |
|---|---|
| The first log line | `"msg":"listening"`, with `"addr":"127.0.0.1:9090"` |
| Within 5 seconds | `"msg":"authorizer.rules_loaded"`, with the seed's `apply_id` |
| `go run ./cmd/authorizer -healthcheck` | Exit code 0 |
| `go run ./cmd/authorizer -readycheck` | Exit code 0 once the rules are loaded. Before that, exit code 1, and `health service "auro.authorizer.v1.AuthorizerService" is NOT_SERVING` |
| Ctrl-C | One `authorizer.latency` line for each entry point, then exit code 0 |

## Configuration

| Env | Holds |
|---|---|
| `DATABASE_URL` | Postgres as a login that holds `auro_authorizer`. The binary stops at start-up, naming it, if it's missing |
| `ADDR` | Where gRPC listens. The default is `127.0.0.1:9090`, and the image sets `:9090`. The port is never published |

`-version`, `-healthcheck` and `-readycheck` need no `DATABASE_URL`.

| Flag | Does |
|---|---|
| `-version` | Prints the version and exits |
| `-healthcheck` | Exits 0 when the server at `ADDR` answers its health check |
| `-readycheck` | Exits 0 only when that server is `SERVING` for `auro.authorizer.v1.AuthorizerService`, below |

## Health

The server answers `grpc.health.v1.Health/Check` for two names. The image has no shell, so a container's healthcheck runs the binary with one of the two flags.

| Name | `SERVING` when |
|---|---|
| `""` | The process is serving |
| `auro.authorizer.v1.AuthorizerService` | It also holds rules built in the last 15 minutes, and no hook record has waited over 60 seconds to be written |

## Logs

JSON lines on stdout, with no subject, ref, finding or token in any of them (ADR-022).

| Event | When |
|---|---|
| `authorizer.decided`, `authorizer.refused`, `authorizer.unavailable` | One for each request, by how it ended. The gateway's check logs `authorizer.refused` itself for a call missing an identity value, which `Decide` never sees |
| `extmcp.refused` | ExtMcp's, for a list or call it can't read or that misses an identity value: the method and the keys, never a value (AURO-25) |
| `gatewaylog.rejected` | An export of the gateway's reports kept fewer records than it held: how many it `received`, `refused` and found `unmatched`, never a value (AURO-336) |
| `authorizer.unknown_label` | Beside `authorizer.decided`, when a label has no mapping: each of the request's labels as vendor, account and id |
| `authorizer.approval_ambiguous` | A gate held a gateway call with no token, and two or more approved approvals fitted it: the decision id and `fits` |
| `authorizer.approval_reused` | A gate held a gateway call again before anyone answered, and it reused the approval still waiting: the decision id and the approval id |
| `authorizer.approval_raced` | A retry lost the race for its token to another retry: the decision id, the approval id, and whether the retry `named` it |
| `authorizer.rpc` | One for each gRPC call: its method, status and duration |
| `authorizer.latency` | Each entry point's count, p50, p95 and maximum, every minute it decided anything and at shutdown |
| `authorizer.rules_loaded` | Each good build: its apply id, how long it took, how many warnings it had, its active policies and shared rules, and `previous_cached_sets`, how many scope combinations the rules it replaced had built sets for |
| `authorizer.policy_loaded` | Beside `authorizer.rules_loaded`, one for each active policy: its key, version, rule count and scope. A person in a scope reads `principal=person`, never their key |
| `authorizer.rules_warning` | Beside `authorizer.rules_loaded`, one for each of the build's warnings |
| `authorizer.rules_failed` | A build that failed, naming the rule or registry row. The last good rules keep deciding. A registry with nothing applied isn't a failure: it has no rules, even after some have loaded, so every `Decide` answers `UNAVAILABLE` and `-readycheck` fails until an apply is there |

`authorizer.decided` also names `approved`, `named` or `matched`, when a retry was evaluated as approved, and `approval_id` when the decision carries one. A token's text is never logged as such. A valid token is its approval's id, which isn't secret (ADR-032) and is logged as `approval_id`. Any other value appears nowhere. `authorizer.unavailable`'s causes include `no_gate`, a pending answer from a rule that isn't a gate, and `no_approvers`, a gate whose group has nobody left to decide.

## Approvals

The Authorizer opens an approval, and uses its token up, through `approvals.Retries` (ADR-032). The registry decides, expires and notifies.

- **A gate on the gateway** answers `pending` with an approval id. The approval and its pending row are written in one transaction. A call held again before anyone answers, for the same agent, person, action and resource, reuses the approval still waiting.
- **On the hook and Connect,** a gate answers `pending` and opens nothing, because neither can retry.
- **A retry** is let through once, within 15 minutes of the approval, and only for the agent, person, action and resource it was opened for. It either names the approval's id in `x-auro-approval-token`, in either case, or sends no header and is the only approved approval that fits. A header that names anything else is a deny with `approval_invalid`. With no header and no single fit, the call stays `pending`: it reuses the approval still waiting, or opens a new one.

To check that retries work, this counts approvals whose 15 minutes ran out in the last hour with no retry. It should be zero:

```sql
SELECT count(*) FROM approvals.token
WHERE used_at IS NULL AND expires_at < now() AND expires_at > now() - interval '1 hour';
```

## Case files

`-cases` answers each case in a case file (ADR-026), in the shape of `api/jsonschema/PolicyCaseFile.json`, with the latest applied rules in the registry, then exits. It needs `DATABASE_URL`, as a login that holds `auro_authorizer`. With the local stack up and `make db-reset` run, `auro_authorizer_login` is that login, with the password `.env` holds as `AURO_AUTHORIZER_LOGIN_PASSWORD`. Its URL is the registry's `DATABASE_URL` with that login and password.

```bash
DATABASE_URL=<Postgres as auro_authorizer_login> go run ./cmd/authorizer -cases demo/northwind/cases.yaml
```

It reads the rules once, in one `REPEATABLE READ`, read-only transaction, and builds each call from the case's keys, with no lookup of its own. `entry_point` defaults to `gateway`, and `approved` stands for a checked approval token. It compares nothing: the caller compares each answer with the case's `expect`, `reason_code`, `rule` and `routed_to`.

| Output | Holds |
|---|---|
| stdout | One `DecideResponse` per case, in file order, one JSON object per line: protojson with proto field names, enums by name such as `"RESULT_ALLOW"`, and unset fields left out |
| stderr | Why it stopped, such as a refusal naming the rule's `@id` or the registry row, and each of the rules' warnings |
| Exit 0 | Every case was answered |
| Exit 1 | The rules were refused, and stdout is empty |
| Exit 2 | A usage, configuration, database or file error, including a registry with nothing applied |

## Test

```bash
make check-go
```

The tests here cover the health service, the two checks, the 16 MiB receive limit, that the gateway's check, ExtMcp and LogsService are served, that `Decide` with no token and `Preview` agree on each of Northwind's gateway cases, the stop on a signal, and `-cases`, with a database from `dbtest`. `Decide`'s are in `internal/authorizer`, the gRPC conversion's in `internal/authorizerrpc`, the gateway's check's in `internal/extauthz`, ExtMcp's in `internal/extmcp` and `internal/toolaccess`, the gateway's reports' in `internal/gatewaylog`, the log writer's in `internal/decisionlog`, the case file's reading and the answers' shape in `internal/policycases`, and the evaluator's in `internal/policy`. AURO-18's and AURO-19's locked acceptance tests build this binary and run it against a real database.

## Image

```bash
make image-authorizer
docker run --rm registry.typeb-lab.online/auro-authorizer:dev
```

With no `DATABASE_URL` it prints `authorizer: DATABASE_URL is not set` and exits 1.
