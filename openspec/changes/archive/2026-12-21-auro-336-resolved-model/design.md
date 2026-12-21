# Design: AURO-336 GW-2, record the resolved model id on every gateway response

## Context

- **A gateway decision is written before the call goes on.** `extauthz.Check` asks `Decide`, which writes the gateway's row synchronously through `decisionlog.Writer.Append` (`internal/authorizer/authorizer.go`). Only the hook's rows are queued. The answer then lets the call through. So when the response comes back, the decision row already exists, and nothing can add to it: `decisions.decision` is append-only, with a trigger that refuses `UPDATE` (ADR-021). That's why `usage` is null on gateway rows (`docs/data-model.md`, "Usage").
- **What's recorded today:**
  - the registry key the caller asked for, as `resource_id`;
  - the key a route rule moved it to, as `routed_to_id`.

  The provider's model id that the gateway asks for, such as `gpt-4o-2024-11-20`, is only in the gateway's config, under the target's `params.model`. The model the provider says served the call isn't recorded anywhere in Auro.
- **The Authorizer never sees a response.** extAuthz is request-only. On an allow it returns `DynamicMetadata` with one field, `route` (`internal/extauthz/answer.go`). The gateway reads it as `extauthz.route` to pick the target.
- **agentgateway v1.7.0 knows the served model** (ADR-018):
  - Its CEL has `llm.requestModel` and `llm.responseModel`, "the model that actually served the LLM response". They're read once the response is parsed, streamed ones included, in logging, tracing and metrics.
  - Its default access log already carries `gen_ai.request.model` and `gen_ai.response.model`.
  - `frontendPolicies.logging` takes an `otlp` sink of its own, with a `filter`, `fields.add` and `fields.remove`, and `protocol` `grpc`. Its target is a service, a host or a backend.
  - The `extauthz` variable, the dynamic metadata above, can be read there.
- **The Authorizer's gRPC server** serves `auro.authorizer.v1`, ext_authz, ExtMCP and health on one port, 9090, which is never published (`cmd/authorizer/main.go`). Its interceptor logs each RPC's method, status and duration, and nothing it carried.
- **The decisions schema's default privileges** give `auro_authorizer` `SELECT, INSERT`, and `auro_registry` `SELECT`, on every new table (`internal/db/migrations/20261103143201_grants.sql`). So a new table there needs no grant of its own.
- **AURO-332's trigger** reads "the newest resolved id per model key that GW-2 records". It compares that with the last finished run's `resolved_model` for each agent on that key, and it's a unit test until this lands (AURO-332's design.md, decision 6).

## Interfaces

### The allow's metadata: `internal/extauthz/answer.go`

ext_authz's `DynamicMetadata` is a `google.protobuf.Struct`, so the contract is its fields:

```diff
 # CheckResponse.dynamic_metadata on an allow
 {
   "route": "model-y",
+  "decision_id": "0193b4f2-6c1e-7a3d-9f00-5eed00000042"
 }
```

`allowed(route)` becomes `allowed(route, d.ID)`. Denies and pending answers are unchanged, and already carry `decision_id` in their 403 body. The gateway puts the metadata in its CEL context only, so it never reaches a provider or the caller.

### The gateway's report: `config/agentgateway/config.yaml` and `config.local.yaml`

The same block in both files, so `model-gateway`'s "the two files agree" still holds:

```diff
   logging:
     remove: [jwt.sub, jwt.oid]
     add:
       auro.issuer: jwt.iss
       auro.subject: 'jwt["${AGENTGATEWAY_AGENT_CLAIM}"]'
+    # Each model call the Authorizer allowed is also reported to it, once the
+    # response has been read: the decision, the model the gateway asked the
+    # provider for, and the model the provider says served it (AURO-336).
+    # Metadata only, never content (ADR-022). The export is batched, and the
+    # call never waits for it.
+    otlp:
+      host: authorizer:9090
+      protocol: grpc
+      filter: has(extauthz.decision_id)
+      fields:
+        remove: [jwt.sub, jwt.oid]
+        add:
+          auro.decision_id: extauthz.decision_id
+          auro.requested_model: llm.requestModel
+          auro.resolved_model: llm.responseModel
```

