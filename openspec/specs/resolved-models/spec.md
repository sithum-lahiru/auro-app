# resolved-models Specification

## Purpose

For each model call the gateway lets through, Auro records which model the provider says served it, as metadata only. So a change of the model behind a registry key can be found and acted on.

## Requirements

### Requirement: Each allowed model call records the model that served it

After an allowed call on the gateway's model route ends, `decisions.model_response` SHALL hold one row for its decision. The row SHALL name the registry model the call was sent to, the model id the gateway asked the provider for, and the model id the response says served it, or null if it names none. This SHALL hold for plain and streamed responses on every provider.

#### Scenario: the config

- **WHEN** both agentgateway config files are parsed
- **THEN** each has the same `frontendPolicies.logging.otlp` block. It sends to `authorizer:9090` over gRPC, only for a call whose `extauthz` metadata holds a decision id, and adds exactly `auro.decision_id`, `auro.requested_model` and `auro.resolved_model`

#### Scenario: a plain call

- **WHEN** the end-to-end stack's gateway receives the say-hello request for `model-x` with a valid token, and the stub upstream answers with `model` `stub-model-2026-12-01`
- **THEN** the call returns HTTP 200, and within 10 seconds `decisions.model_response` holds exactly one row for the call. Its `decision_id` is the call's `decisions.decision` row's id, its `model_id` is the resource keyed `model-x`, its `requested_model` is `gpt-4o-2024-11-20`, and its `resolved_model` is `stub-model-2026-12-01`

#### Scenario: a streamed call

- **WHEN** the end-to-end stack's gateway receives the say-hello request for `model-x` with `"stream": true` and a valid token, and the stub upstream streams chunks whose `model` is `stub-model-2026-12-01`
- **THEN** the caller receives the stream to its end, and within 10 seconds the call's `decisions.model_response` row has `resolved_model` `stub-model-2026-12-01`

#### Scenario: a moved call

- **WHEN** the end-to-end stack's gateway receives a Chat Completions request for `model-x` with a valid token and `x-auro-data-classes: pii`, and the stub upstream answers with `model` `stub-model-2026-12-02`
- **THEN** within 10 seconds the call's `decisions.model_response` row has `model_id` set to the resource keyed `model-y`, `requested_model` `gpt-4o`, and `resolved_model` `stub-model-2026-12-02`

#### Scenario: a call to Model C

- **WHEN** the end-to-end stack's gateway receives the say-hello request for `model-c` with a valid token, and the stub upstream answers on `/v1/messages` with `model` `stub-claude-2026-12-01`
- **THEN** within 10 seconds the call's `decisions.model_response` row has `model_id` set to the resource keyed `model-c`, `requested_model` `claude-sonnet-5-5`, and `resolved_model` `stub-claude-2026-12-01`

#### Scenario: the provider names no model

- **WHEN** the end-to-end stack's gateway receives the say-hello request for `model-x` with a valid token, and the stub upstream answers HTTP 200 with a completion that has no `model`
- **THEN** within 10 seconds the call's `decisions.model_response` row has `resolved_model` null

#### Scenario: a denied call

- **WHEN** the end-to-end stack's gateway receives the say-hello request with a valid token whose `azp` is `unknown-agent`
- **THEN** it returns HTTP 403, and 10 seconds later `decisions.model_response` has no row for the call's decision

#### Scenario: a call on UAT (walkthrough)

- **WHEN** after a deploy that carries this change, the intake agent says hello to `model-y` and then to `model-c` on UAT, as `demo/northwind/WALKTHROUGH.md`'s Model C beat does
- **THEN** each call has a `decisions.model_response` row naming its model's key and a resolved model id. The ids are recorded on AURO-336

### Requirement: A report never holds up or fails a call

The gateway SHALL answer a model call without waiting for its report. A report that the Authorizer can't take SHALL NOT change the call's status or body.

#### Scenario: the Authorizer can't take reports

- **WHEN** the pinned gateway image runs the shipped config with the OTLP export's target swapped for an address that refuses connections, and receives the say-hello request for `model-x` with a valid token
- **THEN** the call returns HTTP 200 with the stub upstream's completion

