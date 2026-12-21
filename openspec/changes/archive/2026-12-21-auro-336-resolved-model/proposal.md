Tier: T2

# AURO-336: GW-2, record the resolved model id on every gateway response

Plane: AURO-336, "GW-2 · Record the resolved model id on every gateway response". Author: Kasun (`kasun`). Plan reviewer, who also writes the locked tests (ADR-008): Piyal. The plan is due Fri 18 Dec, with tests locked by Mon 4 Jan and the build in Sprint 3.

## Why

Auro records which registry model a gateway call asked for, and the one it was routed to, but never which model the provider actually served. A provider can change what sits behind a name, and nothing in Auro would show it. Sabesan's quality gate (AURO-332, QG-4a) needs that id: when the model served for an agent's model key changes, the benchmark runs again, and a failed run puts the agent back to "needs review".

Who has it: AURO-332's trigger, and an auditor asking which model answered a call. It's needed now because AURO-332's `model_changed` trigger (its task 4.1) waits for this plan to say where the id lives.

The decision row can't hold it. The Authorizer writes a gateway decision before the call goes on, and the log is append-only, so a value that's only known after the response needs a row of its own (`docs/data-model.md`, "Usage").

Tier T2: the Authorizer's allow answer to the gateway gains a field, the gateway's config is on the request path, and it adds a table.

## What Changes

- **The allow names its decision.** On an allow, the Authorizer's answer to the gateway carries the decision's id beside `route`. Denies and pending answers already name it in their 403 body.
- **The gateway reports each allowed call after its response.** Both agentgateway config files gain an OTLP log export to the Authorizer. It sends one record per model call that has a decision id, with only three values:
  - the decision id;
  - the model id the gateway asked the provider for;
  - the model id the provider's response names as the one that served it.

  agentgateway reads the served model from each provider's response, streamed ones included, so provider differences stay in the gateway (ADR-009, ADR-018).
- **The Authorizer takes the reports.** Its gRPC port also serves OTLP's `LogsService`. It keeps a record only when it names a gateway decision the Authorizer allowed in the last day, at most one per decision, and stores only the ids. A report that's lost or can't be delivered never fails the call.
- **A new append-only table, `decisions.model_response`.** It holds one row per reported call: the decision, the registry model the call was sent to, the requested model id and the resolved model id. The resolved id is null when the response didn't name one.
- **A read for the quality gate.** `internal/decisionlog` gains the resolved model id of each registry model key's latest decision, ignoring rows with none. AURO-332's trigger calls it.
- **OTLP's protos are copied into `third_party/`,** byte for byte at one release, as agentgateway's `ext_mcp.proto` is. So no new Go module is added.

## Non-goals

- **The trigger and the rerun.** QG-4a is AURO-332's.
- **Copilot Studio agents' models.** That's the hook's and the inventory's work.
- **Tokens and cost.** The same report could carry token counts later, but this change records model ids only.
- **The MCP route.** A tool call has no model.
- **A console change.** No screen shows the resolved model yet. The decision's detail could show it later, under its own ticket.
- **Changing the decision row.** `decisions.decision` keeps its columns, and its `usage` stays null on gateway rows.
- **Retention.** The new table grows by one row per allowed model call, as the log does. Archiving it waits for the log's own archive (V-001).

## Capabilities

### New Capabilities

- `resolved-models`: which model a provider says served each model call the gateway let through, how Auro records it as metadata only, and how the newest one per model key is read.

### Modified Capabilities

None. The gateway's logs keep `model-gateway`'s rule that no prompt, reply or credential is written. `resolved-models` adds the same check for the reports and the Authorizer.

## Impact

- **Request path:**
  - `internal/extauthz/answer.go`: the allow's dynamic metadata gains `decision_id`.
  - `config/agentgateway/config.yaml` and `config.local.yaml`: `frontendPolicies.logging.otlp`, the same in both files.
  - The `auro-agentgateway` image bakes in `config.yaml`, so the next deploy rebuilds it.
- **Authorizer:**
  - a new `internal/gatewaylog`, which serves `LogsService` and is the only package that imports the OTLP protos;
  - `cmd/authorizer/main.go` registers it on the existing server and port.
- **Data:**
  - one migration adding `decisions.model_response`, with its triggers and indexes;
  - `internal/decisionlog/queries.sql` gains two queries;
  - `internal/decisionlog` gains the writer and the reader;
  - grants come from the schema's existing default privileges: `auro_authorizer` can insert and select, and `auro_registry` can select.
- **Contracts:**
  - `third_party/opentelemetry-proto/`: four `.proto` files copied verbatim, a README and a `buf.gen.yaml`, generated into `internal/generated/otlp/`;
  - `.golangci.yml`: depguard keeps those packages to `internal/gatewaylog`.
  - No TypeSpec and no `proto/` change. The API and the console don't change.
- **Docs:**
  - `docs/data-model.md`: the new table, "Who writes what", and the "Usage" note;
  - `cmd/authorizer/README.md`: the new service on its port;
  - ADR-018 and ADR-021: a consequences line each, and no new ADR.
- **No new** endpoint, port, flag, environment variable, compose service or Go module.
- **Plans in flight:** AURO-332, which reads the new table, and AURO-77, which changes `cmd/authorizer/main.go` and `internal/decisionlog`. See design.md, "Clashes".