The keys follow v1.7.0's schema. Task 0.1 ran this block on the pinned image, with `auro.route: extauthz.route` in place of `auro.decision_id`, which the Authorizer doesn't send yet (decision 2). A call on the MCP listener has no `extauthz` metadata, so the filter leaves it out, and so does a call the Authorizer refused.

Because the sink sets its own `fields`, the parent's `auro.issuer` and `auro.subject` aren't exported. The record still carries agentgateway's default access-log attributes: the gateway, listener and route names, the addresses, path, method and status, the trace and span ids, the duration, token counts and `gen_ai.*`. All of that is request metadata, never a prompt or a reply, and the Authorizer reads none of it.

### The Authorizer's service: OTLP's `LogsService`

The contract is OpenTelemetry's own, copied verbatim into `third_party/opentelemetry-proto/` (decision 4). Its parts that matter here are these:

```proto
// opentelemetry/proto/collector/logs/v1/logs_service.proto
service LogsService {
  rpc Export(ExportLogsServiceRequest) returns (ExportLogsServiceResponse) {}
}

message ExportLogsServiceResponse {
  ExportLogsPartialSuccess partial_success = 1;
}

message ExportLogsPartialSuccess {
  int64 rejected_log_records = 1;
  string error_message = 2;
}
```

`internal/gatewaylog` reads each `LogRecord` for three string attributes, and ignores every other attribute, the body and the resource:

| Attribute | Holds | Required |
|---|---|---|
| `auro.decision_id` | the allow's decision id, a UUID | yes |
| `auro.requested_model` | the target's `params.model`, the id the gateway sent to the provider, never the registry key | no, missing or empty is null |
| `auro.resolved_model` | the model id the provider's response names | no, missing or empty is null |

Task 0.1 found the three as attributes of each `LogRecord`. The body is empty. The record's `Timestamp` is unset, and only `ObservedTimestamp` holds a time, which is one more reason the read orders by the decision's time (decision 6). A CEL value that doesn't exist leaves its attribute out, so a response that names no model sends no `auro.resolved_model` at all.

Export's rules:
- **Refuse the record** when the decision id is missing or isn't a UUID, or when either model id is over 256 characters.
- **Write each other record** through `decisionlog`, in one transaction for the export. A record whose decision doesn't qualify writes nothing.
- **Answer:** `rejected_log_records` is every record not written, and `error_message` is empty. The message never names a value.
- **When the write fails,** answer `UNAVAILABLE` with nothing written. agentgateway doesn't retry a failed export (task 0.1), so those reports are lost (decision 7). A client that does resend gets each record written once.
- **When something is rejected,** log `gatewaylog.rejected` at warn, with three counts: received, refused and unmatched. Nothing else is logged.

### The table: `internal/db/migrations/<timestamp>_decisions_model_response.sql`

```sql
-- +goose Up
-- What a provider's response said about the model behind an allowed gateway
-- call (AURO-336). The gateway reports it after the response, so it can't go
-- on the decision's own row, which is written before the call goes on and is
-- never updated. One row per decision, ids only (ADR-022). The schema's
-- default privileges give auro_authorizer insert and select, and auro_registry
-- select.
CREATE TABLE decisions.model_response (
  decision_id     uuid PRIMARY KEY,
  decision_at     timestamptz NOT NULL,                        -- the decision's at: half its key, and the read's order
  model_id        uuid NOT NULL REFERENCES registry.resource,  -- the model the call was sent to
  requested_model text CHECK (length(requested_model) <= 256),
  resolved_model  text CHECK (length(resolved_model) <= 256),  -- null when the response named none
  at              timestamptz NOT NULL DEFAULT now()           -- when the report arrived
);

-- Each model key's latest decision with a resolved model reads one index
-- entry per key, in the read's own order (decision 6).
CREATE INDEX model_response_latest
  ON decisions.model_response (model_id, decision_at DESC, decision_id DESC)
  WHERE resolved_model IS NOT NULL;

-- +goose StatementBegin
CREATE FUNCTION decisions.refuse_model_response_rewrite() RETURNS trigger
  LANGUAGE plpgsql AS $$
BEGIN
  RAISE EXCEPTION 'decisions.model_response is append-only: % refused', TG_OP
    USING ERRCODE = 'restrict_violation';
END
$$;
-- +goose StatementEnd
CREATE TRIGGER refuse_rewrite BEFORE UPDATE OR DELETE ON decisions.model_response
  FOR EACH ROW EXECUTE FUNCTION decisions.refuse_model_response_rewrite();
CREATE TRIGGER refuse_truncate BEFORE TRUNCATE ON decisions.model_response
  FOR EACH STATEMENT EXECUTE FUNCTION decisions.refuse_model_response_rewrite();

-- +goose Down
DROP TABLE decisions.model_response;
DROP FUNCTION decisions.refuse_model_response_rewrite();
```