### Requirement: Only a report of an allowed gateway call is kept

The Authorizer SHALL keep a report only when it names a decision that was allowed on the gateway entry point in the last day. It SHALL keep at most one row per decision, and only the three ids. A report with no decision id, a decision id that isn't a UUID, or a model id over 256 characters SHALL be refused. The export's answer SHALL count every record that wasn't kept as rejected.

#### Scenario: a report naming no decision

- **WHEN** a client on the compose network sends the Authorizer an OTLP logs export holding one record, whose `auro.decision_id` is a random UUID
- **THEN** the export succeeds with `rejected_log_records` 1, and `decisions.model_response` gains no row

#### Scenario: a report naming a denied decision

- **WHEN** a client sends the Authorizer an OTLP logs export holding one record, whose `auro.decision_id` is the id of a gateway decision with result `deny`
- **THEN** the export succeeds with `rejected_log_records` 1, and `decisions.model_response` gains no row

#### Scenario: a report sent twice

- **WHEN** a client sends the Authorizer two exports, each holding one record that names the same allowed gateway decision: the first with `auro.resolved_model` `stub-model-a`, and the second with `stub-model-b`
- **THEN** `decisions.model_response` holds exactly one row for that decision, with `resolved_model` `stub-model-a`, and the second export answers `rejected_log_records` 1

#### Scenario: a model id too long

- **WHEN** a client sends the Authorizer an OTLP logs export holding one record that names an allowed gateway decision, with an `auro.resolved_model` of 257 characters
- **THEN** the export succeeds with `rejected_log_records` 1, and `decisions.model_response` gains no row for that decision

### Requirement: The rows can't be rewritten

On `decisions.model_response`, the Authorizer's role SHALL have only `INSERT` and `SELECT`, and the registry's role only `SELECT`. A trigger SHALL refuse `UPDATE`, `DELETE` and `TRUNCATE` for every role, its owner included.

#### Scenario: a rewrite

- **WHEN** a row is updated, then deleted, as the owner of `decisions.model_response`, and the table is truncated
- **THEN** each statement fails with SQLSTATE `23001` (`restrict_violation`), and the row is unchanged

#### Scenario: the registry's role

- **WHEN** a login holding `auro_registry` inserts a row into `decisions.model_response`
- **THEN** the insert fails with SQLSTATE `42501` (`insufficient_privilege`)

### Requirement: The newest resolved model per model key can be read

Auro SHALL give, for each registry model key with at least one row naming a resolved model, the row of that key's latest decision among them: its resolved model id, requested model id, decision id and the decision's time. Latest SHALL mean by the decision's time, then its id, never by when the report arrived. Rows with no resolved model SHALL be ignored, and a key with none SHALL be left out. A login holding `auro_registry` SHALL be able to read it.

#### Scenario: the newest per key

- **WHEN** `model-x` has three rows, for decisions made a minute apart: the first resolved as `stub-model-a`, the second as `stub-model-b`, and the third with no resolved model. The second's report arrived before the first's. `model-y` has only a row with no resolved model, and the read runs as `auro_registry`
- **THEN** it gives exactly one entry: `model-x`, with `stub-model-b` and the second decision's id and time

### Requirement: Reports hold no content

The gateway's reports, the Authorizer's log and `decisions.model_response` SHALL never hold a prompt, a reply or a credential (ADR-022).

#### Scenario: nothing sensitive in what the gateway sends

- **WHEN** the pinned gateway image runs the shipped config on the end-to-end stack's network, with the OTLP export's target swapped for a receiver that records every export it gets, and a plain call and a streamed call to `model-x` carry one canary string in their prompt while the stub upstream's replies carry another
- **THEN** the receiver holds a record for each call, and neither canary and none of the test's keys or tokens appears anywhere in the exports it received, read as bytes

#### Scenario: nothing sensitive in the Authorizer's log or the rows

- **WHEN** a plain call and a streamed call to the end-to-end stack's gateway carry one canary string in their prompt, the stub upstream's replies carry another, and afterwards the `authorizer` container's log and every column of the calls' `decisions.model_response` rows are read
- **THEN** neither canary and none of the test's keys or tokens appears in either