There's no foreign key to `decisions.decision`. AURO-67's locked "no foreign key targets the log" refuses one, and a foreign key would also stop a month from being dropped, which is how the log is archived. The insert checks the decision instead (below). `decisions.refuse_rewrite()` names `decisions.decision` in its message, so the table gets its own function.

### The queries: `internal/decisionlog/queries.sql`

```sql
-- name: InsertModelResponse :execrows
-- One row, only for a decision the gateway's entry point allowed in the last
-- day. Its model is the one the call was sent to: the routed one when a rule
-- moved it, otherwise the one asked for. A second report for the same
-- decision adds nothing.
INSERT INTO decisions.model_response (decision_id, decision_at, model_id, requested_model, resolved_model)
SELECT d.id, d.at, coalesce(d.routed_to_id, d.resource_id),
       sqlc.narg('requested_model'), sqlc.narg('resolved_model')
FROM decisions.decision d
WHERE d.id = @decision_id
  AND d.at > now() - interval '1 day'
  AND d.entry_point = 'gateway' AND d.result = 'allow'
  AND coalesce(d.routed_to_id, d.resource_id) IS NOT NULL
ON CONFLICT (decision_id) DO NOTHING;

-- name: LatestResolvedModels :many
-- Each model's row from its latest decision that names a resolved model,
-- latest by when the call was decided, never by when its report arrived
-- (decision 6). Models with none are left out.
SELECT m.key AS model_key, r.resolved_model, r.requested_model, r.decision_id, r.decision_at
FROM registry.resource m
CROSS JOIN LATERAL (
  SELECT resolved_model, requested_model, decision_id, decision_at
  FROM decisions.model_response
  WHERE model_id = m.id AND resolved_model IS NOT NULL
  ORDER BY decision_at DESC, decision_id DESC
  LIMIT 1
) r
WHERE m.type = 'model'
ORDER BY m.key;
```

### The Go surface: `internal/decisionlog`

AURO-332's runner is in the registry, which reads the decisions schema, so the read is an exported function of the area that owns the table (`internal/CLAUDE.md`):

```go
// ModelResponse is what the gateway reported about one allowed call. Either
// model is "" when the report didn't name it.
type ModelResponse struct {
	DecisionID uuid.UUID
	Requested  string // the model id the gateway asked the provider for
	Resolved   string // the model id the provider's response names
}

// AppendModelResponses writes, in one transaction, each response whose decision
// the gateway's entry point allowed in the last day, once per decision. It
// returns how many rows it wrote.
func (w *Writer) AppendModelResponses(ctx context.Context, rs []ModelResponse) (int, error)

// LatestModel is the resolved model id reported for one model key's latest
// decision that has one.
type LatestModel struct {
	ModelKey   string // a registry key, such as model-x
	Resolved   string
	Requested  string
	DecisionID uuid.UUID
	DecidedAt  time.Time // when the call was decided, not when its report arrived
}

// LatestResolved gives, for each model key that has one, the resolved model of
// its latest decision, ordered by key.
func (r *Reader) LatestResolved(ctx context.Context) ([]LatestModel, error)
```

`Resolved` is the existing name for the ids a decision row names, so the new type is `ModelResponse`.

## Decisions

### 1. The gateway reports, and the Authorizer records

Only the gateway reads the response, and it already parses the served model out of each provider's reply. So the gateway sends it on, and the Authorizer, the decision log's one writer, stores it. These were considered and rejected:

- **A response header for the caller to read.** A header can't carry a streamed response's model, and the caller isn't Auro.
- **ext_proc on every response.** The Authorizer would parse each provider's stream, and every response would wait on it, adding latency to every call.
- **agentgateway's own database sink.** The gateway would hold a database login and write a table of its own shape, beside the log's one writer.
- **Reading the gateway's stdout log.** That would need a log shipper Auro doesn't run, on every deployment.
- **The caller reports it.** A caller can say anything, and most callers aren't Auro's.

There's no new ADR. ADR-018 gains a consequence: the gateway reports each allowed call's served model to the Authorizer over OTLP, after the response. ADR-021 gains another: a second append-only table in `decisions`. Both are task 3.6, as Thahsan decided in the plan review.

### 2. The decision id travels in the allow's metadata

The report has to name the decision it belongs to. The gateway already reads the allow's metadata as `extauthz`, so a second field there costs nothing on the request path, and no header is involved. The record's other values come from the gateway's own parsing. The model key isn't taken from the report at all: the Authorizer reads it from the decision row, so a wrong report can't put a row under another model.

**Task 0.1's answers, 17 Dec.** These come from a laptop running the pinned v1.7.0 image with the block above, `auro.route` in place of the decision id, and `make up OBSERVE=1`'s collector printing each record as it arrived:

- **Where the fields land:** they're attributes of the `LogRecord`, beside the defaults (Interfaces). The body is empty.
- **`llm.requestModel`** is the target's `params.model`, not the registry key. It was `qwen2.5:0.5b`, the laptop's Ollama model, for a call to `model-x`, and `claude-sonnet-5-5` for `model-c`. It matches `gen_ai.request.model`.
- **`llm.responseModel`** matches `gen_ai.response.model`. On Ollama it was `qwen2.5:0.5b` for both the plain and the streamed call. On a first run with a key Anthropic no longer took, both calls got a 401. Their records had no `auro.resolved_model` at all, and still had their route and requested model. So a call that fails upstream gets a row with a null (decision 6).
- **Anthropic's served model** was `claude-sonnet-5-5`, the id it was asked for, on both the plain and the streamed call.
- **The stdout access log** still printed a line for each of the five calls.
- **A denied call sends no record.** There were four records for five calls. The denied call was an unknown model, `model-z`, refused with 403. The local realm has no second client the gateway accepts, so an unknown agent's token gets a 401 before the Authorizer is asked.
- **A receiver that's down doesn't hold up the call.** With the collector stopped, the call returned 200 in 0.70 s, as before. The gateway logged `BatchLogProcessor.ExportError`, "upstream call timeout", about 10 s later.
- **The exporter doesn't retry.** Once the collector was back, that record never arrived.
- **The delay:** each record reached the collector 0.2 to 0.75 s after its response ended. Exports went out about once a second, and two calls that ended close together came in one export. The end-to-end scenarios' 10 seconds is well above that.

### 3. A table of its own, beside the log

- **A column on `decisions.decision` doesn't work.** The row is written before the response and never updated.
- **A second decision row per call doesn't work either.** It would double every count the console shows, and a decision row means a decision.

So the response gets `decisions.model_response`, one row per decision, append-only like the log, in the schema whose writer is the Authorizer. There's no foreign key to the log, which AURO-67's locked "no foreign key targets the log" refuses and the archive can't take (Interfaces), so the insert checks the decision instead.

### 4. OTLP's protos copied into `third_party/`, not a new Go module

The Authorizer needs `LogsService`'s generated Go. Adding `go.opentelemetry.io/proto/otlp` would add a module and its dependencies, and a new dependency is a stop-and-amend item. The repo already copies agentgateway's `ext_mcp.proto` byte for byte and generates it with the same plugins, so this change does the same:

- the four files `logs_service.proto` needs: `collector/logs/v1/logs_service.proto`, `logs/v1/logs.proto`, `common/v1/common.proto` and `resource/v1/resource.proto`;
- one release tag, recorded in a README with each file's sha256;
- `buf.gen.yaml` overrides each `go_package` into `internal/generated/otlp/`;
- depguard keeps those packages to `internal/gatewaylog`.

The copies count toward the sub PR's size, so they get a group of their own (tasks.md, group 2).

### 5. What's kept, and what's refused

- **Kept:** three ids, a time and the model key from the decision row. No attribute value is ever logged.
- **A record must name a gateway decision allowed in the last day.** A record naming anything else is refused and counted:
  - a random id;
  - a denied decision;
  - a decision on another entry point;
  - one older than a day.

  The day also keeps the lookup to the newest partitions.
- **The first report for a decision wins.** A retry of the same export writes nothing new.
- **A model id over 256 characters refuses the record.** No provider's id comes near that.

### 6. The read gives each key's latest decision, and skips nulls

- **Latest by decision, not by report.** A row's `at` is when its report arrived, and that's out of step with the calls:
  - a report leaves only when its response ends, so a long streamed call that started before a provider's change can land after a short call that started after it;
  - one export is one transaction, so every row in it has the same `at`;
  - an export retried after `UNAVAILABLE` lands after newer ones.

  Ordered by `at`, AURO-332 could take the older model for the newest and send an approved agent back to review for a change it has already seen. So the read orders by `decision_at`, then `decision_id`, and its index matches. Decision ids are UUIDv7, so they break a tie in time order. `at` stays, for the hour's check (Observability).
- **No resolved model is a row with a null.** When the response names no model, or the call failed upstream, the row still records the call, with `resolved_model` null. The share of nulls per key shows a provider that doesn't say. The read for the quality gate ignores those rows, so a missing id never looks like a change.

### 7. The report is off the call's path

agentgateway exports its log after the response, batched, so a slow or stopped Authorizer delays reports, not calls. Task 0.1 saw this: with the receiver stopped, the call took its usual time, and the export failed about 10 s later. The locked "the Authorizer can't take reports" pins it. agentgateway doesn't retry a failed export, so that report is lost. The quality gate then sees a change at the next reported call.

### 8. Stacked sub PRs, foundations first

| Group | Holds | About |
|---|---|---|
| 1 | The table, its queries and the Go reads and writes | 320 lines |
| 2 | OTLP's copied protos, their README and generate config, and the depguard rule | 470 lines, mostly verbatim |
| 3 | The allow's decision id, `internal/gatewaylog`, its wiring, both config files and the docs | 420 lines |

Generated code and `go.sum` don't count. The final PR goes into `develop` after group 3.

## Data changes

- **Migration:** one new table, with its function, triggers and partial index (Interfaces). It doesn't touch `decisions.decision`.
- **Backfill:** none. Calls made before the deploy have no report, so their rows don't exist, and the read finds a key's first resolved model at its first call after the deploy.
- **Rollback:**
  - revert the change and redeploy, and reports stop;
  - the table stays, and its rows are harmless;
  - `goose down` drops it, by hand, only if the change is abandoned.

## Test strategy

- **The laptop check, task 0.1,** before the plan merges, so the specs are settled before the tests.
- **Locked, written by Piyal with `/tests-from-plan`:**
  - parsed config files: "the config";
  - the end-to-end stack: "a plain call", "a streamed call", "a moved call", "a call to Model C", "the provider names no model", "a denied call" and "nothing sensitive in the Authorizer's log or the rows";
  - the pinned gateway image with its OTLP target swapped: "the Authorizer can't take reports", with a target that refuses connections, and "nothing sensitive in what the gateway sends", with a receiver that records each export;
  - the Authorizer's gRPC port directly: "a report naming no decision", "a report naming a denied decision", "a report sent twice" and "a model id too long";
  - Postgres from migrations: "a rewrite", "the registry's role" and "the newest per key".
- **Earlier locked tests:**
  - AURO-67's column contract, `wantContractColumns` in `tests/acceptance/auro-67-data-model/`, compares every column in the eight schemas with a fixed list. So `decisions.model_response`'s six columns make it fail. It has been behind `develop` since AURO-193's `update_sent_at`. It isn't edited: CI runs only the final PR's own suite, because a later change may rightly alter what an earlier one locked (ADR-008).
  - AURO-67's "no foreign key targets the log" still holds, because the new table has none (decision 3).
  - None checks the allow's metadata, and both config files change alike, so AURO-7's "the two files agree" and AURO-8's and AURO-210's route scenarios hold as they are.
  - AURO-8's caller-check gateway (`callerCheckConfig` in `tests/acceptance/auro-8-gateway-jwt/gateway_test.go`) copies the shipped file's whole `frontendPolicies.logging`, so it carries the new sink. These scenarios run it: "no token", "a bad token", "a valid token", "no client in the token", "what the log holds" and "a real token through the gateway". The gateway has no `extAuthz`, and no `authorizer` on its network, so the filter means it never exports. But task 0.1 stopped the receiver only after the gateway had started, so it didn't show whether agentgateway starts with an OTLP host it can't resolve. The laptop's tracing sink suggests it does: without `OBSERVE=1`, it targets an `otel-collector` that doesn't exist, and calls still go through. Task 4.1 runs AURO-8's suite to know. AURO-8's "the logging block" needs only its `remove` and `add` entries, which stay.
- **Unit tests in `make check`:**
  - `internal/extauthz`: the allow's two fields, updated from one;
  - `internal/gatewaylog`: Export's rules, as a table of records;
  - `internal/decisionlog`: the store, with testcontainers, as `auro_authorizer` and `auro_registry` through `dbtest.PoolAs`;
  - `internal/db`'s upgrade test.
- **Walkthrough, by a person:** on UAT, after a deploy that carries the change, a call to `model-y` and to `model-c`. Their resolved ids go on AURO-336, and Model Y's shows what Azure names its deployment's model.

## Non-functional requirements

- **Performance:**
  - The allow carries one more string, and the request path gets no new step.
  - The report leaves after the response, batched (decision 7).
  - The Authorizer takes one more RPC per batch, and does one insert per call that reads one decision by id within the last day's partitions.
  - The quality gate's read takes one index probe per model.
- **Security:**
  - `LogsService` is on the Authorizer's port, which is never published, so it has the same reach as ext_authz.
  - A forged report has to name a real allowed decision from the last day, whose id only the gateway and the log hold. At worst it sets that one decision's model ids, and only if it arrives before the gateway's.
  - The model key comes from the decision row, not the report.
- **Privacy:**
  - The rows hold ids only, and model ids name products, not people (ADR-022).
  - The export carries the three ids and agentgateway's default access-log attributes, which are request metadata and never a prompt or a reply (task 0.1). The Authorizer reads only the three, and logs counts only.
  - Canaries check both ends. "Nothing sensitive in what the gateway sends" reads every export whole, so a default field that carried a prompt would be caught even though the Authorizer drops it. "Nothing sensitive in the Authorizer's log or the rows" reads what's kept.
- **Accessibility:** N/A, because no screen changes.

## Rollout and rollback

1. The locked tests pass, then the final PR merges into `develop`.
2. **DAE.** Deploy from `develop` with the Deploy workflow, by whoever Thahsan names. The migration runs, then the Authorizer and the gateway start on their new images, as after every release. Make a model call. Thahsan, or whoever has DAE's Postgres terminal, checks that the count of `decisions.model_response` rows in the last hour matches the gateway's allowed calls.
3. **UAT.** Wait for the next release branch that carries the change, then deploy as the release runbook says. Walk "a call on UAT", and record both ids on AURO-336.
4. **Tell Sabesan the change has landed,** so AURO-332's `model_changed` trigger becomes a locked test by amendment, as its plan says.

If the gateway starts before the Authorizer is up, its first exports fail and are dropped, and the calls are unaffected. The usual gateway restart once the Authorizer is healthy, after every release, covers it.

**Rollback:**
- **Stop the reports:** revert the config block and redeploy. Calls are as before, and the rows written stay.
- **The whole change:** revert it on `develop`, then deploy. The table stays (Data changes).

## Observability

- **The Authorizer's own lines:**
  - an `authorizer.rpc` line for each export, with method `/opentelemetry.proto.collector.logs.v1.LogsService/Export` and its status;
  - `gatewaylog.rejected` with its counts when something is refused.
- **The rows themselves:**
  - reports per hour against allowed gateway calls per hour, which should be about equal;
  - the share of null `resolved_model` per model key.
- **Within an hour,** allowed calls with no rows behind them means the reports aren't arriving. A key whose `resolved_model` is always null means a provider that doesn't say. Both show from one query, which `docs/data-model.md` gives.

## Risks

- **[A streamed response's model is empty for a provider]** → Task 0.1 found it on Ollama's and Anthropic's streamed calls. The UAT walk checks Azure. An empty one is a row with a null, which the quality gate ignores, so that provider's change would go unseen. Stop and amend if every streamed call is empty.
- **[A lost report]** → For example, the Authorizer is restarting while the gateway exports. agentgateway doesn't retry (task 0.1), so the quality gate sees a change one reported call later.
- **[Some providers name what they were asked for]** → Anthropic's response names the requested id, as task 0.1 saw, and Claude ids name one fixed version. So for Claude the resolved id never differs from the requested one. That limits what the trigger can see. It doesn't break anything.
- **[A forged report on the compose network]** → It has to name a real allowed decision from the last day (NFRs, Security).
- **[Table growth]** → One row per allowed call, unpartitioned. It's small next to the log's own row, and archiving waits for V-001 (proposal, Non-goals).
- **[AURO-332 reads a different shape]** → Task 0.2 tells Sabesan before his task 4.1 starts.
- **[agentgateway changes the OTLP sink's keys in a later release]** → The gateway is pinned. A bump runs "the config" and the end-to-end scenarios again.

## Clashes

- **AURO-332 (Sabesan, `Quality-Gate-Plan`)** is the consumer. Its design reads "the newest resolved id per model key that GW-2 records", which is `decisionlog.Reader.LatestResolved`. Its `quality.run.resolved_model` is compared with that value. Task 0.2 answers its task 0.4. Its own migrations will sort after or before this one by timestamp, and `make migration-renumber` settles that. No file overlaps. It changes `internal/policy/resolve.go`, which this change doesn't touch.
- **AURO-77 (Thahsan, `CopilotStudioHook`)** changes `cmd/authorizer/main.go`, `internal/decisionlog/queue.go` and `decisionlog_test.go`. This change adds one `Register` line to `serve` and new files in `internal/decisionlog`. The conflicts are textual, and whoever lands second keeps both sides.
- **AURO-212 (Piyal)** edits the Coolify files. This change needs no compose change.
- **AURO-309 (Sabesan, `Argument-Facts`)** has `cmd/authorizer/main.go` read `ARGUMENTS_KEY` and pass it to `serve`, and edits `cmd/authorizer/README.md`. This change adds one `Register` line to `serve` and names the service in the README. The conflicts are textual, as with AURO-77. AURO-149's plan, #387, which did the same, was closed on 15 Dec, and AURO-309 carries the key on its own.
- **AURO-7 and AURO-64** are archived. Their branches are stale, so they aren't clashes.

## Stop and amend, specific to this plan

- Task 0.1 finds that `logging.otlp` can't send to the Authorizer, that a call waits on its report, or that every streamed call's resolved model is empty.
- The gateway can't read `extauthz.decision_id`, or the decision id has to travel another way, such as a header.
- Anything needs the response body, ext_proc on responses, or a change to agentgateway itself.
- A reviewer wants `go.opentelemetry.io/proto/otlp` in place of the copied protos, because that's a new dependency.
- `decisions.decision` has to change.
- A compose file, a port or an environment variable has to change.

## I'm not sure about

Kasun's, 17 Dec:

1. **Does the gateway's report carry the served model for a streamed call to Claude?** Task 0.1 checks it on a laptop with the Anthropic key. If it's empty, Claude's streamed calls get rows with no resolved model. Answered by task 0.1: it does, `claude-sonnet-5-5` (decision 2).
2. **Is a lost report acceptable?** If the Authorizer can't take a report, the quality gate sees a model change one reported call later. Answered in the plan review: yes, by Piyal and Thahsan.
3. **Is a new Go dependency for OTLP acceptable?** This plan copies four `.proto` files instead, as `ext_mcp.proto` is, so no module is added (decision 4). A reviewer may still prefer the module. Answered in the plan review: the copies are fine. Each OTLP proto carries its own licence header, so a byte-for-byte copy keeps it.
4. **Should `decisions.model_response` land on `develop` first, under its own ticket?** AURO-332 reads it, and shared schema lands first. This plan keeps it here, because AURO-332's trigger stays a unit test until GW-2 lands, and its group 4 waits for this plan anyway. Answered in the plan review: it stays in this ticket. The table is internal, read through `decisionlog.Reader`, not an API contract (Thahsan).
